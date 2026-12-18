package media

import (
	"golang.org/x/sys/windows"
	"syscall"
)

func control(_, _ string, conn syscall.RawConn) error {
	var setup error
	if e := conn.Control(func(fd uintptr) {
		socket := windows.Handle(fd)
		setup = windows.SetsockoptInt(socket, windows.SOL_SOCKET, windows.SO_REUSEADDR, 1)
		if setup != nil {
			return
		}
		// Do not terminate a newly negotiated UDP leg on a late ICMP reply.
		var disabled [4]byte
		var count uint32
		_ = windows.WSAIoctl(socket, 0x9800000c, &disabled[0], 4, nil, 0, &count, nil, 0)
	}); e != nil {
		return e
	}
	return setup
}
