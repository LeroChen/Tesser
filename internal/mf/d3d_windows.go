package mf

import (
	"cmp"
	"golang.org/x/sys/windows"
	"os"
	"slices"
	"strings"
	"sync"
	"unsafe"
)

var (
	createFactory = windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	createDevice  = windows.NewLazySystemDLL("d3d11.dll").NewProc("D3D11CreateDevice")
	createManager = platform.NewProc("MFCreateDXGIDeviceManager")
	factoryID     = uuid("770aae78-f26f-4dba-a829-253c83d1b387")
	videoID       = uuid("10ec4d5b-975a-4689-b9e4-d0aac30fe333")
	threadID      = uuid("9b7e4e00-342c-4106-a19f-4f2704f689f0")
	surfaceID     = uuid("e7174cfa-1c9e-48b1-8866-626226bfc258")
	textureID     = uuid("6f15aaf2-d208-4e89-9ab4-489535d34f9c")
	dxvaProfiles  = map[windows.GUID]string{
		uuid("1b81be68-a0c7-11d3-b984-00c04f2e73c5"): ProfileH264,
		uuid("5b11d51b-2f4c-4452-bcc3-09f2a1160cc0"): ProfileHEVCMain,
		uuid("107af0e0-ef1a-4d19-aba8-67a163073d13"): ProfileHEVCMain10,
		uuid("4008018f-f537-4b36-98cf-61af8a2c1a33"): ProfileHEVCMain444,
		uuid("0dabeffa-4458-4602-bc03-0795659d617c"): ProfileHEVCMain10444,
		uuid("b8be4ccb-cf53-46ba-8d59-d6b8a6da5d2a"): ProfileAV1,
	}
)

type adapterInfo struct {
	label                                [128]uint16
	vendor, product, subsystem, revision uint32
	dedicated, system, shared            uintptr
	luid                                 uint64
	flags                                uint32
}
type accelerator struct {
	model               GPU
	memory              uintptr
	gpu, queue, manager *object
}

func (a *accelerator) release() {
	a.manager.drop()
	a.queue.drop()
	a.gpu.drop()
}
func attach(adapter *object) *accelerator {
	var desc adapterInfo
	if int32(adapter.invoke(10, uintptr(unsafe.Pointer(&desc)))) < 0 || desc.flags&2 != 0 {
		return nil
	}
	a := &accelerator{model: GPU{Name: windows.UTF16ToString(desc.label[:])}, memory: desc.dedicated}
	if !a.start(adapter) {
		a.release()
		return nil
	}
	return a
}
func (a *accelerator) start(adapter *object) bool {
	const videoSupport = 0x800
	r, _, _ := createDevice.Call(uintptr(unsafe.Pointer(adapter)), 0, 0, videoSupport, 0, 0, 7, uintptr(unsafe.Pointer(&a.gpu)), 0, uintptr(unsafe.Pointer(&a.queue)))
	if int32(r) < 0 {
		return false
	}
	lock := a.gpu.as(threadID)
	if lock == nil {
		return false
	}
	lock.invoke(5, 1)
	lock.drop()
	decoder := a.gpu.as(videoID)
	if decoder == nil {
		return false
	}
	defer decoder.drop()
	count := uint32(decoder.invoke(11))
	for index := range count {
		var id windows.GUID
		if int32(decoder.invoke(12, uintptr(index), uintptr(unsafe.Pointer(&id)))) < 0 {
			continue
		}
		if label := dxvaProfiles[id]; label != "" && !slices.Contains(a.model.Profiles, label) {
			a.model.Profiles = append(a.model.Profiles, label)
		}
	}
	if len(a.model.Profiles) == 0 {
		return false
	}
	var cookie uint32
	r, _, _ = createManager.Call(uintptr(unsafe.Pointer(&cookie)), uintptr(unsafe.Pointer(&a.manager)))
	return int32(r) >= 0 && int32(a.manager.invoke(7, uintptr(unsafe.Pointer(a.gpu)), uintptr(cookie))) >= 0
}

