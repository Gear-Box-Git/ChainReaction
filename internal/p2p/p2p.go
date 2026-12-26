// Package p2p connects two machines on different home networks directly, with
// no game server in between.
//
// A home router only lets a packet in if it looks like the answer to one that
// went out. So each side asks a public STUN server which address its socket has
// from the outside, the players exchange those addresses as codes over any chat
// program, and then both send to each other until each router takes the other
// side's packets for answers. The connection itself is QUIC over that one
// socket, encrypted with keys derived from the invite code.
//
// Where the host's router opens a port on request (UPnP), or never filters by
// sender, the invite code alone is enough and the reply is not needed. The
// method fails if both routers pick a new port for every destination, which is
// common only on mobile and company networks.
package p2p

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

// punchByte starts a punch. QUIC packets and STUN messages start differently.
const punchByte = 0x02

// network is how an endpoint reaches the world, so that tests can replace it.
type network struct {
	listen   func() (net.PacketConn, error)
	resolve  func(context.Context) []netip.AddrPort // the STUN servers
	openPort func(ctx context.Context, port uint16) (netip.AddrPort, func(), bool)
	local    func() []netip.Addr // addresses on the local network
}

// stunServers are run by large companies for exactly this purpose. Two are
// needed to tell whether the router picks a new port for every destination.
var stunServers = []struct {
	host string
	port uint16
}{
	{"stun.l.google.com", 19302},
	{"stun.cloudflare.com", 3478},
	{"stun1.l.google.com", 19302},
}

func internet(local []netip.Addr) network {
	return network{
		listen:  func() (net.PacketConn, error) { return net.ListenUDP("udp", nil) },
		resolve: resolveServers,
		openPort: func(ctx context.Context, port uint16) (netip.AddrPort, func(), bool) {
			if runtime.GOOS == "android" {
				return openPort(ctx, port, gatewaysFrom(ctx, local))
			}
			return openPort(ctx, port, gateways(ctx))
		},
		local: func() []netip.Addr { return local },
	}
}

func resolveServers(ctx context.Context) []netip.AddrPort {
	var mu sync.Mutex
	var out []netip.AddrPort
	var lookups sync.WaitGroup
	for _, s := range stunServers {
		lookups.Go(func() {
			ips, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", s.host)
			mu.Lock()
			defer mu.Unlock()
			var v4, v6 bool
			for _, ip := range ips {
				ip = ip.Unmap()
				if seen := map[bool]*bool{true: &v4, false: &v6}[ip.Is4()]; !*seen {
					*seen = true
					out = append(out, netip.AddrPortFrom(ip, s.port))
				}
			}
		})
	}
	lookups.Wait()
	return out
}

const (
	discoverLimit = 6 * time.Second        // for everything about our own address
	discoverRetry = 500 * time.Millisecond // before asking again
	discoverRest  = time.Second            // for the other servers once one has answered
	keepAlive     = 15 * time.Second       // routers forget a quiet socket after 30 seconds or more
	punchEvery    = 400 * time.Millisecond
	redialAfter   = 250 * time.Millisecond
	streamLimit   = 10 * time.Second // for a new connection to say something
	maxPending    = 8                // connections that have not said anything
)

var quicConfig = &quic.Config{
	// Short, so that a fresh attempt soon follows one the router swallowed.
	HandshakeIdleTimeout: 3 * time.Second,
	MaxIdleTimeout:       20 * time.Second,
	MaxIncomingStreams:   1, MaxIncomingUniStreams: -1,
	InitialPacketSize: 1200, DisablePathMTUDiscovery: true, // for tunnels with a small MTU
}

// endpoint is the socket both kinds of player have.
type endpoint struct {
	net    network
	socket net.PacketConn
	quic   *quic.Transport
	keys   keys
	id     transaction
	addrs  []netip.AddrPort // where the peer may reach us, fixed once open
	opened bool             // the router passes on whatever arrives
	strict bool             // it picks a new port for every destination instead

	ctx       context.Context // cancelled by close
	cancel    context.CancelFunc
	work      sync.WaitGroup
	closePort func()
	mapped    chan mapping        // answers from STUN servers
	punched   chan netip.AddrPort // where punches came from
}

type mapping struct{ server, addr netip.AddrPort }

var errOffline = errors.New("Could not find this device's internet address: check the internet connection, and that the firewall lets the game through")

// open creates the socket and finds out how it can be reached.
func open(ctx context.Context, n network, k keys) (*endpoint, error) {
	socket, err := n.listen()
	if err != nil {
		return nil, errOffline
	}
	e := &endpoint{
		net: n, socket: socket, quic: &quic.Transport{Conn: socket}, keys: k,
		closePort: func() {},
		mapped:    make(chan mapping, 16), punched: make(chan netip.AddrPort, 16),
	}
	rand.Read(e.id[:])
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.work.Go(e.read)
	if err := e.discover(ctx); err != nil {
		e.close()
		return nil, err
	}
	return e, nil
}

// close releases the socket, which cuts off any connection still using it.
func (e *endpoint) close() {
	e.cancel()
	e.closePort()
	e.quic.Close()
	e.socket.Close()
	e.work.Wait()
}

