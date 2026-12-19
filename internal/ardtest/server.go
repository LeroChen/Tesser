// Package ardtest supplies a deterministic, loopback-only protocol peer.
package ardtest

import (
	"crypto/md5"
	"encoding/binary"
	"github.com/LeroChen/Tesser/rfb/ard"
	"io"
	"math/big"
	"net"
)

func Login() (string, string, error) { return "local-test", "dummy", nil }
func Serve(conn net.Conn, mouse chan<- []byte, wait ...<-chan struct{}) {
	serve(conn, mouse, nil, wait...)
}

// ObserveInput reports decrypted client messages to a local test only.
func ObserveInput(c net.Conn, events chan<- []byte) { serve(c, nil, events) }
func serve(conn net.Conn, mouse chan<- []byte, events chan<- []byte, wait ...<-chan struct{}) {
	defer conn.Close()
	var reader io.Reader = conn
	get := func(n int) []byte {
		p := make([]byte, n)
		if _, e := io.ReadFull(reader, p); e != nil {
			return nil
		}
		return p
	}
	conn.Write([]byte("RFB 003.889\n"))
	if string(get(12)) != "RFB 003.889\n" {
		return
	}
	conn.Write([]byte{2, 2, 30})
	if string(get(1)) != "\x1e" {
		return
	}
	group, _ := new(big.Int).SetString("FFFFFFFFFFFFFFFFC90FDAA22168C234C4C6628B80DC1CD129024E088A67CC74020BBEA63B139B22514A08798E3404DDEF9519B3CD3A431B302B0A6DF25F14374FE1356D6D51C245E485B576625E7EC6F44C42E9A637ED6B0BFF5CB6F406B7EDEE386BFB5A899FA5AE9F24117C4B1FE649286651ECE65381FFFFFFFFFFFFFFFF", 16)
	challenge := make([]byte, 260)
	copy(challenge, []byte{0, 2, 0, 128})
	group.FillBytes(challenge[4:132])
	challenge[259] = 8
	conn.Write(challenge)
	answer := get(256)
	if answer == nil {
		return
	}
	y := new(big.Int).SetBytes(answer[128:])
	digest := md5.Sum(y.Exp(y, big.NewInt(3), group).FillBytes(make([]byte, 128)))
	conn.Write(make([]byte, 4))
	if string(get(1)) != "\xc1" {
		return
	}
	header := make([]byte, 50)
	copy(header, []byte{2, 128, 1, 104})
	header[23] = 26
	copy(header[46:], "test")
	conn.Write(header)
	if get(66+4+8+8+12+20) == nil {
		return
	}
	enc := get(4)
	if enc == nil || enc[0] != 2 {
		return
	}
	get(int(enc[3])*4 + 10)
	if mouse == nil && events == nil {
		if len(wait) > 0 {
			<-wait[0]
		}
		return
	}
	var k, iv [16]byte
	k[0] = 9
	iv[0] = 21
	key := ard.EncryptBlock(digest, k)
	salt := ard.EncryptBlock(digest, iv)
	reply := make([]byte, 74)
	reply[3] = 2
	binary.BigEndian.PutUint32(reply[12:], 1103)
	reply[19] = 1
	copy(reply[20:], key[:])
	copy(reply[36:], salt[:])
	binary.BigEndian.PutUint32(reply[60:], 1101)
	copy(reply[64:], header[:4])
	conn.Write(reply)
	if get(16+10) == nil || string(get(8)) != "\x12\x00\x00\x02\x00\x01\x00\x00" {
		return
	}
	reader = ard.NewReader(conn, k, iv)
	for {
		b := get(1)
		if b == nil {
			return
		}
		switch b[0] {
		case 2:
			prefix := get(3)
			if prefix == nil {
				return
			}
			get(int(prefix[2]) * 4)
		case 5:
			if p := get(5); p != nil {
				if mouse != nil {
					mouse <- p
				}
				if events != nil {
					events <- append(b, p...)
				}
			}
		case 4, 11: // key event or tagged pasteboard request
			if p := get(7); p != nil && events != nil {
				events <- append(b, p...)
			}
		case 31:
			header := get(15)
			if header == nil {
				return
			}
			size := binary.BigEndian.Uint32(header[11:])
			if size > 1<<20 {
				return
			}
			body := get(int(size))
			if body == nil {
				return
			}
			if events != nil {
				events <- append(append(b, header...), body...)
			}
		default:
			return
		}
	}
}
