// Package mf presents a synchronous video decoder backed by one dedicated
// Windows COM apartment per transform.
package mf

import (
	"errors"
	"image"
	"slices"
	"strings"
)

type Codec uint8
type Mode uint8

const (
	H264 Codec = iota
	HEVC
	AV1
)
const (
	Auto Mode = iota
	Hardware
	Software
)
const (
	ProfileH264          = "H.264 VLD"
	ProfileHEVCMain      = "HEVC Main"
	ProfileAV1           = "AV1 Profile0"
	ProfileH264Ext       = "H.264 High 10/4:2:2/4:4:4"
	ProfileHEVCMain10    = "HEVC Main10"
	ProfileHEVCMain444   = "HEVC Main 4:4:4"
	ProfileHEVCMain10444 = "HEVC Main10 4:4:4"
	ProfileHEVCSCC       = "HEVC SCC"
)

var ErrNoDecoder = errors.New("no compatible Windows video transform")

func (c Codec) String() string {
	if c > AV1 {
		return "unknown"
	}
	return [...]string{"H.264", "HEVC", "AV1"}[c]
}
func (m Mode) String() string {
	if m > Software {
		return "unknown"
	}
	return [...]string{"auto", "hardware", "software"}[m]
}
func ParseMode(name string) (Mode, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return Auto, nil
	}
	for _, m := range []Mode{Auto, Hardware, Software} {
		if name == m.String() || name == "hw" && m == Hardware || name == "sw" && m == Software {
			return m, nil
		}
	}
	return Auto, errors.New("invalid video acceleration mode")
}

type GPU struct {
	Name     string
	Profiles []string
}

func GPUs() []GPU {
	devices := listGPUs()
	snapshot := make([]GPU, len(devices))
	for i, g := range devices {
		snapshot[i] = GPU{Name: g.Name, Profiles: slices.Clone(g.Profiles)}
	}
	return snapshot
}

type Info struct {
	Name, Output  string
	Outputs       []string
	GPU, Fallback string
}

func (i Info) Decoding() string {
	if i.GPU == "" {
		return "software"
	}
	return "hardware (" + i.GPU + ")"
}

type Frame struct {
	*image.RGBA
	Time int64
}
