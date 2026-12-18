package viewer

import (
	"time"

	"github.com/LeroChen/Tesser/rfb/ard/media"
)

const capMin = 200

// Only the decoder goroutine mutates these measurements.
type decodeWindow struct {
	recv, drops, bytes, decoded, decodeNs int64
	samples, behind, maxDepth             int
}

func (w *decodeWindow) sample(depth int) {
	w.samples++
	if depth >= unseenBehind {
		w.behind++
	}
	w.maxDepth = max(depth, w.maxDepth)
}

func (w decodeWindow) kbps(elapsed time.Duration) int {
	if elapsed <= 0 {
		return 0
	}
	return int(float64(w.bytes) / (125 * elapsed.Seconds()))
}

// Drops or queue pressure can temporarily reduce bandwidth. A persistent
// FPS request requires actual decoder timing evidence at a high input rate.
type decodeLimiter struct {
	cap                    int
	limited, fps30         bool
	busy, spare, saturated time.Duration
	set                    func(int)
	limitFPS               func()
}

func (l *decodeLimiter) setCap(rate int) {
	if l.cap == rate {
		return
	}
	l.cap = rate
	if l.set != nil {
		l.set(rate)
	}
}

func (l *decodeLimiter) tick(dt time.Duration, w decodeWindow) {
	if dt <= 0 {
		return
	}
	if w.recv <= 0 || dt > 3*time.Second {
		l.busy, l.spare, l.saturated, l.limited = 0, 0, 0, false
		return
	}
	budget := float64(dt) / float64(w.recv)
	cost := float64(w.decodeNs) / float64(max(1, w.decoded))
	load := cost / budget
	l.limited = w.drops > 0 || load > 0.90 || w.behind*2 > w.samples
	if load > 0.90 && budget < float64(time.Second)/45 && w.decoded > 0 {
		l.saturated += dt
		threshold := 6 * time.Second
		if cost > float64(time.Second)/60 {
			threshold = 3 * time.Second
		}
		if !l.fps30 && l.saturated >= threshold {
			l.fps30 = true
			if l.limitFPS != nil {
				l.limitFPS()
			}
		}
	} else {
		l.saturated = 0
	}
	if l.limited {
		l.spare = 0
		l.busy += dt
		if l.busy >= 3*time.Second {
			l.busy = 0
			rate := w.kbps(dt)
			if l.cap > 0 {
				rate = min(rate, l.cap)
			}
			if rate > 0 {
				l.setCap(max(capMin, rate*3/4))
			}
		}
		return
	}
	l.busy = 0
	if l.cap == 0 || w.decoded == 0 || w.maxDepth > 1 || load >= 0.60 {
		l.spare = 0
		return
	}
	l.spare += dt
	if l.spare >= 10*time.Second {
		next := l.cap + l.cap/10 + 1
		if next > 60000 {
			next = 0
		}
		l.setCap(next)
	}
}

// Keep temporary keyframe recovery independent of the sustained cap. In
// particular, recovery from an uncapped stream must return to uncapped.
func (p *videoPipe) recoverVideo(now time.Time, w decodeWindow, dt time.Duration) {
	last := p.lastPic.Load()
	stuck := w.recv > 0 && w.decoded == 0 && (last == 0 || now.Sub(time.Unix(0, last)) > time.Second)
	step, _ := p.esc.Observe(stuck, now)
	if !stuck && p.escActive {
		p.lim.setCap(p.escSaved)
		p.escActive = false
	}
	switch step {
	case media.EscalateLowerTarget:
		rate := p.lim.cap
		if rate == 0 {
			rate = w.kbps(dt)
		}
		if rate > capMin {
			p.escSaved, p.escActive = p.lim.cap, true
			p.lim.setCap(max(capMin, rate/2))
		}
	case media.EscalateRebuild:
		p.rebuildReq.Store(true)
	}
}

func (p *videoPipe) tick(elapsed time.Duration) {
	sample := p.win
	p.win = decodeWindow{}
	sample.recv = p.recv.Swap(0)
	sample.drops = p.drops.Swap(0)
	total := p.n.mediaBytes.Load()
	sample.bytes, p.winBytes = total-p.winBytes, total
	p.recoverVideo(time.Now(), sample, elapsed)
	if !p.escActive {
		p.lim.tick(elapsed, sample)
	}
	p.n.mediaLimited.Store(p.lim.cap != 0 || p.lim.limited)
	if p.lim.fps30 {
		p.n.mediaFPS30.Store(true)
	}
	p.heartbeats++
	if p.heartbeats%30 == 0 && p.streamStats != nil {
		p.heartbeatTick()
	}
}
