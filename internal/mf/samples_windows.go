package mf

import (
	"errors"
	"unsafe"
)

var (
	allocateSample = platform.NewProc("MFCreateSample")
	allocateBuffer = platform.NewProc("MFCreateMemoryBuffer")
)

const (
	needsData     status = 0xc00d6d72
	formatChanged status = 0xc00d6d61
	backpressure  status = 0xc00d36b5
)

func storage(size uint32) (*object, error) {
	var mem *object
	r, _, _ := allocateBuffer.Call(uintptr(size), uintptr(unsafe.Pointer(&mem)))
	return mem, status(r).check("MFCreateMemoryBuffer")
}
func wrap(mem *object, size int) (*object, error) {
	if e := mem.invoke(6, uintptr(size)).check("SetCurrentLength"); e != nil {
		return nil, e
	}
	var s *object
	r, _, _ := allocateSample.Call(uintptr(unsafe.Pointer(&s)))
	if e := status(r).check("MFCreateSample"); e != nil {
		return nil, e
	}
	if e := s.invoke(42, uintptr(unsafe.Pointer(mem))).check("AddBuffer"); e != nil {
		s.drop()
		return nil, e
	}
	return s, nil
}

// Append the delimiter directly in the native input buffer. The decoder
// can submit the current picture without waiting for the next access unit.
func (d *transform) input(data []byte, stamp int64) (*object, error) {
	n := len(data) + len(d.boundary)
	if n <= 0 || n > 128<<20 {
		return nil, errors.New("invalid access unit size")
	}
	mem, e := storage(uint32(n))
	if e != nil {
		return nil, e
	}
	defer mem.drop()
	var ptr *byte
	if e = mem.invoke(3, uintptr(unsafe.Pointer(&ptr)), 0, 0).check("Lock input"); e != nil {
		return nil, e
	}
	target := unsafe.Slice(ptr, n)
	copy(target, data)
	copy(target[len(data):], d.boundary)
	if e = mem.invoke(4).check("Unlock input"); e != nil {
		return nil, e
	}
	s, e := wrap(mem, n)
	if e != nil {
		return nil, e
	}
	if e = s.invoke(36, uintptr(stamp)).check("SetSampleTime"); e != nil {
		s.drop()
		return nil, e
	}
	return s, nil
}
func (d *transform) Decode(data []byte, stamp int64, hidden bool) ([]Frame, error) {
	unit, e := d.input(data, stamp)
	if e != nil {
		return nil, e
	}
	defer unit.drop()
	var batch []Frame
	for {
		result := d.processor.invoke(24, 0, uintptr(unsafe.Pointer(unit)), 0)
		if result != backpressure {
			if e = result.check("ProcessInput"); e != nil {
				return batch, e
			}
			return d.collect(batch, hidden)
		}
		before := len(batch)
		batch, e = d.collect(batch, hidden)
		if e != nil {
			return batch, e
		}
		if len(batch) == before {
			return batch, errors.New("decoder refused input without pending frames")
		}
	}
}
func (d *transform) Flush() ([]Frame, error) {
	if e := d.processor.invoke(23, 1, 0).check("Drain"); e != nil {
		return nil, e
	}
	return d.collect(nil, false)
}

type outputSlot struct {
	stream uint32
	sample *object
	flags  uint32
	events *object
}

func (d *transform) readFrame(hidden bool) (Frame, status, error) {
	var out outputSlot
	var flags uint32
	var frame Frame
	var owner *object
	var e error
	if d.layout.capacity != 0 {
		if d.pool == nil {
			d.pool, e = storage(d.layout.capacity)
			if e != nil {
				return frame, 0, e
			}
		}
		owner, e = wrap(d.pool, 0)
		if e != nil {
			return frame, 0, e
		}
		defer owner.drop()
		out.sample = owner
	}
	r := d.processor.invoke(25, 0, 1, uintptr(unsafe.Pointer(&out)), uintptr(unsafe.Pointer(&flags)))
	out.events.drop()
	if out.sample != owner {
		defer out.sample.drop()
	}
	if r == needsData || r == formatChanged {
		return frame, r, nil
	}
	if e = r.check("ProcessOutput"); e != nil {
		return frame, r, e
	}
	if out.sample == nil {
		return frame, r, errors.New("transform returned no sample")
	}
	out.sample.invoke(35, uintptr(unsafe.Pointer(&frame.Time)))
	if hidden {
		return frame, r, nil
	}
	var pixels *object
	if e = out.sample.invoke(41, uintptr(unsafe.Pointer(&pixels))).check("ConvertToContiguousBuffer"); e != nil {
		return frame, r, e
	}
	defer pixels.drop()
	if d.card == nil {
		e = d.layout.read(pixels, &frame)
	} else {
		e = d.staging.copyTo(d.card, pixels, d.layout, &frame)
	}
	return frame, r, e
}
func (d *transform) collect(frames []Frame, hidden bool) ([]Frame, error) {
	for changes := 0; changes < 8; {
		f, r, e := d.readFrame(hidden)
		if e != nil {
			return frames, e
		}
		switch r {
		case needsData:
			return frames, nil
		case formatChanged:
			changes++
			if e = d.negotiate(); e != nil {
				return frames, e
			}
		default:
			frames = append(frames, f)
		}
	}
	return frames, errors.New("unstable video output format")
}