var graphics = sync.OnceValue(func() []*accelerator {
	var devices []*accelerator
	_ = apartment(func() error {
		var factory *object
		r, _, _ := createFactory.Call(uintptr(unsafe.Pointer(&factoryID)), uintptr(unsafe.Pointer(&factory)))
		if e := status(r).check("CreateDXGIFactory1"); e != nil {
			return e
		}
		defer factory.drop()
		for index := uintptr(0); ; index++ {
			var candidate *object
			if int32(factory.invoke(12, index, uintptr(unsafe.Pointer(&candidate)))) < 0 {
				break
			}
			a := attach(candidate)
			candidate.drop()
			if a != nil {
				if slices.ContainsFunc(devices, func(other *accelerator) bool {
					return other.model.Name == a.model.Name && slices.Equal(other.model.Profiles, a.model.Profiles)
				}) {
					a.release()
					continue
				}
				devices = append(devices, a)
			}
		}
		return nil
	})
	filter := strings.ToLower(os.Getenv("TESSER_GPU"))
	preferred := func(d *accelerator) bool { return strings.Contains(strings.ToLower(d.model.Name), filter) }
	slices.SortStableFunc(devices, func(x, y *accelerator) int {
		if preferred(x) != preferred(y) {
			if preferred(x) {
				return -1
			}
			return 1
		}
		return cmp.Compare(y.memory, x.memory)
	})
	return devices
})

func listGPUs() []*GPU {
	var out []*GPU
	for _, a := range graphics() {
		out = append(out, &a.model)
	}
	return out
}

// A decoder owns its readback texture. The D3D immediate context itself
// uses multithread protection because slices may decode concurrently.
type textureSpec struct {
	width, height, mips, layers, format, samples, quality, usage, bind, access, misc uint32
}
type readback struct {
	spec     textureSpec
	resource *object
}

func (b *readback) prepare(gpu *object, source textureSpec) error {
	want := textureSpec{width: source.width, height: source.height, format: source.format, mips: 1, layers: 1, samples: 1, usage: 3, access: 0x20000}
	if b.resource != nil && b.spec == want {
		return nil
	}
	var replacement *object
	if e := gpu.invoke(5, uintptr(unsafe.Pointer(&want)), 0, uintptr(unsafe.Pointer(&replacement))).check("CreateTexture2D"); e != nil {
		return e
	}
	b.resource.drop()
	b.resource, b.spec = replacement, want
	return nil
}
func (b *readback) copyTo(a *accelerator, buffer *object, l videoLayout, f *Frame) error {
	surface := buffer.as(surfaceID)
	if surface == nil {
		return errNotOnGPU
	}
	defer surface.drop()
	var tex *object
	if e := surface.invoke(3, uintptr(unsafe.Pointer(&textureID)), uintptr(unsafe.Pointer(&tex))).check("GetResource"); e != nil {
		return e
	}
	defer tex.drop()
	var layer uint32
	if e := surface.invoke(4, uintptr(unsafe.Pointer(&layer))).check("GetSubresourceIndex"); e != nil {
		return e
	}
	var desc textureSpec
	tex.invoke(10, uintptr(unsafe.Pointer(&desc)))
	if e := b.prepare(a.gpu, desc); e != nil {
		return e
	}
	a.queue.invoke(46, uintptr(unsafe.Pointer(b.resource)), 0, 0, 0, 0, uintptr(unsafe.Pointer(tex)), uintptr(layer), 0)
	var mapped struct {
		data         *byte
		pitch, depth uint32
	}
	if e := a.queue.invoke(14, uintptr(unsafe.Pointer(b.resource)), 0, 1, 0, uintptr(unsafe.Pointer(&mapped))).check("Map"); e != nil {
		return e
	}
	defer a.queue.invoke(15, uintptr(unsafe.Pointer(b.resource)), 0)
	rows := int(desc.height)
	if desc.format == 103 {
		rows += (rows + 1) / 2
	}
	return l.convert(f, mapped.data, int(mapped.pitch), rows*int(mapped.pitch))
}
