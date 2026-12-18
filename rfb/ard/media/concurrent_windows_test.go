package media

import (
	"net"
	"testing"
	"time"
)

// Two Macs may negotiate identical UDP ports. The shared socket must
// deliver each datagram only to the stream paired with that remote IP.
func TestConcurrentPeersSamePort(t *testing.T) {
	local := net.IPv4(127, 0, 0, 1)
	var senders []*net.UDPConn
	var streams []*udpLeg
	port := 0
	for _, octet := range []byte{2, 3} {
		peer := net.IPv4(127, 0, 0, octet)
		server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: peer, Port: port})
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()
		port = server.LocalAddr().(*net.UDPAddr).Port
		stream, err := dialLeg(local, peer, port, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer stream.Close()

		senders = append(senders, server)
		streams = append(streams, stream)
	}
	for i, s := range senders {
		if _, err := s.WriteToUDP([]byte{byte(i)}, &net.UDPAddr{IP: local, Port: port}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(s *udpLeg, b byte) {
		t.Helper()
		select {
		case p := <-s.packets:
			if len(p) != 1 || p[0] != b {
				t.Fatalf("wrong source, want %d got %x", b, p)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timeout", b)
		}
	}
	for i, s := range streams {
		check(s, byte(i))
	}
	streams[0].Close()
	if _, err := senders[1].WriteToUDP([]byte{42}, &net.UDPAddr{IP: local, Port: port}); err != nil {
		t.Fatal(err)
	}
	check(streams[1], 42)
	if _, err := streams[1].Write([]byte{24}); err != nil {
		t.Fatal(err)
	}
	senders[1].SetReadDeadline(time.Now().Add(time.Second))
	var reply [1]byte
	if _, err := senders[1].Read(reply[:]); err != nil || reply[0] != 24 {
		t.Fatal("feedback", reply, err)
	}
}

// Interleave authenticated HEVC packets with matching ports, timestamps
// and sequence numbers. Each stream must use its own keys and assembler.
func TestConcurrentEncryptedVideo(t *testing.T) {
	local := net.IPv4(127, 0, 0, 1)
	audio, video := freeUDPPort(t), freeUDPPort(t)
	for audio == video {
		video = freeUDPPort(t)
	}
	var send [2]func(byte, []byte)
	var frames [2]chan *Unit
	for i := range send {
		peer := net.IPv4(127, 0, 0, byte(i+2))
		sec := testSecrets()
		sec.Video.Down[0] ^= byte(i)
		sec.Video.Up[0] ^= byte(i)
		frames[i] = make(chan *Unit, 2)
		stream, err := Listen(StreamConfig{Local: local, Peer: peer, AudioPort: audio, VideoPort: video, Secrets: sec, OnUnit: func(u *Unit) { frames[i] <- u }})
		if err != nil {
			t.Fatal(err)
		}
		defer stream.Close()
		mac, err := net.DialUDP("udp4", &net.UDPAddr{IP: peer, Port: video}, &net.UDPAddr{IP: local, Port: video})
		if err != nil {
			t.Fatal(err)
		}
		defer mac.Close()
		keys := newSessionKeys(&sec.Video.Down, 0)
		send[i] = func(seq byte, payload []byte) {
			t.Helper()
			header := []byte{0x80, 100, 0, seq, 0, 0, 0x10, 0, 0xca, 0xfe, 0, byte(i + 1)}
			if seq == 11 {
				header[1] |= 0x80
			}
			if _, err := mac.Write(protectRTP(keys, 0, append(header, payload...))); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, write := range send {
		write(10, ap(hevcNAL(32, 1), hevcNAL(33, 2), hevcNAL(34, 3)))
	}
	for i := range send {
		send[1-i](11, hevcNAL(19, 4, 5, 6))
	}
	for i, ch := range frames {
		select {
		case u := <-ch:
			if !u.Key || u.SSRC != 0xcafe0001+uint32(i) || len(u.NALs) != 4 {
				t.Fatalf("peer %d: %+v", i, u)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("peer %d: missing frame", i)
		}
	}
}
