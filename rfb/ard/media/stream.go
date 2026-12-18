package media

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

type StreamConfig struct {
	Local, Peer          net.IP
	VideoPort, AudioPort int
	Dialer               UDPDialer
	Secrets              *Secrets
	GOP, MaxKbps         int
	DONL                 bool
	Logger               *slog.Logger
	OnClock              func(*PresentationClock)
	OnAudio              func(*AudioUnit)
	OnUnit               func(*Unit)
	OnPacket             func(time.Time, RTPHeader, []byte, error)
}
type LegStats struct {
	Bytes, Datagrams, ReadErrors, NotRTP              uint64
	SRTPOK, SRTPStale, SRTPForged, RTCPOK, RTCPForged uint64
	SSRC                                              uint32
	PayloadType                                       byte
}
type Stats struct {
	Video, Audio                                               LegStats
	Units, AudioUnits, Keys, KeyBytes, Lost, Missing, Late     uint64
	Acks, PLI, NACK, RR, RCTL, Refresh, FIRSent, FrameLossSent uint64
	ClockSyncs, Recoveries, SendErrors                         uint64
	LastSendError                                              string
	RecoveryMs                                                 int64
	TargetKbps, SinceKey                                       int
}
type mediaSocket interface {
	io.WriteCloser
	LocalAddr() net.Addr
}
type channel struct {
	socket  mediaSocket
	id      uint32
	payload *SRTPReceiver
	reports *SRTCPReceiver
	output  *SRTCPSender
	stat    *LegStats
}
type Stream struct {
	config            StreamConfig
	audio, video      mediaSocket
	sound, picture    channel
	clock             *PresentationClock
	cancel            chan struct{}
	stopped           sync.Once
	workers           sync.WaitGroup
	requests          chan bool
	layout            atomic.Uint32
	tiles, cap        atomic.Int32
	mu                sync.Mutex
	stats             Stats
	current, previous frameDamage
}

func (s *Stream) channel(port, buffer int, id uint32, k *Keys, stat *LegStats) (channel, error) {
	var socket mediaSocket
	if s.config.Dialer == nil {
		leg, err := dialLeg(s.config.Local, s.config.Peer, port, buffer)
		if err != nil {
			return channel{}, err
		}
		socket = leg
	} else {
		c, err := s.config.Dialer.Dial(s.config.Local, s.config.Peer, port, buffer)
		if err != nil {
			return channel{}, err
		}
		if c == nil {
			return channel{}, net.ErrClosed
		}
		socket = c
	}
	return channel{socket, id, NewSRTPReceiver(&k.Down), NewSRTCPReceiver(&k.Down), NewSRTCPSender(&k.Up), stat}, nil
}
func Listen(cfg StreamConfig) (*Stream, error) {
	key := cfg.Secrets
	if key == nil {
		return nil, errors.New("missing media keys")
	}
	s := &Stream{config: cfg, clock: NewPresentationClock(videoClockRate), requests: make(chan bool, 2), cancel: make(chan struct{})}
	var e error
	s.sound, e = s.channel(cfg.AudioPort, 0, key.AudioSSRC, &key.Audio, &s.stats.Audio)
	if e != nil {
		return nil, e
	}
	s.picture, e = s.channel(cfg.VideoPort, 4<<20, key.VideoSSRC, &key.Video, &s.stats.Video)
	if e != nil {
		s.sound.socket.Close()
		return nil, e
	}
	s.audio, s.video = s.sound.socket, s.picture.socket
	if cfg.OnClock != nil {
		cfg.OnClock(s.clock)
	}
	s.audio.Write(nil)
	s.video.Write(nil)
	audio, video := s.packets(&s.sound, 128), s.packets(&s.picture, 2048)
	s.workers.Go(func() { s.run(audio, video) })
	return s, nil
}
func (s *Stream) Close() error {
	s.stopped.Do(func() { close(s.cancel); s.audio.Close(); s.video.Close() })
	s.workers.Wait()
	return nil
}
func (s *Stream) Stats() Stats                          { s.mu.Lock(); snapshot := s.stats; s.mu.Unlock(); return snapshot }
func (s *Stream) PresentationClock() *PresentationClock { return s.clock }
func (s *Stream) SetVideoSize(w, h int)                 { s.layout.Store(uint32(uint16(w))<<16 | uint32(uint16(h))) }
func (s *Stream) SetDecodeCap(rate int)                 { s.cap.Store(int32(max(0, rate))) }
func (s *Stream) SetBandCount(n int)                    { s.tiles.Store(int32(min(16, max(n, 1)))) }
func (s *Stream) RequestKeyframe() {
	select {
	case s.requests <- true:
	default:
	}
}
func (s *Stream) RequestResizeFrame() {
	select {
	case s.requests <- false:
	default:
	}
}

