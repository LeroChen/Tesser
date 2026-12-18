// SPDX-License-Identifier: GPL-2.0-or-later
package viewer

import (
	"image"
	"log/slog"
	"time"

	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/rfb/ard/media"
)

func (s *Session) startMedia(hp *rfb.HighPerformance, mode mf.Mode, logger *slog.Logger) {
	refresh := func() {
		if pipe := s.mediaStream(); pipe != nil {
			pipe.RequestKeyframe()
		}
	}
	limit := func(kbps int) {
		if pipe := s.mediaStream(); pipe != nil {
			pipe.SetDecodeCap(kbps)
		}
	}
	throttle := func() {
		if c := s.client.Load(); c != nil {
			c.LimitMediaFrameRate(true)
		}
	}
	stats := func() *media.Stats {
		pipe := s.mediaStream()
		if pipe == nil {
			return nil
		}
		snapshot := pipe.Stats()
		return &snapshot
	}
	s.video = &videoPipe{mode: mode, maxFPS: hp.MaxFPS, keyframe: refresh, show: s.ShowMedia, noCodec: s.mediaFallback, setCap: limit, n: &s.n, log: logger, streamStats: stats}
	s.video.start(throttle)
	hp.OnUnit = s.video.push
	hp.OnFallback = s.mediaFallback
	notify := hp.OnReply
	hp.OnReply = func(reply media.Reply) {
		if notify != nil {
			notify(reply)
		}
		if reply.Kind == media.ReplyAnswer && reply.Answer != nil {
			s.watchMediaSize(int(reply.Answer.Width), int(reply.Answer.Height))
		}
	}
	if !hp.AudioOff {
		s.hpAudio = newHPAudio(hp.AudioConfig, &s.muted, logger)
		hp.OnAudio = s.hpAudio.push
	}
}

// Size is the framebuffer size the picture shown stands for, in which
// pointer positions are; UI thread.
func (s *Session) Size() (w, h int) { return s.w, s.h }

// The Mac can acknowledge a resize before a decodable keyframe arrives.
// Keep the old bitmap and request a refresh only if it is still visible.
func (s *Session) watchMediaSize(w, h int) {
	s.post(func() {
		s.mediaResizeID++
		id := s.mediaResizeID
		if !s.waitingForSize(w, h, id) {
			return
		}
		// A Mac can ignore requests in the first second after its last IDR.
		for _, delay := range []time.Duration{120 * time.Millisecond, 1050 * time.Millisecond} {
			time.AfterFunc(delay, func() {
				select {
				case <-s.done:
					return
				default:
				}
				s.post(func() {
					if s.waitingForSize(w, h, id) {
						if st := s.mediaStream(); st != nil {
							st.RequestResizeFrame()
						}
					}
				})
			})
		}
	})
}

func (s *Session) waitingForSize(w, h int, id uint64) bool {
	return s.mediaResizeID == id && w > 0 && h > 0 && s.Media != "" && s.Shown != nil && s.Shown.Rect.Size() != image.Pt(w, h) && !s.mediaOff.Load()
}

// Hold at most one outstanding MyGo upload. Delayed callbacks cannot
// install a frame once the session has been cancelled.
func (s *Session) ShowMedia(img *image.RGBA, label string, info mf.Info) {
	if img == nil || img.Rect.Empty() || s.mediaOff.Load() || !s.presenting.CompareAndSwap(false, true) {
		return
	}
	s.post(func() {
		defer s.presenting.Store(false)
		if s.mediaOff.Load() {
			return
		}
		s.present(img)
		s.Media = label
		s.MediaDecoder = info
		s.n.mediaShown.Add(1)
	})
}
func (s *Session) mediaFallback(reason error) {
	if s.mediaOff.Swap(true) {
		return
	}
	s.post(func() {
		if s.OnMediaFallback != nil {
			s.OnMediaFallback(reason)
		}
	})
}
