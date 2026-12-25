package p2p

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

// Host waits for the player it invited. It is a net.Listener whose connections
// come from holders of the invite only.
type Host struct {
	*endpoint
	invite   string
	listener *quic.Listener
	streams  chan net.Conn
	closed   chan struct{}
	once     sync.Once

	mu      sync.Mutex
	targets []netip.AddrPort // where to punch
	live    int              // connections in use
}

var _ net.Listener = (*Host)(nil)

// NewHost finds out how this machine can be reached, which takes a few seconds,
// and starts listening. local lists its addresses on the local network, for
// a guest in the same home. Errors other than ctx's are meant for the player.
func NewHost(ctx context.Context, local []netip.Addr) (*Host, error) {
	return newHost(ctx, internet(local))
}

func newHost(ctx context.Context, n network) (*Host, error) {
	secret := make([]byte, secretSize)
	rand.Read(secret)
	k := deriveKeys(secret)
	config, err := tlsConfig(k.host, k.guest)
	if err != nil {
		return nil, err
	}
	e, err := open(ctx, n, k)
	if err != nil {
		return nil, err
	}
	listener, err := e.quic.Listen(config, quicConfig)
	if err != nil {
		e.close()
		return nil, errOffline
	}
	h := &Host{
		endpoint: e, listener: listener,
		invite:  code{kind: kindInvite, key: secret, strict: e.strict, addrs: e.addrs}.String(),
		streams: make(chan net.Conn), closed: make(chan struct{}),
	}
	h.work.Go(h.admit)
	h.work.Go(h.punch)
	return h, nil
}

// Invite returns the code to send to the other player. It holds this
// machine's internet address and lets whoever has it into the match.
func (h *Host) Invite() string { return h.invite }

// AddReply takes the code the guest got from the invite, which tells us where
// to punch. Errors are meant for the player.
func (h *Host) AddReply(reply string) error {
	c, err := parseCode(reply, kindReply)
	if err != nil {
		return err
	}
	if !bytes.Equal(c.key, h.keys.tag) {
		return errors.New("That reply belongs to another invite: send your friend the code shown here")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.targets = c.addrs
	return nil
}

// Accept implements net.Listener.
func (h *Host) Accept() (net.Conn, error) {
	select {
	case c := <-h.streams:
		return c, nil
	case <-h.closed:
		return nil, net.ErrClosed
	case <-h.ctx.Done():
		return nil, net.ErrClosed
	}
}

// Close implements net.Listener. Accepted connections carry on until Release.
func (h *Host) Close() error {
	h.once.Do(func() { close(h.closed) })
	return h.listener.Close()
}

// Addr implements net.Listener.
func (h *Host) Addr() net.Addr { return h.socket.LocalAddr() }

// Release closes everything, connections included.
func (h *Host) Release() {
	h.Close()
	h.endpoint.close()
}

// admit passes on each connection once the guest opens its stream on it. A
// guest may reach us over several paths at once and then uses only one.
func (h *Host) admit() {
	pending := make(chan struct{}, maxPending)
	for {
		c, err := h.listener.Accept(h.ctx)
		if err != nil {
			return
		}
		select {
		case pending <- struct{}{}:
		default:
			c.CloseWithError(0, "")
			continue
		}
		h.work.Go(func() {
			defer func() { <-pending }()
			ctx, cancel := context.WithTimeout(h.ctx, streamLimit)
			defer cancel()
			s, err := c.AcceptStream(ctx)
			if err != nil {
				c.CloseWithError(0, "")
				return
			}
			h.use(c.RemoteAddr())
			stream := &conn{Stream: s, quic: c, onClose: h.unuse}
			select {
			case h.streams <- stream:
			case <-h.closed:
				stream.Close()
			case <-h.ctx.Done():
				stream.Close()
			}
		})
	}
}

// use records a connection, and where to punch if it is lost.
func (h *Host) use(from net.Addr) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.live++
	if udp, ok := from.(*net.UDPAddr); ok {
		if a := unmap(udp.AddrPort()); !slices.Contains(h.targets, a) && len(h.targets) < 2*maxAddrs {
			h.targets = append(slices.Clone(h.targets), a)
		}
	}
}

func (h *Host) unuse() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.live--
}

// punch keeps the way in open for the guest while it is not connected.
func (h *Host) punch() {
	tick := time.NewTicker(punchEvery)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
		case <-h.ctx.Done():
			return
		}
		h.mu.Lock()
		targets := h.targets
		if h.live > 0 {
			targets = nil
		}
		h.mu.Unlock()
		for _, a := range targets {
			h.send(h.keys.punch, a)
		}
	}
}