func (e *endpoint) port() uint16 {
	return e.socket.LocalAddr().(*net.UDPAddr).AddrPort().Port()
}

func (e *endpoint) send(b []byte, to netip.AddrPort) {
	// Nothing to be done about failures: they are packets lost early, or an
	// address of a kind this machine cannot reach.
	_, _ = e.quic.WriteTo(b, net.UDPAddrFromAddrPort(to))
}

// read handles the packets that are not QUIC.
func (e *endpoint) read() {
	buf := make([]byte, 1500)
	for {
		n, addr, err := e.quic.ReadNonQUICPacket(e.ctx, buf)
		if err != nil {
			return
		}
		udp, ok := addr.(*net.UDPAddr)
		if !ok {
			continue
		}
		from := unmap(udp.AddrPort())
		if bytes.Equal(buf[:n], e.keys.punch) {
			select {
			case e.punched <- from:
			default:
			}
		} else if a, ok := parseBinding(buf[:n], e.id); ok {
			select {
			case e.mapped <- mapping{server: from, addr: a}:
			default:
			}
		}
	}
}

func unmap(a netip.AddrPort) netip.AddrPort {
	return netip.AddrPortFrom(a.Addr().Unmap().WithZone(""), a.Port())
}

// discover fills in addrs and strict, and keeps the router from forgetting
// about the socket afterwards.
func (e *endpoint) discover(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, discoverLimit)
	defer cancel()

	type opened struct {
		addr  netip.AddrPort
		close func()
		ok    bool
	}
	port := make(chan opened, 1)
	go func() {
		addr, closePort, ok := e.net.openPort(ctx, e.port())
		port <- opened{addr, closePort, ok}
	}()

	servers := e.net.resolve(ctx)
	seen := e.ask(ctx, servers)
	o := <-port // it obeys ctx too
	if o.ok {
		e.closePort = o.close
	}
	if err := context.Cause(ctx); errors.Is(err, context.Canceled) {
		return err
	}
	if len(seen) == 0 {
		return errOffline
	}

	add := func(a netip.AddrPort) {
		if len(e.addrs) < maxAddrs && !slices.Contains(e.addrs, a) {
			e.addrs = append(e.addrs, a)
		}
	}
	if o.ok {
		// Of no use if the provider has us share an address with others.
		for _, a := range seen {
			e.opened = e.opened || a.Addr() == o.addr.Addr()
		}
		if e.opened {
			add(o.addr)
		}
	}
	var answered, v4 []netip.AddrPort
	for server, addr := range seen {
		answered = append(answered, server)
		if addr.Addr().Is4() {
			v4 = append(v4, addr)
		}
		add(addr)
	}
	e.strict = !e.opened && slices.ContainsFunc(v4, func(a netip.AddrPort) bool { return a != v4[0] })
	for _, ip := range e.net.local() {
		add(netip.AddrPortFrom(ip, e.port()))
	}
	e.work.Go(func() { e.keepOpen(answered) })
	return nil
}

// ask collects what the servers say our address is.
func (e *endpoint) ask(ctx context.Context, servers []netip.AddrPort) map[netip.AddrPort]netip.AddrPort {
	seen := make(map[netip.AddrPort]netip.AddrPort)
	again := time.NewTicker(discoverRetry)
	defer again.Stop()
	var enough <-chan time.Time
	for {
		for _, s := range servers {
			if _, ok := seen[s]; !ok {
				e.send(bindingRequest(e.id), s)
			}
		}
		for wait := true; wait; {
			if len(seen) == len(servers) {
				return seen
			}
			select {
			case m := <-e.mapped:
				if slices.Contains(servers, m.server) {
					seen[m.server] = m.addr
				}
				if enough == nil && len(seen) > 0 {
					enough = time.After(discoverRest)
				}
			case <-again.C:
				wait = false
			case <-enough:
				return seen
			case <-ctx.Done():
				return seen
			}
		}
	}
}

func (e *endpoint) keepOpen(servers []netip.AddrPort) {
	tick := time.NewTicker(keepAlive)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			for _, s := range servers {
				e.send(bindingRequest(e.id), s)
			}
		case <-e.mapped: // the answers have served their purpose by coming in
		case <-e.ctx.Done():
			return
		}
	}
}

// conn is a stream that takes its QUIC connection down with it.
type conn struct {
	*quic.Stream
	quic    *quic.Conn
	onClose func()
	once    sync.Once
}

func (c *conn) LocalAddr() net.Addr  { return c.quic.LocalAddr() }
func (c *conn) RemoteAddr() net.Addr { return c.quic.RemoteAddr() }

// Read reports the end of the stream also when the peer left without one.
func (c *conn) Read(b []byte) (int, error) {
	n, err := c.Stream.Read(b)
	var closed *quic.ApplicationError
	if errors.As(err, &closed) && closed.Remote {
		err = io.EOF
	}
	return n, err
}

// CloseWrite tells the peer that nothing more will come.
func (c *conn) CloseWrite() error { return c.Stream.Close() }

func (c *conn) Close() error {
	c.once.Do(c.onClose)
	return c.quic.CloseWithError(0, "")
}
