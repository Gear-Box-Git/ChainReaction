package p2p

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

// Guest connects to the host that made an invite.
type Guest struct {
	*endpoint
	invite code
	reply  string
	config *tls.Config
}

// NewGuest reads an invite and finds out how this machine can be reached, which
// takes a few seconds. Errors other than ctx's are meant for the player.
func NewGuest(ctx context.Context, invite string, local []netip.Addr) (*Guest, error) {
	return newGuest(ctx, invite, internet(local))
}

// CheckInvite reports what is wrong with an invite code, for the player.
func CheckInvite(invite string) error {
	_, err := parseCode(invite, kindInvite)
	return err
}

func newGuest(ctx context.Context, invite string, n network) (*Guest, error) {
	c, err := parseCode(invite, kindInvite)
	if err != nil {
		return nil, err
	}
	k := deriveKeys(c.key)
	config, err := tlsConfig(k.guest, k.host)
	if err != nil {
		return nil, err
	}
	config.ServerName = "chain-reaction" // QUIC insists on one
	e, err := open(ctx, n, k)
	if err != nil {
		return nil, err
	}
	return &Guest{
		endpoint: e, invite: c, config: config,
		reply: code{kind: kindReply, key: k.tag, strict: e.strict, addrs: e.addrs}.String(),
	}, nil
}

// Reply returns the code to send back to the host.
func (g *Guest) Reply() string { return g.reply }

// Hopeless reports whether both routers are of the kind that cannot be
// connected, so that no amount of waiting will help.
func (g *Guest) Hopeless() bool {
	if !g.strict || !g.invite.strict {
		return false
	}
	v6 := func(addrs []netip.AddrPort) bool {
		for _, a := range addrs {
			if a.Addr().Is6() {
				return true
			}
		}
		return false
	}
	return !v6(g.addrs) || !v6(g.invite.addrs)
}

// Dial tries all of the host's addresses at once, over and over, until one
// answers or ctx is done. It can be used again after losing the connection.
func (g *Guest) Dial(ctx context.Context) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(g.ctx, cancel)()

	won := make(chan *quic.Conn)
	var attempts sync.WaitGroup
	tried := make(map[netip.AddrPort]bool)
	try := func(a netip.AddrPort) {
		if tried[a] || len(tried) == 2*maxAddrs {
			return
		}
		tried[a] = true
		attempts.Go(func() { g.knock(ctx, a, won) })
	}
	for _, a := range g.invite.addrs {
		try(a)
	}
	for {
		select {
		case c := <-won:
			cancel()
			attempts.Wait()
			s, err := c.OpenStream()
			if err != nil {
				c.CloseWithError(0, "")
				return nil, err
			}
			return &conn{Stream: s, quic: c, onClose: func() {}}, nil
		case a := <-g.punched:
			// The host's router may have given it a port we were not told of.
			try(a)
		case <-ctx.Done():
			attempts.Wait()
			return nil, ctx.Err()
		}
	}
}

// knock dials one address until it answers, and offers the connection to won.
func (g *Guest) knock(ctx context.Context, a netip.AddrPort, won chan<- *quic.Conn) {
	for ctx.Err() == nil {
		c, err := g.quic.Dial(ctx, net.UDPAddrFromAddrPort(a), g.config, quicConfig)
		if err == nil {
			select {
			case won <- c:
			case <-ctx.Done():
				c.CloseWithError(0, "")
			}
			return
		}
		select {
		case <-time.After(redialAfter):
		case <-ctx.Done():
		}
	}
}

// Release closes everything, connections included.
func (g *Guest) Release() { g.endpoint.close() }
