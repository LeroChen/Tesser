package viewer

import (
	"fmt"
	"image"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb/ard/media"
)

type videoDecoder interface {
	Info() mf.Info
	Decode([]byte, int64) ([]mf.Frame, error)
	DecodeHidden([]byte, int64) (int, error)
	Close()
}

var newVideoDecoder = func(codec media.Codec, mode mf.Mode) (videoDecoder, error) {
	switch codec {
	case media.HEVC:
		return mf.NewDecoder(mf.HEVC, mode)
	case media.H264:
		return mf.NewDecoder(mf.H264, mode)
	default:
		return nil, mf.ErrNoDecoder
	}
}

type NoDecoderError struct {
	Codec media.Codec
	Err   error
}

func (e *NoDecoderError) Unwrap() error { return e.Err }
func (e *NoDecoderError) Error() string {
	return fmt.Sprintf("%s 解码器不可用 (%v)", e.Codec, e.Err)
}

const (
	videoQueue     = 32
	unseenBehind   = 2
	hwStuck        = 60
	backgroundKbps = 2000
	backgroundFPS  = 2
)

type hwHealth struct {
	ready            bool
	lostKeys, misses int
}

func (h *hwHealth) ok(key bool) { *h = hwHealth{ready: key || h.ready} }
func (h *hwHealth) failed(key bool) bool {
	if !h.ready {
		return key
	}
	if key {
		h.lostKeys++
		return h.lostKeys >= 3
	}
	h.misses++
	return h.misses >= hwStuck
}

// Only the receiver enqueues access units. The decoder worker owns the
// compositor, recovery policy and display schedule for this session.
type videoPipe struct {
	show        func(*image.RGBA, string, mf.Info)
	keyframe    func()
	noCodec     func(error)
	setCap      func(int)
	streamStats func() *media.Stats
	log         *slog.Logger
	n           *counters
	maxFPS      int
	mode        mf.Mode

	units                  chan *media.Unit
	done                   chan struct{}
	cancel                 sync.Once
	recv, drops, lastPic   atomic.Int64
	background, rebuildReq atomic.Bool
	capMu                  sync.Mutex
	limCap, sentCap        int

	bands                bandComposer
	win                  decodeWindow
	lim                  decodeLimiter
	esc                  media.Escalator
	escActive            bool
	escSaved, heartbeats int
	winBytes             int64
	fellBack             string
	nextFrame            time.Time
	lastSize             image.Point
}

func (p *videoPipe) start(throttle func()) {
	p.done = make(chan struct{})
	p.units = make(chan *media.Unit, videoQueue)
	p.lim.limitFPS = throttle
	p.lim.set = func(kbps int) {
		p.capMu.Lock()
		defer p.capMu.Unlock()
		p.limCap = kbps
		p.n.mediaCapKbps.Store(int64(kbps))
		p.sendCap(false)
	}
	go p.decodeLoop()
}
func (p *videoPipe) push(unit *media.Unit) {
	if unit == nil {
		return
	}
	select {
	case <-p.done:
		return
	default:
	}
	bytes := 0
	for _, nal := range unit.NALs {
		bytes += len(nal)
	}
	p.n.mediaBytes.Add(int64(bytes))
	p.recv.Add(1)
	select {
	case p.units <- unit:
	default:
		p.drops.Add(1)
		p.keyframe()
	}
}
func (p *videoPipe) close() { p.cancel.Do(func() { close(p.done) }) }

// While minimized we still decode references but spend little on display.
// Re-apply the initial budget when the transport becomes available.
func (p *videoPipe) sendCap(initial bool) {
	kbps := p.limCap
	if p.background.Load() && (kbps <= 0 || kbps > backgroundKbps) {
		kbps = backgroundKbps
	}
	if kbps == p.sentCap && (!initial || kbps == 0) {
		return
	}
	p.sentCap = kbps
	if p.setCap != nil {
		p.setCap(kbps)
	}
}
func (p *videoPipe) setBackground(hidden bool) bool {
	p.capMu.Lock()
	changed := p.background.Swap(hidden) != hidden
	if changed {
		p.sendCap(false)
	}
	p.capMu.Unlock()
	if changed && !hidden {
		p.keyframe()
	}
	return changed
}
func (p *videoPipe) showCap() int {
	fps := p.maxFPS
	if p.background.Load() && (fps <= 0 || fps > backgroundFPS) {
		fps = backgroundFPS
	}
	return fps
}
func (p *videoPipe) decodeLoop() {
	var state decodeState
	defer state.reset(p)
	first := true
	pulse := time.NewTicker(time.Second)
	defer pulse.Stop()
	start := time.Now()
	for {
		select {
		case <-p.done:
			return
		case now := <-pulse.C:
			p.tick(now.Sub(start))
			start = now
		case packet := <-p.units:
			if first {
				first = false
				p.capMu.Lock()
				p.sendCap(true)
				p.capMu.Unlock()
			}
			if p.rebuildReq.Swap(false) {
				state.reset(p)
				p.keyframe()
				if !packet.Key {
					continue
				}
			}
			state.consume(p, packet)
		}
	}
}
func (p *videoPipe) showFrame(picture *image.RGBA, format media.Codec, details mf.Info) {
	now := time.Now()
	p.lastPic.Store(now.UnixNano())
	size := picture.Rect.Size()
	// Never suppress the first frame after a display size change.
	if fps := p.showCap(); fps > 0 {
		interval := time.Second / time.Duration(fps)
		if size == p.lastSize && now.Add(interval/20).Before(p.nextFrame) && p.nextFrame.Sub(now) <= interval {
			return
		}
		p.nextFrame = now.Add(interval)
	}
	p.lastSize = size
	if details.Fallback == "" {
		details.Fallback = p.fellBack
	}
	p.show(picture, mediaMode(format, details.Output, picture.Rect), details)
}

var sampling = map[string]string{"AYUV": " 4:4:4", "444f": " 4:4:4", "444v": " 4:4:4", "NV12": " 4:2:0", "420v": " 4:2:0", "420f": " 4:2:0"}

func mediaMode(codec media.Codec, layout string, bounds image.Rectangle) string {
	return fmt.Sprintf("%s%s %d×%d", codec, sampling[layout], bounds.Dx(), bounds.Dy())
}
func (p *videoPipe) heartbeatTick() {
	if p.log == nil || p.streamStats == nil {
		return
	}
	current := p.streamStats()
	if current == nil {
		return
	}
	packets := current.Video
	p.log.Info("high performance heartbeat", "highPerformance", true, "videoDgrams", packets.Datagrams,
		"sinceKey", current.SinceKey, "lost", current.Lost, "targetKbps", current.TargetKbps,
		"authenticated", packets.SRTPOK, "rejected", packets.SRTPForged, "readErrors", packets.ReadErrors,
		"recovered", current.Recoveries, "late", current.Late, "missing", current.Missing,
		"decodeCapKbps", p.n.mediaCapKbps.Load(), "queue", len(p.units))
}
