// Package viewer bridges one Mac media stream and its encrypted control
// connection to the MyGo event loop. Only decoded media can own the screen.
package viewer

import (
	"context"
	"errors"
	"image"
	"sync"
	"sync/atomic"

	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/rfb/apple"
	"github.com/LeroChen/Tesser/rfb/ard/media"
	"github.com/egoist/mygo/ui"
)

type Session struct {
	display
	callbacks
	post              func(func())
	client            atomic.Pointer[rfb.Client]
	video             *videoPipe
	hpAudio           *hpAudio
	muted, background atomic.Bool
	n                 counters
	mediaOff          atomic.Bool
	presenting        atomic.Bool

	clip       string
	ptrMask    uint16
	mu         sync.Mutex
	queue      inputQueue
	wake, done chan struct{}
	err        error
	once       sync.Once
}

type callbacks struct {
	OnResizeRefused      func()
	OnMediaFallback      func(error)
	OnName               func(string)
	OnClipboard          func(string)
	OnClipboardPNG       func([]byte)
	OnClipboardAnnounced func(bool)
	OnPasteboard         func(uint32, apple.Selection)
}

type display struct {
	Screen                            *ui.Bitmap
	CursorPixels, Shown               *image.RGBA
	Hotspot, OriginalSize, layoutSize image.Point
	CursorInPoints                    bool
	layoutDensity, w, h               int
	FrameID, mediaResizeID            uint64
	Media                             string
	MediaDecoder                      mf.Info
}

type counters struct {
	mediaDecoded, mediaDecodeNs, mediaShown, mediaBytes, mediaCapKbps atomic.Int64
	mediaLimited, mediaFPS30                                          atomic.Bool
}

func Connect(ctx context.Context, addr string, opt rfb.Options, mode mf.Mode, post func(func())) (*Session, error) {
	return connect(opt, mode, post, func(o rfb.Options, h rfb.Handler) (*rfb.Client, error) { return rfb.Dial(ctx, addr, o, h) })
}

func connect(opt rfb.Options, mode mf.Mode, post func(func()), dial func(rfb.Options, rfb.Handler) (*rfb.Client, error)) (*Session, error) {
	s := &Session{post: post, wake: make(chan struct{}, 1), done: make(chan struct{})}
	if opt.HighPerformance != nil {
		hp := *opt.HighPerformance

		s.startMedia(&hp, mode, opt.Logger)
		opt.HighPerformance = &hp
	}
	client, err := dial(opt, s)
	if err != nil {
		s.Close()
		return nil, err
	}
	s.client.Store(client)
	s.OriginalSize = client.DesktopSize()
	go s.writer()
	return s, nil
}

func (s *Session) Run() error {
	readError := s.client.Load().Run()
	s.Close()
	s.mu.Lock()
	failure := s.err
	s.mu.Unlock()
	if failure == nil {
		return readError
	}
	return failure
}
func (s *Session) Close() { s.once.Do(s.shutdown) }
func (s *Session) shutdown() {
	s.mediaOff.Store(true)
	close(s.done)
	if pipe := s.video; pipe != nil {
		pipe.close()
	}
	if speaker := s.hpAudio; speaker != nil {
		speaker.close()
	}
	if peer := s.client.Load(); peer != nil {
		peer.Close()
	}
}
func (s *Session) fail(cause error) {
	s.mu.Lock()
	first := s.err == nil
	if first {
		s.err = cause
	}
	s.mu.Unlock()
	if first {
		s.Close()
	}
}
func (s *Session) Encrypted() bool {
	peer := s.client.Load()
	return peer != nil && peer.Encrypted()
}
func (s *Session) FileCopyAvailable() bool { return s.FileChannel() != nil }
func (s *Session) mediaStream() *media.Stream {
	peer := s.client.Load()
	if peer == nil {
		return nil
	}
	return peer.MediaStream()
}
func (s *Session) SetMuted(v bool) { s.muted.Store(v) }
func (s *Session) Muted() bool     { return s.muted.Load() }
func (s *Session) SetBackground(v bool) {
	if s.background.Swap(v) != v && s.video != nil {
		s.video.setBackground(v)
	}
}
func (s *Session) Background() bool { return s.background.Load() }

func (s *Session) SetDesktopSize(w, h, density int) {
	if density < 1 || density > 2 || w < density || h < density {
		return
	}
	points := image.Pt(w/density, h/density)
	apply := func(peer *rfb.Client) error {
		result := peer.SetDisplayConfiguration(points.X, points.Y, density)
		if !errors.Is(result, rfb.ErrNoDisplayConfiguration) {
			return result
		}
		s.DesktopSizeFailed(0)
		return nil
	}
	s.send(input{f: apply})
}
func (s *Session) DesktopSizeFailed(int) {
	s.post(func() {
		if notify := s.OnResizeRefused; notify != nil {
			notify()
		}
	})
}
func (s *Session) Name(value string) {
	s.post(func() {
		if s.OnName != nil {
			s.OnName(value)
		}
	})
}

// RFB geometry may precede the new media keyframe. Applying it here
// would move the cursor hotspot and blank the old picture prematurely.
func (*Session) Resize(int, int)         {}
func (*Session) Updated(image.Rectangle) {}
func (*Session) UpdateDone()             {}
func (*Session) Bell()                   {}
