package viewer

import (
	"context"
	"errors"
	"image"
	"net"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/internal/ardtest"
	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb"
)

// stalledSession is a session over a net.Pipe whose server does the
// handshake and then never reads again, as a stalled network.
func stalledSession(t *testing.T) *Session {
	t.Helper()
	cc, sc := net.Pipe()
	t.Cleanup(func() { cc.Close(); sc.Close() })
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go ardtest.Serve(sc, nil, done)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, err := connect(rfb.Options{Password: ardtest.Login, HighPerformance: &rfb.HighPerformance{AudioOff: true}}, mf.Software, func(func()) {}, func(opt rfb.Options, h rfb.Handler) (*rfb.Client, error) {
		return rfb.NewClient(ctx, cc, opt, h)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func (s *Session) queued() []input {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []input
	for i := range s.queue.count {
		in := *s.queue.at(i)
		if in.ptr {
			out = append(out, in)
		}
	}
	return out
}

func TestPointerCoalescing(t *testing.T) {
	s := stalledSession(t)
	s.Key(0x1e, 'a', true) // the writer blocks sending it
	for i := range 10000 {
		s.Pointer(0, i%64, i%32)
	}
	if q := s.queued(); len(q) != 1 || q[0].x != 9999%64 || q[0].y != 9999%32 {
		t.Fatalf("10000 moves queued as %+v", q)
	}
	// Press, drag, release: the press and release stay where they were.
	s.Pointer(1, 5, 6)
	for i := range 100 {
		s.Pointer(1, i, i)
	}
	s.Pointer(0, 40, 41)
	want := []input{
		{ptr: true, move: true, mask: 0, x: 9999 % 64, y: 9999 % 32},
		{ptr: true, mask: 1, x: 5, y: 6},
		{ptr: true, move: true, mask: 1, x: 99, y: 99},
		{ptr: true, mask: 0, x: 40, y: 41},
	}
	q := s.queued()
	if len(q) != len(want) {
		t.Fatalf("queued %+v", q)
	}
	for i := range want {
		if q[i].ptr != want[i].ptr || q[i].move != want[i].move || q[i].mask != want[i].mask ||
			q[i].x != want[i].x || q[i].y != want[i].y {
			t.Errorf("event %d is %+v, want %+v", i, q[i], want[i])
		}
	}
}

func TestQueueLimit(t *testing.T) {
	s := stalledSession(t)
	for i := range maxQueue + 10 {
		s.Pointer(uint16(i%2), 1, 1) // every one changes the mask
	}
	s.mu.Lock()
	n, err := s.queue.count, s.err
	s.mu.Unlock()
	if n > maxQueue || !errors.Is(err, ErrStalled) {
		t.Errorf("queue %d, err %v", n, err)
	}
}

func TestARDCursorUnits(t *testing.T) {
	s := &Session{display: display{w: 3840, h: 2160}, post: func(fn func()) { fn() }}
	img := image.NewRGBA(image.Rect(0, 0, 28, 40))
	img.Pix[3] = 255
	s.ARDCursor(img, image.Pt(5, 5))
	if s.CursorDensity(2) != 2 {
		t.Fatal("missing requested scale before layout")
	}
	s.ARDDisplayScale(1920, 1080, 1)
	if s.CursorDensity(2) != 2 {
		t.Fatal("used stale layout")
	}
	s.ARDDisplayScale(3840, 2160, 1)
	if s.CursorDensity(2) != 1 {
		t.Fatal("missed confirmed density")
	}
	s.ARDDisplayScale(3840, 2160, 2)
	if s.CursorDensity(1) != 2 {
		t.Fatal("missed Retina transition")
	}
	s.Cursor(img, image.Pt(5, 5))
	if s.CursorDensity(2) != 1 {
		t.Fatal("rescaled pixel-based cursor twice")
	}
}

func TestNativeCursorFallback(t *testing.T) {
	s := &Session{post: func(f func()) { f() }}
	for _, empty := range []*image.RGBA{nil, image.NewRGBA(image.Rectangle{}), image.NewRGBA(image.Rect(0, 0, 16, 16))} {
		s.CursorPixels = image.NewRGBA(image.Rect(0, 0, 32, 32))
		s.CursorInPoints = true
		s.Hotspot = image.Pt(2, 2)
		s.Cursor(empty, image.Point{})
		if s.CursorPixels != nil || s.CursorInPoints || s.Hotspot != (image.Point{}) {
			t.Fatal("missing shape did not clear the remote cursor")
		}
	}
}

func TestRequiredMediaDoesNotRetryPlainSession(t *testing.T) {
	calls := 0
	_, err := connect(rfb.Options{HighPerformance: &rfb.HighPerformance{AudioOff: true}},
		mf.Software, func(func()) {}, func(opt rfb.Options, h rfb.Handler) (*rfb.Client, error) {
			calls++
			if opt.HighPerformance == nil {
				t.Fatal("standard mode enabled")
			}
			return nil, rfb.ErrSessionSelectionDenied
		})
	if calls != 1 || !errors.Is(err, rfb.ErrSessionSelectionDenied) {
		t.Fatalf("got %d attempts, err %v", calls, err)
	}
}

func TestConnectFailureClosesHPAudio(t *testing.T) {
	var captured *Session
	dialErr := errors.New("dial failed")
	_, err := connect(rfb.Options{
		HighPerformance: &rfb.HighPerformance{},
	}, mf.Software, func(func()) {}, func(opt rfb.Options, h rfb.Handler) (*rfb.Client, error) {
		captured = h.(*Session)
		return nil, dialErr
	})
	if !errors.Is(err, dialErr) {
		t.Fatalf("connect err = %v, want %v", err, dialErr)
	}
	if captured == nil || captured.video == nil || captured.hpAudio == nil {
		t.Fatal("expected video and hpAudio to be initialized before dial")
	}
	select {
	case <-captured.video.done:
	default:
		t.Error("videoPipe not closed on dial failure")
	}
	select {
	case <-captured.hpAudio.closed:
	default:
		t.Error("hpAudio not closed on dial failure")
	}
}

func TestSessionNilClientSafe(t *testing.T) {
	var s Session
	if s.Encrypted() {
		t.Error("nil session reports an encrypted connection")
	}
	if s.FileCopyAvailable() {
		t.Error("FileCopyAvailable() = true on nil client")
	}
	if s.mediaStream() != nil {
		t.Error("mediaStream() != nil on nil client")
	}

}

func TestSingleOutstandingMediaFrame(t *testing.T) {
	var tasks []func()
	s := &Session{post: func(f func()) { tasks = append(tasks, f) }, done: make(chan struct{})}
	pic := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for range 100 {
		s.ShowMedia(pic, "HEVC", mf.Info{})
	}
	if len(tasks) != 1 {
		t.Fatalf("queued %d frames", len(tasks))
	}
	tasks[0]()
	if s.Shown != pic || s.FrameID != 1 {
		t.Fatal("missing frame")
	}
	s.ShowMedia(pic, "HEVC", mf.Info{})
	s.Close()
	tasks[1]()
	if s.FrameID != 1 {
		t.Fatal("presented stale frame")
	}
}

func TestInputRing(t *testing.T) {
	var q inputQueue
	for i := 0; i < 8; i++ {
		q.push(input{x: i})
	}
	for i := 0; i < 6; i++ {
		q.pop()
	}
	for i := 8; i < maxQueue+6; i++ {
		if !q.push(input{x: i}) {
			t.Fatal("queue filled early")
		}
	}
	if q.push(input{}) {
		t.Fatal("unbounded queue")
	}
	for i := 6; i < maxQueue+6; i++ {
		in, ok := q.pop()
		if !ok || in.x != i {
			t.Fatalf("event %d out of order, got %d", i, in.x)
		}
	}
	if _, ok := q.pop(); ok {
		t.Fatal("extra input")
	}
	if n := testing.AllocsPerRun(1000, func() {
		q.push(input{move: true})
		q.pop()
	}); n != 0 {
		t.Fatalf("steady-state input allocated %g objects", n)
	}
}
