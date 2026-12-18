package mf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"slices"
	"unsafe"
)

var (
	enumerate   = platform.NewProc("MFTEnumEx")
	mediaType   = platform.NewProc("MFCreateMediaType")
	decoders    = uuid("d6c02d4b-6833-45b4-971a-05a4b04bab91")
	transformID = uuid("bf94c121-5b05-4e6f-8000-ba598961414d")
	friendly    = uuid("314ffbae-5b41-4c95-9c19-4e7d586face3")
	classKey    = uuid("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")
	formatKey   = uuid("f7e34c9a-42e8-4714-b74b-cb29d72c35e5")
	sizeKey     = uuid("1652c33d-d6b2-4012-b834-72030849a37d")
	scanKey     = uuid("e2724bb8-e676-4806-b4b2-a8d6efb44ccd")
	levelKey    = uuid("ad76a80b-2d5c-4e0b-b375-64e520137036")
	latencyKey  = uuid("9c27891a-ed7a-40e1-88e8-b22727a024ee")
	awareKey    = uuid("206b4fc8-fcf9-4c51-afe3-9764369e33a0")
	videoClass  = codeID("vids")
	nv12        = codeID("NV12")
	ayuv        = codeID("AYUV")
)

func codeID(s string) windows.GUID {
	g := windows.GUID{Data3: 16, Data4: [8]byte{128, 0, 0, 170, 0, 56, 155, 113}}
	g.Data1 = binary.LittleEndian.Uint32([]byte(s))
	return g
}
func label(id windows.GUID) string {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], id.Data1)
	if id.Data1 <= 255 || codeID(string(raw[:])) != id {
		return id.String()
	}
	return string(raw[:])
}

type transform struct {
	processor *object
	card      *accelerator
	layout    videoLayout
	staging   readback
	info      Info
	pool      *object
	boundary  string
}

func (d *transform) close()     { d.pool.drop(); d.staging.resource.drop(); d.processor.drop() }
func (d *transform) Info() Info { i := d.info; i.Outputs = slices.Clone(i.Outputs); return i }