func (s *Stream) packets(ch *channel, depth int) <-chan []byte {
	if leg, ok := ch.socket.(*udpLeg); ok {
		return leg.packets
	}
	// Injected transports provide a private connection per leg.
	out := make(chan []byte, depth)
	s.workers.Go(func() { s.read(ch, ch.socket.(net.Conn), out) })
	return out
}

func (s *Stream) read(ch *channel, conn net.Conn, out chan<- []byte) {
	buf := make([]byte, 65536)
	for {
		size, e := conn.Read(buf)
		if e != nil {
			if errors.Is(e, net.ErrClosed) {
				return
			}
			s.mu.Lock()
			ch.stat.ReadErrors++
			s.mu.Unlock()
			select {
			case <-s.cancel:
				return
			case <-time.After(20 * time.Millisecond):
				continue
			}
		}
		if size == 0 {
			continue
		}
		packet := make([]byte, size)
		copy(packet, buf[:size])
		select {
		case out <- packet:
		case <-s.cancel:
			return
		}
	}
}
func (s *Stream) send(ch *channel, msg []byte, metric *uint64) {
	_, err := ch.socket.Write(ch.output.Protect(msg))
	s.mu.Lock()
	if err == nil {
		*metric++
	} else {
		s.stats.SendErrors++
		s.stats.LastSendError = err.Error()
	}
	s.mu.Unlock()
}
func (s *Stream) count(st *LegStats, h RTPHeader, e error, rtcp *SRTCPReceiver, p []byte, feedback *RateFeedback) {
	st.Datagrams++
	st.Bytes += uint64(len(p))
	switch e {
	case nil:
		st.SRTPOK++
		st.SSRC = h.SSRC
		st.PayloadType = h.PayloadType
	case ErrRTCP:
		plain, err := rtcp.open(p)
		if err != nil {
			st.RTCPForged++
			return
		}
		st.RTCPOK++
		if id, sec, frac, stamp, ok := ParseSenderReport(plain); ok {
			if feedback != nil {
				feedback.LastSR(id, sec<<16|frac>>16, time.Now())
			}
			if st != s.sound.stat && s.clock != nil {
				s.clock.Note(id, sec, frac, stamp)
			}
			s.stats.ClockSyncs++
		}
	case ErrForged:
		st.SRTPForged++
	case ErrStale:
		st.SRTPStale++
	default:
		st.NotRTP++
	}
}
func (s *Stream) receive(ch *channel, p []byte, feedback *RateFeedback) (RTPHeader, []byte) {
	header, e := ch.payload.Unprotect(p)
	s.mu.Lock()
	s.count(ch.stat, header, e, ch.reports, p, feedback)
	s.mu.Unlock()
	if cb := s.config.OnPacket; cb != nil && ch == &s.picture && (e == nil || e == ErrStale || e == ErrForged) {
		body := p
		if e == nil {
			body = p[:header.Payload[1]]
		}
		cb(time.Now(), header, body, e)
	}
	if e != nil {
		return header, nil
	}
	return header, p[header.Payload[0]:header.Payload[1]]
}
func (s *Stream) run(sound, video <-chan []byte) {
	var audio AudioDepacketizer
	v := playback{Stream: s, flow: newRateControl(s.config.MaxKbps), report: NewRateFeedback(time.Now()), lanes: make(map[uint32]*sequence), bands: newCompound(1)}
	v.bands.donl = s.config.DONL
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	report := time.NewTicker(time.Second)
	defer report.Stop()
	for {
		select {
		case <-s.cancel:
			return
		case reset := <-s.requests:
			if reset {
				v.bands.resync()
			}
			v.repair = true
			v.soft = false
		case data := <-sound:
			h, p := s.receive(&s.sound, data, nil)
			if p != nil && s.config.OnAudio != nil {
				if u, e := audio.Push(h, p); e == nil && u != nil {
					s.mu.Lock()
					s.stats.AudioUnits++
					s.mu.Unlock()
					s.config.OnAudio(u)
				}
			}
		case data := <-video:
			h, p := s.receive(&s.picture, data, v.report)
			if p != nil {
				v.accept(h, p)
			}
		case now := <-tick.C:
			v.poll(now)
		case now := <-report.C:
			s.send(&s.sound, ReceiverReport(s.sound.id), &s.stats.RR)
			block := v.report.ReportBlock(v.target, now)
			v.notify(ReceiverReportWithBlocks(s.picture.id, []ReportBlock{block}), &s.stats.RR)
		}
		if v.repair {
			v.recover(time.Now())
		}
	}
}
