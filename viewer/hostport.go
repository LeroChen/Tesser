package viewer

import (
	"errors"
	"net"
	"strconv"
	"strings"
)

const BasePort = 5900

func ParseHostPort(value string) (string, int, error) {
	raw := strings.TrimSpace(value)
	var host, suffix string
	switch {
	case strings.HasPrefix(raw, "["):
		before, after, ok := strings.Cut(raw[1:], "]")
		if !ok {
			return "", 0, errors.New("unmatched [ in hostname")
		}
		host, suffix = before, strings.TrimSpace(after)
	case strings.HasPrefix(raw, "::") && strings.Count(raw, ":") == 2:
		suffix = raw
	case net.ParseIP(raw) != nil:
		host = raw
	default:
		if i := strings.IndexByte(raw, ':'); i >= 0 {
			host, suffix = raw[:i], raw[i:]
		} else {
			host = raw
		}
	}
	host = strings.TrimSpace(host)
	if host == "" {
		host = "localhost"
	}
	if suffix == "" || suffix == ":" {
		return host, BasePort, nil
	}
	if !strings.HasPrefix(suffix, ":") {
		return "", 0, errors.New("invalid port specified")
	}
	suffix, explicit := strings.CutPrefix(suffix[1:], ":")
	n, err := strconv.ParseUint(strings.TrimSpace(suffix), 10, 16)
	if err != nil {
		return "", 0, errors.New("invalid port specified")
	}
	port := int(n)
	if !explicit && port < 100 {
		port += BasePort
	}
	return host, port, nil
}

func Addr(raw string) (string, error) {
	target, err := ParseURL(raw)
	if err != nil {
		return "", err
	}
	return target.Addr(), nil
}
