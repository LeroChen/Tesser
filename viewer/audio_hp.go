package viewer

import (
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LeroChen/Tesser/internal/eldaudio"
	"github.com/LeroChen/Tesser/rfb/ard/media"
	"github.com/egoist/mygo/audio"
)

const audioHPQueue = 12
const (
	audioWaiting int32 = iota
	audioDecoded
	audioUnavailable
	audioDamaged
)

type hpAudio struct {
	*pcmPlayer
	status  atomic.Int32
	lastPCM atomic.Int64
	packets chan []byte
	closed  chan struct{}
	stop    sync.Once
}

func (s *Session) AudioStatus() string {
	a := s.hpAudio
	if a == nil {
		return "音频关闭"
	}
	if s.Muted() {
		return "已静音"
	}
	switch a.status.Load() {
	case audioUnavailable:
		return "音频解码器不可用"
	case audioDamaged:
		return "音频解码异常"
	case audioDecoded:
		if audio.Err() != nil || (a.output != nil && a.output.Err() != nil) {
			return "声音输出异常"
		}
		if time.Since(time.Unix(0, a.lastPCM.Load())) < 2*time.Second {
			return "音频 48 kHz"
		}
	}
	return "等待音频"
}

func newHPAudio(config []byte, mute *atomic.Bool, logger *slog.Logger) *hpAudio {
	player := &hpAudio{closed: make(chan struct{}), packets: make(chan []byte, audioHPQueue)}
	player.pcmPlayer = newPCMPlayer(media.AudioSampleRate, media.AudioChannels, mute)
	go player.play(slices.Clone(config), logger)
	return player
}
func (a *hpAudio) close() {
	a.stop.Do(func() { close(a.closed) })
	a.pcmPlayer.close()
}

// Drop the oldest audio on congestion to stay close to the video clock.
func (a *hpAudio) push(packet *media.AudioUnit) {
	if packet == nil || len(packet.Data) == 0 {
		return
	}
	select {
	case <-a.closed:
		return
	default:
	}
	select {
	case a.packets <- packet.Data:
		return
	default:
	}
	select {
	case <-a.packets:
	default:
	}
	select {
	case a.packets <- packet.Data:
	default:
	}
}
func (a *hpAudio) play(config []byte, logger *slog.Logger) {
	report := func(code int32, e error) {
		a.status.Store(code)
		if logger != nil {
			logger.Warn("AAC-ELD", "state", code, "error", e)
		}
	}
	codec, e := eldaudio.Open(config)
	if e != nil {
		report(audioUnavailable, e)
		return
	}
	defer codec.Close()
	bad := 0
	for {
		select {
		case <-a.closed:
			return
		case bytes := <-a.packets:
			samples, err := codec.Decode(bytes)
			if err != nil {
				bad++
				if bad == 5 {
					report(audioDamaged, err)
				}
			} else if len(samples) != 0 {
				bad = 0
				a.write(samples)
				a.lastPCM.Store(time.Now().UnixNano())
				a.status.Store(audioDecoded)
			}
		}
	}
}
