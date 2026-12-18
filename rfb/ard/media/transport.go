package media

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

type UDPDialer interface {
	Dial(net.IP, net.IP, int, int) (net.Conn, error)
}

func normalizePeer(ip net.IP) net.IP {
	if v := ip.To4(); v != nil {
		return v
	}
	return ip
}

// Windows can deliver packets to only one of two connected sockets bound
// to the same local port. Own that port once and route only exact peers to
// separate bounded queues. Each stream still authenticates its own media.
type udpPort struct {
	conn  *net.UDPConn
	local netip.AddrPort
	mu    sync.RWMutex
	peers map[netip.AddrPort]*udpLeg
}
type udpLeg struct {
	port    *udpPort
	peer    netip.AddrPort
	packets chan []byte
	closed  atomic.Bool
}

var listeners = struct {
	sync.Mutex
	ports map[netip.AddrPort]*udpPort
}{ports: make(map[netip.AddrPort]*udpPort)}

func dialLeg(local, peer net.IP, port, buffer int) (*udpLeg, error) {
	l, ok := netip.AddrFromSlice(normalizePeer(local))
	r, valid := netip.AddrFromSlice(normalizePeer(peer))
	if !ok || !valid || l.BitLen() != r.BitLen() || port <= 0 || port > 65535 {
		return nil, errors.New("invalid media address")
	}
	addr := netip.AddrPortFrom(l, uint16(port))
	dest := netip.AddrPortFrom(r, uint16(port))
	listeners.Lock()
	defer listeners.Unlock()
	p := listeners.ports[addr]
	if p == nil {
		network := "udp4"
		if l.Is6() {
			network = "udp6"
		}
		config := net.ListenConfig{Control: control}
		conn, err := config.ListenPacket(context.Background(), network, addr.String())
		if err != nil {
			return nil, err
		}
		p = &udpPort{conn: conn.(*net.UDPConn), local: addr, peers: make(map[netip.AddrPort]*udpLeg)}
		listeners.ports[addr] = p
		go p.read()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.peers[dest] != nil {
		return nil, errors.New("media peer already connected")
	}
	depth := 128
	if buffer > 0 {
		depth = 2048
		_ = p.conn.SetReadBuffer(min(len(p.peers)+1, 4) * buffer)
	}
	leg := &udpLeg{port: p, peer: dest, packets: make(chan []byte, depth)}
	p.peers[dest] = leg
	return leg, nil
}
func (p *udpPort) read() {
	buf := make([]byte, 65536)
	for {
		n, source, err := p.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if n == 0 {
			continue
		}
		p.mu.RLock()
		leg := p.peers[source]
		p.mu.RUnlock()
		if leg == nil || len(leg.packets) == cap(leg.packets) {
			continue
		}
		// The port reader is the only producer. A full video queue on one
		// machine never stalls the other machines sharing this socket.
		leg.packets <- append([]byte(nil), buf[:n]...)
	}
}

func (l *udpLeg) LocalAddr() net.Addr  { return net.UDPAddrFromAddrPort(l.port.local) }
func (l *udpLeg) RemoteAddr() net.Addr { return net.UDPAddrFromAddrPort(l.peer) }
func (l *udpLeg) Write(data []byte) (int, error) {
	if l.closed.Load() {
		return 0, net.ErrClosed
	}
	return l.port.conn.WriteToUDPAddrPort(data, l.peer)
}
func (l *udpLeg) Close() error {
	if l.closed.Swap(true) {
		return nil
	}
	listeners.Lock()
	defer listeners.Unlock()
	p := l.port
	p.mu.Lock()
	delete(p.peers, l.peer)
	empty := len(p.peers) == 0
	p.mu.Unlock()
	if empty {
		delete(listeners.ports, p.local)
		return p.conn.Close()
	}
	return nil
}
