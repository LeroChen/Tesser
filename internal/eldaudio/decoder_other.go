//go:build !windows

package eldaudio

import "errors"

type Decoder struct{}

var unavailable = errors.New("AAC-ELD requires Windows")

func Open([]byte) (*Decoder, error)            { return nil, unavailable }
func (*Decoder) Decode([]byte) ([]byte, error) { return nil, unavailable }
func (*Decoder) Close()                        {}
