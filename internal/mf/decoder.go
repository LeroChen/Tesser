package mf

import (
	"errors"
	"runtime"
	"slices"
	"sync"
)

type backend interface {
	Info() Info
	Flush() ([]Frame, error)
	Decode([]byte, int64, bool) ([]Frame, error)
	close()
}

var gpuList = listGPUs
var openBackend = openMFT
var errNotOnGPU = errors.New("transform returned a CPU surface")
var errClosed = errors.New("decoder already closed")

const stallUnits = 8

type operation uint8

const (
	show operation = iota
	discard
	drain
	describeDecoder
	shutdown
)

type task struct {
	action operation
	data   []byte
	stamp  int64
}
type result struct {
	frames []Frame
	err    error
	info   Info
}

// Serialize callers before the thread handoff. Both channels are reused
// even during fallback and shutdown. COM objects stay on their creating thread.
type Decoder struct {
	gate   sync.Mutex
	in     chan task
	out    chan result
	closed bool
}
type machine struct {
	format   Codec
	mode     Mode
	driver   backend
	adapter  *GPU
	fallback string
	empty    int
}

func NewDecoder(codec Codec, mode Mode) (*Decoder, error) {
	if codec > AV1 {
		return nil, ErrNoDecoder
	}
	d := &Decoder{in: make(chan task), out: make(chan result)}
	go d.serve(machine{format: codec, mode: mode})
	if r := <-d.out; r.err != nil {
		return nil, r.err
	}
	return d, nil
}
func (d *Decoder) serve(m machine) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	joined, e := initThreadCOM()
	if joined {
		defer leaveApartment()
	}
	if e == nil {
		e = m.selectDevice(baseProfile(m.format), "")
	}
	d.out <- result{err: e}
	if e != nil {
		return
	}
	for {
		job := <-d.in
		var r result
		switch job.action {
		case shutdown:
			m.driver.close()
			d.out <- r
			return
		case describeDecoder:
			r.info = m.driver.Info()
			if m.adapter == nil {
				r.info.GPU = ""
				r.info.Fallback = m.fallback
			}
		case drain:
			r.frames, r.err = m.driver.Flush()
		default:
			r.frames, r.err = m.submit(job)
		}
		d.out <- r
	}
}
func (m *machine) selectDevice(profile, reason string) error {
	var candidate *GPU
	if reason == "" && m.mode != Software {
		devices := gpuList()
		for _, g := range devices {
			if slices.Contains(g.Profiles, profile) {
				candidate = g
				break
			}
		}
		if candidate == nil {
			switch {
			case len(devices) == 0:
				reason = "no GPU available"
			case m.mode == Hardware:
				candidate = devices[0]
			default:
				reason = "no GPU has the " + profile + " profile"
			}
		}
	}
	next, err := openBackend(m.format, candidate)
	if err != nil && candidate != nil {
		candidate = nil
		reason = "accelerator failed to open: " + err.Error()
		next, err = openBackend(m.format, nil)
	}
	if err != nil {
		return err
	}
	if m.driver != nil {
		m.driver.close()
	}
	m.adapter, m.driver, m.fallback, m.empty = candidate, next, reason, 0
	return nil
}
func (m *machine) submit(job task) ([]Frame, error) {
	picture := false
	if m.adapter != nil {
		profile, containsFrame := scan(m.format, job.data)
		picture = containsFrame
		if profile != "" && m.mode == Auto && !slices.Contains(m.adapter.Profiles, profile) {
			if e := m.selectDevice(profile, ""); e != nil {
				return nil, e
			}
		}
	}
	frames, e := m.driver.Decode(job.data, job.stamp, job.action == discard)
	if m.adapter == nil {
		return frames, e
	}
	if len(frames) > 0 {
		m.empty = 0
	} else if picture {
		m.empty++
	}
	if e == nil && m.empty >= stallUnits {
		e = errors.New("no pictures produced")
	}
	if e == nil {
		return frames, nil
	}
	if failure := m.selectDevice("", "accelerator failed to decode: "+e.Error()); failure != nil {
		return frames, errors.Join(e, failure)
	}
	replay, e := m.driver.Decode(job.data, job.stamp, job.action == discard)
	return append(frames, replay...), e
}
func (d *Decoder) call(t task) result {
	d.gate.Lock()
	defer d.gate.Unlock()
	if d.closed {
		return result{err: errClosed}
	}
	d.closed = t.action == shutdown
	d.in <- t
	return <-d.out
}
func (d *Decoder) Close()     { d.call(task{action: shutdown}) }
func (d *Decoder) Info() Info { return d.call(task{action: describeDecoder}).info }
func (d *Decoder) Decode(data []byte, pts int64) ([]Frame, error) {
	r := d.call(task{show, data, pts})
	return r.frames, r.err
}
func (d *Decoder) DecodeHidden(data []byte, pts int64) (int, error) {
	r := d.call(task{discard, data, pts})
	return len(r.frames), r.err
}
func (d *Decoder) Flush() ([]Frame, error) { r := d.call(task{action: drain}); return r.frames, r.err }
