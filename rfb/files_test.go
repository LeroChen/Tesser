package rfb

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LeroChen/Tesser/internal/fileclip"
	"github.com/LeroChen/Tesser/rfb/apple"
)

// Wire the sender into an independently staged receiver. Only the server
// acknowledgement is synthesized. Payload and metadata use actual 0x22 bytes.
func TestFileTreeWire(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	dir := filepath.Join(src, "测试 📷")
	empty := filepath.Join(dir, "目录", "empty")
	if err := os.MkdirAll(empty, 0700); err != nil {
		t.Fatal(err)
	}
	binary := bytes.Repeat([]byte{0, 255, 128, 1, 8, 0, 13}, 40000)
	for name, data := range map[string][]byte{"测试 📷/目录/相片.bin": binary, "测试 📷/blank.txt": nil, "readme.md": []byte("some text")} {
		if err := os.WriteFile(filepath.Join(src, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	tree, err := fileclip.Inspect(ctx, []string{dir, filepath.Join(src, "readme.md")})
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	rx := receiver{root: root, budget: new(fileclip.ReceiveBudget)}
	defer rx.abort()
	ex := exchange{id: 7, ctx: ctx, incoming: make(chan []byte, 1)}
	ex.send = func(_ context.Context, b []byte) error {
		if b[0] != 34 || int(be.Uint32(b[2:])) != len(b)-6 || be.Uint32(b[10:]) != 7 {
			t.Fatal("bad record")
		}
		done, err := rx.consume(b[6:])
		if done {
			ex.incoming <- record(7, acceptedRecord, 0)[6:]
		}
		return err
	}
	var sent int64
	if err := ex.upload(tree, func(n int64) { sent = n }); err != nil {
		t.Fatal(err)
	}
	if sent != tree.Bytes || sent != rx.bytes || len(rx.items) != 2 || tree.Folders != 3 {
		t.Fatalf("totals differ %d %d %d", sent, rx.bytes, tree.Folders)
	}
	if st, err := os.Stat(filepath.Join(dst, "测试 📷/目录/empty")); err != nil || !st.IsDir() {
		t.Fatal("empty folder lost")
	}
	if st, err := os.Stat(filepath.Join(dst, "测试 📷/blank.txt")); err != nil || st.Size() != 0 {
		t.Fatal("empty file lost")
	}
	got, err := os.ReadFile(filepath.Join(dst, "测试 📷/目录/相片.bin"))
	if err != nil || sha256.Sum256(got) != sha256.Sum256(binary) {
		t.Fatal("binary corrupt")
	}
}

func TestFileDeflateAndPlainInterleave(t *testing.T) {
	dest := t.TempDir()
	root, err := os.OpenRoot(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	r := receiver{root: root, budget: new(fileclip.ReceiveBudget)}
	defer r.abort()
	part := bytes.Repeat([]byte("0123456789abcdef"), 4096)
	if _, err = r.consume(metadata(1, fileclip.Entry{Name: "result", Size: 2*int64(len(part)) + 1})[6:]); err != nil {
		t.Fatal(err)
	}
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	defer w.Close()
	for i := range 2 {
		if i == 1 {
			if err := r.data([]byte{255}); err != nil {
				t.Fatal(err)
			}
		}
		w.Write(part)
		w.Flush()
		b := record(1, deflateRecord, 10+z.Len())
		be.PutUint16(b[14:], 1)
		be.PutUint32(b[16:], uint32(len(part)))
		be.PutUint32(b[20:], uint32(z.Len()))
		copy(b[24:], z.Bytes())
		z.Reset()
		if _, err := r.consume(b[6:]); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := r.finishFile(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "result"))
	if err != nil || !bytes.Equal(got, bytes.Join([][]byte{part, part}, []byte{255})) {
		t.Fatal("mixed compression damaged bytes")
	}
}

func TestRejectPartialOrInvalidFiles(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	r := receiver{root: root, budget: new(fileclip.ReceiveBudget)}
	defer r.abort()
	for _, name := range []string{"..", "../escape", "a:b", "CON", "x\\sub", "foo.", "NUL.txt"} {
		if err := r.begin(metadata(1, fileclip.Entry{Name: name})[14:]); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
	if err := r.begin(metadata(1, fileclip.Entry{Name: "incomplete", Size: 4})[14:]); err != nil {
		t.Fatal(err)
	}
	if err := r.data([]byte("excess")); err == nil {
		t.Fatal("overflow")
	}
	if done, err := r.consume(record(1, finishRecord, 4)[6:]); done || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("partial success")
	}
}

func TestFileTransportCancelled(t *testing.T) {
	var wire bytes.Buffer
	c := &Client{appleARD: true, out: &wire}
	if err := c.transfer(t.Context(), requestFiles, "/test", nil); !errors.Is(err, errNoFiles) || wire.Len() != 0 {
		t.Fatal("plaintext transfer")
	}
	c.secure.Store(true)
	ctx, cancel := context.WithCancel(t.Context())
	err := c.transfer(ctx, requestFiles, "/test", func(x *exchange) error {
		if c.files.deliver(record(x.id+1, acceptedRecord, 0)[6:]) {
			t.Fatal("accepted other transaction")
		}
		cancel()
		_, err := x.next()
		return err
	})
	if !errors.Is(err, context.Canceled) || !bytes.HasSuffix(wire.Bytes(), ardFileCopyCmd(5, 1, 0, "/test")) {
		t.Fatal("no stop", err)
	}
}

type filesRecorder struct {
	*testHandler
	paths []string
	id    uint32
}

func (h *filesRecorder) Pasteboard(id uint32, item apple.Selection) { h.id = id; h.paths = item.Paths }

func TestFileSelectionWire(t *testing.T) {
	h := &filesRecorder{testHandler: newHandler()}
	var stream bytes.Buffer
	c := &Client{appleARD: true, log: slog.New(slog.DiscardHandler), h: h}
	c.secure.Store(true)
	var raw bytes.Buffer
	for _, url := range []string{"file:///Users/alex/a%20b.txt", "file://localhost/Users/alex/%E4%BD%A0%E5%A5%BD/", "file://server/share/a", "https://host/"} {
		binary.Write(&raw, be, uint32(2))
		for _, kv := range [][2]string{{"public.utf8-plain-text", "filename"}, {"public.file-url", url}} {
			binary.Write(&raw, be, uint32(len(kv[0])))
			raw.WriteString(kv[0])
			raw.Write(make([]byte, 8))
			binary.Write(&raw, be, uint32(len(kv[1])))
			raw.WriteString(kv[1])
		}
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(raw.Bytes())
	zw.Close()
	hdr := make([]byte, apple.PackedScrapHeaderSize)
	hdr[0] = 31
	be.PutUint32(hdr[4:], 42)
	be.PutUint32(hdr[8:], uint32(raw.Len()))
	be.PutUint32(hdr[12:], uint32(z.Len()))
	stream.Write(hdr)
	stream.Write(z.Bytes())
	stream.WriteByte(99)
	c.rd.r = &stream
	if err := c.readMsg(); err != nil || h.id != 42 || !slices.Equal(h.paths, []string{"/Users/alex/a b.txt", "/Users/alex/你好"}) || stream.Len() != 1 {
		t.Fatal(err, h.id, h.paths, stream.Len())
	}
}

func TestMissingLastTreeEntry(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	r := receiver{root: root, budget: new(fileclip.ReceiveBudget)}
	defer r.abort()
	plan := fileclip.Tree{Entries: []fileclip.Entry{{Name: "first"}, {Name: "last"}}}
	for _, packet := range [][]byte{summary(1, plan), metadata(1, plan.Entries[0])} {
		if _, err := r.consume(packet[6:]); err != nil {
			t.Fatal(err)
		}
	}
	if done, err := r.consume(record(1, finishRecord, 4)[6:]); done || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("accepted incomplete selection")
	}
}

func TestReceiveLimitAcrossTrees(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var budget fileclip.ReceiveBudget
	for range fileclip.MaxItems - 1 {
		if err := budget.Take(false); err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range []string{"first", "second"} {
		r := receiver{root: root, budget: &budget}
		err := r.begin(metadata(1, fileclip.Entry{Name: name, Folder: true})[14:])
		if i == 0 && err != nil || i == 1 && !errors.Is(err, fileclip.ErrLimit) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := root.Stat("second"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created over-budget folder")
	}
}