func openMFT(c Codec, g *GPU) (backend, error) {
	var adapter *accelerator
	if g != nil {
		for _, a := range graphics() {
			if g == &a.model {
				adapter = a
				break
			}
		}
		if adapter == nil {
			return nil, errNotOnGPU
		}
	}
	return activate(c, adapter, 0)
}
func probeInput(c Codec, profile uint32) (name string, err error) {
	err = apartment(func() error {
		d, e := activate(c, nil, profile)
		if e != nil {
			return e
		}
		name = d.info.Name
		d.close()
		return nil
	})
	return
}
func activate(c Codec, a *accelerator, profile uint32) (*transform, error) {
	format := codeID([...]string{"H264", "HEVC", "AV1 "}[c])
	match := [2]windows.GUID{videoClass, format}
	var base **object
	var count uint32
	const synchronous = 0x01 | 0x10 | 0x40
	r, _, _ := enumerate.Call(uintptr(unsafe.Pointer(&decoders)), synchronous, uintptr(unsafe.Pointer(&match)), 0, uintptr(unsafe.Pointer(&base)), uintptr(unsafe.Pointer(&count)))
	if e := status(r).check("MFTEnumEx"); e != nil {
		return nil, e
	}
	if base == nil {
		return nil, ErrNoDecoder
	}
	defer freeTask.Call(uintptr(unsafe.Pointer(base)))
	options := unsafe.Slice(base, count)
	defer func() {
		for _, o := range options {
			o.drop()
		}
	}()
	var failures []error
	for _, item := range options {
		d := &transform{card: a, boundary: [...]string{"\x00\x00\x00\x01\x09\xf0", "\x00\x00\x00\x01\x46\x01\x50", ""}[c]}
		d.info.Name = item.name()
		if e := item.invoke(33, uintptr(unsafe.Pointer(&transformID)), uintptr(unsafe.Pointer(&d.processor))).check("ActivateObject"); e != nil {
			failures = append(failures, e)
			continue
		}
		e := d.configure(format, profile)
		if e == nil && profile == 0 {
			e = d.negotiate()
		}
		if e == nil {
			return d, nil
		}
		failures = append(failures, fmt.Errorf("%s: %w", d.info.Name, e))
		d.close()
	}
	if len(failures) == 0 {
		return nil, ErrNoDecoder
	}
	return nil, errors.Join(failures...)
}
func (d *transform) configure(format windows.GUID, profile uint32) error {
	var settings *object
	if int32(d.processor.invoke(8, uintptr(unsafe.Pointer(&settings)))) >= 0 && settings != nil {
		defer settings.drop()
		settings.invoke(21, uintptr(unsafe.Pointer(&latencyKey)), 1)
	}
	if d.card != nil {
		if settings == nil || settings.number(awareKey, 0) == 0 {
			return errNotOnGPU
		}
		if e := d.processor.invoke(23, 2, uintptr(unsafe.Pointer(d.card.manager))).check("Attach DXGI manager"); e != nil {
			return e
		}
		d.info.GPU = d.card.model.Name
	}
	var input *object
	r, _, _ := mediaType.Call(uintptr(unsafe.Pointer(&input)))
	if e := status(r).check("MFCreateMediaType"); e != nil {
		return e
	}
	defer input.drop()
	// Set a provisional size. The first sequence header defines the actual output.
	if err := errors.Join(input.setID(classKey, videoClass), input.setID(formatKey, format),
		input.invoke(21, uintptr(unsafe.Pointer(&scanKey)), 2).check("Progressive video"),
		input.invoke(22, uintptr(unsafe.Pointer(&sizeKey)), 1920<<32|1080).check("Initial dimensions")); err != nil {
		return err
	}
	if profile != 0 {
		if err := input.invoke(21, uintptr(unsafe.Pointer(&levelKey)), uintptr(profile)).check("Profile"); err != nil {
			return err
		}
	}
	return d.processor.invoke(15, 0, uintptr(unsafe.Pointer(input)), 0).check("SetInputType")
}
func (o *object) format() windows.GUID {
	var id windows.GUID
	o.invoke(10, uintptr(unsafe.Pointer(&formatKey)), uintptr(unsafe.Pointer(&id)))
	return id
}
func (d *transform) negotiate() error {
	var offers []*object
	defer func() {
		for _, opt := range offers {
			opt.drop()
		}
	}()
	names := []string{}
	for index := uintptr(0); index < 128; index++ {
		var opt *object
		if int32(d.processor.invoke(14, 0, index, uintptr(unsafe.Pointer(&opt)))) < 0 {
			break
		}
		id := opt.format()
		names = append(names, label(id))
		if id == nv12 || id == ayuv {
			offers = append(offers, opt)
		} else {
			opt.drop()
		}
	}
	for _, opt := range offers {
		if int32(d.processor.invoke(16, 0, uintptr(unsafe.Pointer(opt)), 0)) < 0 {
			continue
		}
		var current *object
		if e := d.processor.invoke(18, 0, uintptr(unsafe.Pointer(&current))).check("GetOutputCurrentType"); e != nil {
			return e
		}
		defer current.drop()
		var stream struct{ flags, size, alignment uint32 }
		if e := d.processor.invoke(7, 0, uintptr(unsafe.Pointer(&stream))).check("GetOutputStreamInfo"); e != nil {
			return e
		}
		layout, e := readLayout(current)
		if e != nil {
			return e
		}
		if stream.flags&0x300 == 0 {
			if stream.size == 0 || stream.size > 512<<20 {
				return errors.New("invalid output sample size")
			}
			layout.capacity = stream.size
		}
		d.pool.drop()
		d.pool = nil
		d.layout = layout
		d.info.Outputs = names
		d.info.Output = label(current.format())
		return nil
	}
	return fmt.Errorf("unsupported video formats %q", names)
}
