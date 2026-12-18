package media

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

type Keys struct{ Up, Down MasterKey }
type Secrets struct {
	Session              [16]byte
	Audio, Video         Keys
	AudioSSRC, VideoSSRC uint32
}

const (
	Flag60FPS    = 1
	FlagNoCursor = 4
	FlagARD      = 8
	DefaultFlags = Flag60FPS | FlagNoCursor
	blobName     = "avcMediaStreamNegotiatorMediaBlob"
)

func NewSecrets() (*Secrets, error) {
	s := new(Secrets)
	var ids [8]byte
	for _, field := range [][]byte{s.Session[:], ids[:], s.Audio.Down[:], s.Audio.Up[:], s.Video.Down[:], s.Video.Up[:]} {
		if _, e := rand.Read(field); e != nil {
			return nil, e
		}
	}
	s.Session[6] = 64 + s.Session[6]%16
	s.Session[8] = 128 + s.Session[8]%64
	s.AudioSSRC = network.Uint32(ids[:]) | 1
	s.VideoSSRC = network.Uint32(ids[4:]) | 1
	return s, nil
}
func (s *Secrets) CallID() string {
	v := strings.ToUpper(hex.EncodeToString(s.Session[:]))
	return strings.Join([]string{v[:8], v[8:12], v[12:16], v[16:20], v[20:]}, "-")
}

type Params struct {
	Width, Height, Tiles int
	Codecs               []Codec
	Flags                uint32
}

func offerPlist(mode uint64, blob []byte, uuid string) []byte {
	var endpoint pb
	endpoint.list(1, 0, 1)
	for i, s := range []string{"VirtualMac2,1", "2215.5.1", "25G83"} {
		endpoint.bytes(uint64(i+3), []byte(s))
	}
	p := plistEncoder{buf: []byte("bplist00")}
	for _, key := range []string{"avcMediaStreamOptionRemoteEndpointInfo", "avcMediaStreamNegotiatorMode", blobName, "avcMediaStreamOptionCallID"} {
		p.put(80, []byte(key))
	}
	p.put(64, endpoint)
	p.put(16, []byte{byte(mode)})
	p.put(64, deflate(blob))
	p.put(80, []byte(uuid))
	return p.finish()
}
func codecProfile(codec Codec) pb {
	repetitions, profile, feature := 2, uint64(1), "MS:-1;LF:-1;LTR;CABAC;POS:0;EOD:1;HTS:2;RR:3;"
	if codec == HEVC {
		repetitions, profile, feature = 1, 14, "LF:-1;POS:5;EOD:1;HTS:2;RR:3;POSE:4;"
	}
	var item pb
	item.uint(1, uint64(codec))
	for range repetitions {
		for _, level := range []uint64{1, 2} {
			var block pb
			block.list(1, 1, level, 50115, 0)
			item.bytes(2, block)
		}
	}
	item.bytes(3, []byte("FLS;"+feature+"AR:4/3,5/8;XR:4/3,5/8;"))
	item.uint(4, profile)
	return item
}
func describe(id uint32, video *Params) pb {
	var stream, out pb
	out.list(1, 1, 1)
	stream.list(1, uint64(id), 0)
	caps := [][]uint64{{1, 299}, {4074, 0, 16384}, {0, 75000000, 524288}, {0, 20000000, 98304}, {0, 40000000, 12288}, {0, 60000000, 262144}, {16, 4100}, {0, 100000000, 1048576}, {4, 6500}, {0, 6000000, 131072}}
	token := uint64(17169649764059066368)
	if video == nil {
		stream.list(3, 0, 24191, 0, 0)
		out.bytes(3, stream)
	} else {
		codecs := video.Codecs
		if codecs == nil {
			codecs = []Codec{H264, HEVC}
		}
		for _, c := range codecs {
			stream.bytes(3, codecProfile(c))
		}
		stream.list(4, uint64(video.Width), uint64(video.Height), uint64(max(1, video.Tiles)), 1, 63, 1)
		stream.uint(12, 1)
		out.bytes(5, stream)
		first := caps[4]
		copy(caps[1:5], caps[:4])
		caps[0] = first
		token = 17169649764516085760
	}
	out.bytes(6, []byte("Viceroy 1.7.0"))
	out.uint(8, 0)
	for _, values := range caps {
		var entry pb
		entry.list(1, values...)
		out.bytes(9, entry)
	}
	out.list(13, token, 2)
	out.uint(16, 0)
	return out
}
func (s *Secrets) Offer(config Params) []byte {
	if config.Flags == 0 {
		config.Flags = DefaultFlags
	}
	uid := s.CallID()
	body := make([]byte, 36, 2048)
	body[0], body[5] = 28, 3
	network.PutUint32(body[6:], config.Flags)
	copy(body[20:], s.Session[:])
	add := func(at int, keys *Keys, info []byte) {
		network.PutUint16(body[at:], uint16(len(info)))
		for _, data := range [][]byte{keys.Up[:], keys.Down[:], info} {
			body = append(body, data...)
		}
	}
	add(10, &s.Audio, offerPlist(8, describe(s.AudioSSRC, nil), uid))
	add(12, &s.Video, offerPlist(7, describe(s.VideoSSRC, &config), uid))
	network.PutUint16(body[2:], uint16(len(body)-4))
	return body
}
