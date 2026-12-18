package media

import "fmt"

const (
	ReplyPorts          = 1
	ReplyAnswer         = 2
	ReplyError          = 3
	AVCMessageMarker    = 1010
	AVCMessageTypeOffer = 1
)

type Reply struct {
	Kind, Version                    uint16
	Flags                            uint32
	AudioPort, VideoPort, Video2Port uint16
	ErrType, ErrCode                 uint32
	Answer                           *Answer
	AnswerErr                        error
}
type Answer struct {
	AudioSSRC, VideoSSRC, Width, Height, Tiles, PayloadType uint32
	Videos                                                  int
}

func (r Reply) String() string {
	return fmt.Sprintf("type %d version %d ports %d/%d answer %+v status %d/%d", r.Kind, r.Version, r.AudioPort, r.VideoPort, r.Answer, r.ErrType, r.ErrCode)
}
func section(packet []byte, minSize int) ([]byte, error) {
	if len(packet) < 2 {
		return nil, malformed
	}
	n := int(network.Uint16(packet))
	if n < minSize || n > len(packet)-2 {
		return nil, malformed
	}
	return packet[2 : 2+n], nil
}
func (r *Reply) ports(body []byte) error {
	if len(body) < 26 {
		return malformed
	}
	for i, dst := range []*uint16{&r.AudioPort, &r.VideoPort, &r.Video2Port} {
		v := body[8+6*i:]
		if v[5]&1 != 0 {
			*dst = network.Uint16(v)
		} else if i < 2 {
			return malformed
		}
	}
	return nil
}
func ParseAVCMessage(p []byte) (r Reply, err error) {
	if len(p) < 8 || network.Uint32(p[2:]) != AVCMessageMarker {
		return r, malformed
	}
	b, err := section(p[6:], 4)
	if err != nil {
		return r, err
	}
	r.Version = network.Uint16(b)
	if network.Uint16(b[2:]) == AVCMessageTypeOffer {
		r.Kind = ReplyPorts
		err = r.ports(b)
	}
	return
}
func ParseReply(p []byte) (r Reply, err error) {
	body, err := section(p, 8)
	if err != nil {
		return r, err
	}
	r.Kind = network.Uint16(body)
	r.Version = network.Uint16(body[2:])
	r.Flags = network.Uint32(body[4:])
	switch r.Kind {
	case ReplyPorts:
		err = r.ports(body)
	case ReplyError:
		if len(body) < 16 {
			return r, malformed
		}
		r.ErrType = network.Uint32(body[8:])
		r.ErrCode = network.Uint32(body[12:])
	case ReplyAnswer:
		if len(body) < 18 {
			return r, malformed
		}
		offset := 18
		var parts [3][]byte
		for i := range parts {
			end := offset + int(network.Uint16(body[8+2*i:]))
			if end > len(body) {
				return r, malformed
			}
			parts[i], offset = body[offset:end], end
		}
		r.Answer, r.AnswerErr = answer(parts)
	}
	return
}
func streamInfo(p []byte, tag uint64) ([]field, error) {
	dict, err := decodePlist(p)
	if err != nil {
		return nil, err
	}
	for _, entry := range dict {
		if entry.Key != blobName || entry.Val.Kind != 4 {
			continue
		}
		plain, err := inflate(entry.Val.Data)
		if err != nil {
			return nil, err
		}
		fields, err := decodePB(plain)
		if err != nil {
			return nil, err
		}
		return nested(fields, tag)
	}
	return nil, malformed
}
func answer(parts [3][]byte) (*Answer, error) {
	sound, e := streamInfo(parts[0], 3)
	if e != nil {
		return nil, e
	}
	picture, e := streamInfo(parts[1], 5)
	if e != nil {
		return nil, e
	}
	decoder, _ := nested(picture, 3)
	result := &Answer{AudioSSRC: scalar(sound, 1), VideoSSRC: scalar(picture, 1), Width: scalar(picture, 4), Height: scalar(picture, 5), Tiles: scalar(picture, 6), PayloadType: scalar(decoder, 1), Videos: 1}
	if len(parts[2]) != 0 {
		result.Videos++
	}
	return result, nil
}
