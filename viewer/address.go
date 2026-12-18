package viewer

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

type Scheme string

const (
	SchemeVNC Scheme = "vnc"
	SchemeARD Scheme = "ard"
)

type Target struct {
	Scheme Scheme
	Host   string
	Port   int
}

func (t Target) Addr() string {
	if ip, e := netip.ParseAddr(t.Host); e == nil {
		return netip.AddrPortFrom(ip, uint16(t.Port)).String()
	}
	return net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
}
func ParseURL(raw string) (Target, error) {
	t := Target{Scheme: SchemeVNC}
	addr := strings.TrimSpace(raw)
	if protocol, rest, hasScheme := strings.Cut(addr, "://"); hasScheme {
		switch strings.ToLower(protocol) {
		case "apple", "ard":
			t.Scheme = SchemeARD
		case "rfb", "vnc":
		case "":
			return Target{}, errors.New("no scheme")
		default:
			return Target{}, errors.New("unsupported scheme")
		}
		addr = strings.TrimSpace(rest)
		if addr == "" {
			return Target{}, errors.New("address needs a host")
		}
	}
	name, port, e := ParseHostPort(addr)
	if e != nil {
		return Target{}, e
	}
	if port <= 0 || port > 65535 {
		return Target{}, errors.New("invalid port")
	}
	if _, err := netip.ParseAddr(name); err != nil {
		bad := errors.New("invalid host")
		if len(name) > 253 {
			return Target{}, bad
		}
		for part := range strings.SplitSeq(name, ".") {
			if len(part) == 0 || len(part) > 63 {
				return Target{}, bad
			}
			for _, r := range part {
				if r != '-' && r != '_' && !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
					return Target{}, bad
				}
			}
		}
	}
	t.Host, t.Port = name, port
	return t, nil
}
