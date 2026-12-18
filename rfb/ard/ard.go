// Package ard implements the fixed cryptographic framing required by
// Apple Screen Sharing. These primitives are specific to this protocol.
package ard

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"strings"
)

var order = binary.BigEndian

func block(key [16]byte) cipher.Block         { a, _ := aes.NewCipher(key[:]); return a }
func EncryptBlock(key, src [16]byte) [16]byte { block(key).Encrypt(src[:], src[:]); return src }
func DecryptBlock(key, src [16]byte) [16]byte { block(key).Decrypt(src[:], src[:]); return src }
func EncryptECB(key [16]byte, p []byte) {
	a := block(key)
	for len(p) >= aes.BlockSize {
		a.Encrypt(p, p)
		p = p[aes.BlockSize:]
	}
}
func KeyEventBlock(key [16]byte, symbol uint32, down bool, tick uint32) [16]byte {
	p := [16]byte{255}
	if down {
		p[1] = 1
	}
	order.PutUint32(p[2:6], symbol)
	order.PutUint32(p[6:10], tick)
	return EncryptBlock(key, p)
}
func send(w io.Writer, p []byte) error {
	n, err := w.Write(p)
	if err == nil && n != len(p) {
		return io.ErrShortWrite
	}
	return err
}

type group struct {
	width               int
	modulus, peer, base big.Int
}

func (g *group) parse(r io.Reader) error {
	var values [2]uint16
	if err := binary.Read(r, order, &values); err != nil {
		return err
	}
	g.width = int(values[1])
	if g.width < 128 || g.width > 1024 || values[0] < 2 {
		return errors.New("ARD: unsupported key parameters")
	}
	buf := make([]byte, g.width)
	for _, v := range []*big.Int{&g.modulus, &g.peer} {
		if _, e := io.ReadFull(r, buf); e != nil {
			return e
		}
		v.SetBytes(buf)
	}
	g.base.SetUint64(uint64(values[0]))
	one := big.NewInt(1)
	last := new(big.Int).Sub(&g.modulus, one)
	if g.modulus.BitLen() < 1024 || g.modulus.Bit(0) == 0 || g.peer.Cmp(one) <= 0 || g.peer.Cmp(last) >= 0 || g.base.Cmp(last) >= 0 {
		return errors.New("ARD: invalid public parameters")
	}
	return nil
}
func DHAuth(in io.Reader, out io.Writer, entropy io.Reader, credentials func() (string, string, error)) ([16]byte, error) {
	var none [16]byte
	var g group
	if e := g.parse(in); e != nil {
		return none, e
	}
	user, password, e := credentials()
	if e != nil {
		return none, e
	}
	if len(user) > 63 || len(password) > 63 || strings.IndexByte(user, 0) >= 0 || strings.IndexByte(password, 0) >= 0 {
		return none, errors.New("ARD: invalid credential length or embedded NUL")
	}
	random := make([]byte, g.width+128)
	defer clear(random)
	if _, e := io.ReadFull(entropy, random); e != nil {
		return none, e
	}
	var x, y big.Int
	x.SetBytes(random[:g.width])
	defer clear(x.Bits())
	if x.BitLen() < 2 {
		return none, errors.New("ARD: insufficient private randomness")
	}
	packet := make([]byte, len(random))
	defer clear(packet)
	y.Exp(&g.base, &x, &g.modulus).FillBytes(packet[128:])
	y.Exp(&g.peer, &x, &g.modulus).FillBytes(random[:g.width])
	clear(y.Bits())
	// The server requires MD5 of the fixed-width shared value.
	session := md5.Sum(random[:g.width])
	copy(packet[:128], random[g.width:])
	for i, s := range []string{user, password} {
		n := copy(packet[i*64:], s)
		packet[i*64+n] = 0
	}
	EncryptECB(session, packet[:128])
	if e := send(out, packet); e != nil {
		return none, e
	}
	return session, nil
}
