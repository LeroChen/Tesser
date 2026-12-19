package rfb

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/internal/fileclip"
	"github.com/LeroChen/Tesser/rfb/ard"
)

// Test the normal reader and file worker together, including the outer
// ARD records, folder boundaries, per-file DEFLATE state and staging.
func TestEncryptedFolderDownload(t *testing.T) {
	local, peer := net.Pipe()
	defer local.Close()
	defer peer.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	local.SetDeadline(deadline)
	peer.SetDeadline(deadline)
	key, out, in := [16]byte{1}, [16]byte{2}, [16]byte{3}
	c := &Client{appleARD: true, conn: local, out: ard.NewWriter(local, key, out)}
	c.secure.Store(true)
	c.rd.r = ard.NewReader(local, key, in)
	const source = "/Users/demo/Projects/文件夹"
	content := [][]byte{bytes.Repeat([]byte("data"), 33000), bytes.Repeat([]byte("第二个文件"), 900)}
	tree := fileclip.Tree{Folders: 1, Entries: []fileclip.Entry{{Name: "文件夹", Folder: true}}}
	for i, data := range content {
		tree.Bytes += int64(len(data))
		tree.Entries = append(tree.Entries, fileclip.Entry{Name: fmt.Sprintf("%d.txt", i), Depth: 1, Size: int64(len(data))})
	}
	var reply bytes.Buffer
	reply.Write(summary(1, tree))
	reply.Write(metadata(1, tree.Entries[0]))
	for i, data := range content {
		reply.Write(metadata(1, tree.Entries[i+1]))
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		if _, err := zw.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := zw.Flush(); err != nil {
			t.Fatal(err)
		}
		packet := record(1, deflateRecord, 10+z.Len())
		be.PutUint16(packet[14:], 1)
		be.PutUint32(packet[16:], uint32(len(data)))
		be.PutUint32(packet[20:], uint32(z.Len()))
		copy(packet[24:], z.Bytes())
		zw.Close()
		reply.Write(packet)
	}
	reply.Write(record(1, finishRecord, 4))
	remoteDone := make(chan error, 1)
	go func() {
		defer peer.Close()
		want := ardFileCopyCmd(requestFiles, 1, 1, source)
		got := make([]byte, len(want))
		if _, err := io.ReadFull(ard.NewReader(peer, key, out), got); err != nil {
			remoteDone <- err
			return
		}
		if !bytes.Equal(want, got) {
			remoteDone <- fmt.Errorf("unexpected request %x", got)
			return
		}
		_, err := ard.NewWriter(peer, key, in).Write(reply.Bytes())
		remoteDone <- err
	}()
	readDone := make(chan error, 1)
	go func() {
		for range 3 + 2*len(content) {
			if err := c.readMsg(); err != nil {
				readDone <- err
				return
			}
		}
		readDone <- nil
	}()
	var received, total int64
	batch, err := fileclip.Download(ctx, c, t.TempDir(), []string{source}, func(n, size int64) { received, total = n, size })
	if err != nil {
		t.Fatal(err)
	}
	defer batch.Discard()
	if err := <-remoteDone; err != nil {
		t.Fatal(err)
	}
	if err := <-readDone; err != nil {
		t.Fatal(err)
	}
	if received != tree.Bytes || total != tree.Bytes || len(batch.Paths) != 1 || filepath.Base(batch.Paths[0]) != "文件夹" {
		t.Fatal(received, total, batch.Paths)
	}
	for i, expected := range content {
		got, err := os.ReadFile(filepath.Join(batch.Paths[0], tree.Entries[i+1].Name))
		if err != nil || !bytes.Equal(expected, got) {
			t.Fatal("corrupt file", i, err)
		}
	}
}
