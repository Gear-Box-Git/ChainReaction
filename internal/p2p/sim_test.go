package p2p

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"
)

// world is an internet in memory: STUN servers and routers, each router with
// one machine behind it.
type world struct {
	mu      sync.Mutex
	routers map[netip.Addr]*router
	servers []netip.AddrPort
	down    bool // nothing gets through
}

// Kinds of router, from the most to the least welcoming.
type nat int

const (
	open_        nat = iota // lets anyone in once a port is in use
	byAddress               // lets in the machines a port has sent to
	byPort                  // lets in the exact ports it has sent to
	symmetricNAT            // like byPort, with a new port for every destination
)

type router struct {
	world  *world
	kind   nat
	addr   netip.Addr
	inside *simConn
	next   uint16
	ports  map[uint16]map[netip.AddrPort]bool // who each outside port has sent to
	out    map[netip.AddrPort]uint16          // the port used for a destination
	opened bool                               // the machine's own port, through UPnP
}

func newWorld() *world {
	return &world{
		routers: make(map[netip.Addr]*router),
		servers: []netip.AddrPort{netip.MustParseAddrPort("8.8.8.8:3478"), netip.MustParseAddrPort("9.9.9.9:3478")},
	}
}

const insidePort = 50000

// home adds a router at addr and returns the network of the machine behind it.
func (w *world) home(addr string, kind nat, upnp bool) network {
	r := &router{
		world: w, kind: kind, addr: netip.MustParseAddr(addr), next: 20000,
		ports: make(map[uint16]map[netip.AddrPort]bool), out: make(map[netip.AddrPort]uint16),
	}
	w.mu.Lock()
	w.routers[r.addr] = r
	w.mu.Unlock()
	return network{
		listen: func() (net.PacketConn, error) {
			c := &simConn{router: r, in: make(chan packet, 256), closed: make(chan struct{}), wake: make(chan struct{})}
			r.inside = c
			return c, nil
		},
		resolve: func(context.Context) []netip.AddrPort { return w.servers },
		openPort: func(context.Context, uint16) (netip.AddrPort, func(), bool) {
			if !upnp {
				return netip.AddrPort{}, nil, false
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			r.opened = true
			return netip.AddrPortFrom(r.addr, insidePort), func() {
				w.mu.Lock()
				defer w.mu.Unlock()
				r.opened = false
			}, true
		},
		local: func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("192.168.1.2")} },
	}
}

// send carries a packet from the machine behind r.
func (r *router) send(b []byte, to netip.AddrPort) {
	w := r.world
	w.mu.Lock()
	defer w.mu.Unlock()
	key := to
	if r.kind != symmetricNAT {
		key = netip.AddrPort{}
	}
	port, ok := r.out[to] // where the destination came in, if it did
	if !ok {
		port, ok = r.out[key]
	}
	if !ok {
		r.next++
		port = r.next
		r.out[key] = port
		r.ports[port] = make(map[netip.AddrPort]bool)
	}
	r.ports[port][to] = true
	from := netip.AddrPortFrom(r.addr, port)
	if w.down {
		return
	}
	for _, s := range w.servers {
		if s == to {
			r.inside.deliver(packet{answer(b, from), s})
			return
		}
	}
	if peer := w.routers[to.Addr()]; peer != nil && peer.admits(from, to.Port()) {
		peer.inside.deliver(packet{append([]byte(nil), b...), from})
	}
}

func (r *router) admits(from netip.AddrPort, port uint16) bool {
	if r.opened && port == insidePort {
		r.out[from] = port
		r.ports[port] = map[netip.AddrPort]bool{from: true}
		return true
	}
	sent, ok := r.ports[port]
	if !ok {
		return false
	}
	switch r.kind {
	case open_:
		return true
	case byAddress:
		for a := range sent {
			if a.Addr() == from.Addr() {
				return true
			}
		}
		return false
	}
	return sent[from]
}

// answer is a STUN server's.
func answer(request []byte, from netip.AddrPort) []byte {
	b := append([]byte(nil), request[:stunHeader]...)
	binary.BigEndian.PutUint16(b, stunSuccess)
	binary.BigEndian.PutUint16(b[2:], 12)
	b = append(b, 0, stunMapped, 0, 8, 0, 1)
	b = binary.BigEndian.AppendUint16(b, from.Port()^stunCookie>>16)
	ip := from.Addr().As4()
	return binary.BigEndian.AppendUint32(b, binary.BigEndian.Uint32(ip[:])^stunCookie)
}

type packet struct {
	data []byte
	from netip.AddrPort
}

// simConn is the socket of a machine in a world.
type simConn struct {
	router *router
	in     chan packet
	closed chan struct{}
	once   sync.Once

	mu       sync.Mutex
	deadline time.Time
	wake     chan struct{} // closed when the deadline changes
}

func (c *simConn) deliver(p packet) {
	select {
	case c.in <- p:
	default:
	}
}

func (c *simConn) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		c.mu.Lock()
		wake, deadline := c.wake, c.deadline
		c.mu.Unlock()
		var expired <-chan time.Time
		if !deadline.IsZero() {
			expired = time.After(time.Until(deadline))
		}
		select {
		case p := <-c.in:
			return copy(b, p.data), net.UDPAddrFromAddrPort(p.from), nil
		case <-c.closed:
			return 0, nil, net.ErrClosed
		case <-expired:
			return 0, nil, os.ErrDeadlineExceeded
		case <-wake:
		}
	}
}

func (c *simConn) WriteTo(b []byte, to net.Addr) (int, error) {
	c.router.send(b, to.(*net.UDPAddr).AddrPort())
	return len(b), nil
}

func (c *simConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *simConn) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv4zero, Port: insidePort}
}

func (c *simConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deadline = t
	close(c.wake)
	c.wake = make(chan struct{})
	return nil
}

func (c *simConn) SetDeadline(t time.Time) error    { return c.SetReadDeadline(t) }
func (c *simConn) SetWriteDeadline(time.Time) error { return nil }
