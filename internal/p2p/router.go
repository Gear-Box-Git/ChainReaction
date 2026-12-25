package p2p

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"
)

// gateway is what the UPnP services that open ports have in common.
type gateway interface {
	GetExternalIPAddressCtx(context.Context) (string, error)
	AddPortMappingCtx(ctx context.Context, remoteHost string, externalPort uint16, protocol string,
		internalPort uint16, internalClient string, enabled bool, description string, lease uint32) error
	DeletePortMappingCtx(ctx context.Context, remoteHost string, externalPort uint16, protocol string) error
	LocalAddr() net.IP
}

// mappingLease is how long the router keeps the port open if the game never
// gets to close it.
const mappingLease = 4 * time.Hour

// openPort asks the router to pass on the given UDP port. It returns the
// address the port can be reached at and a function that closes it again, or
// false if there is no router that would do it.
func openPort(ctx context.Context, port uint16) (netip.AddrPort, func(), bool) {
	for g := range gateways(ctx) {
		external, err := g.GetExternalIPAddressCtx(ctx)
		if err != nil {
			continue
		}
		ip, err := netip.ParseAddr(external)
		if err != nil || !public(ip) || g.LocalAddr() == nil {
			continue // this router is itself behind another one
		}
		err = g.AddPortMappingCtx(ctx, "", port, "UDP", port, g.LocalAddr().String(), true,
			"Chain Reaction", uint32(mappingLease.Seconds()))
		if err != nil {
			continue
		}
		return netip.AddrPortFrom(ip, port), func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = g.DeletePortMappingCtx(ctx, "", port, "UDP")
		}, true
	}
	return netip.AddrPort{}, nil, false
}

// gateways looks for routers offering any of the services, all at once because
// each search takes seconds.
func gateways(ctx context.Context) <-chan gateway {
	found := make(chan gateway, 16)
	var searches sync.WaitGroup
	search(ctx, &searches, found, internetgateway2.NewWANIPConnection1ClientsCtx)
	search(ctx, &searches, found, internetgateway2.NewWANIPConnection2ClientsCtx)
	search(ctx, &searches, found, internetgateway2.NewWANPPPConnection1ClientsCtx)
	go func() {
		searches.Wait()
		close(found)
	}()
	return found
}

func search[G gateway](ctx context.Context, searches *sync.WaitGroup, found chan<- gateway,
	find func(context.Context) ([]G, []error, error)) {
	searches.Go(func() {
		clients, _, _ := find(ctx)
		for _, c := range clients {
			select {
			case found <- c:
			default: // nobody has this many routers
			}
		}
	})
}

// shared is the range providers use for customers behind a common address.
var shared = netip.MustParsePrefix("100.64.0.0/10")

func public(ip netip.Addr) bool {
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !shared.Contains(ip)
}
