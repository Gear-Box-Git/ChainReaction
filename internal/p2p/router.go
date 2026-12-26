package p2p

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"sync"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"
	"github.com/huin/goupnp/httpu"
	"github.com/huin/goupnp/ssdp"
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

// openPort asks one of the routers to pass on the given UDP port. It returns the
// address the port can be reached at and a function that closes it again, or
// false if there is no router that would do it.
func openPort(ctx context.Context, port uint16, routers <-chan gateway) (netip.AddrPort, func(), bool) {
	for g := range routers {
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

// gatewaysFrom does the same from the given addresses of ours. gateways finds
// those out by itself, which Android does not allow.
func gatewaysFrom(ctx context.Context, local []netip.Addr) <-chan gateway {
	found := make(chan gateway, 16)
	var searches sync.WaitGroup
	for _, ip := range local {
		searchFrom(ctx, &searches, found, ip, internetgateway2.URN_WANIPConnection_1, internetgateway2.NewWANIPConnection1ClientsByURLCtx)
		searchFrom(ctx, &searches, found, ip, internetgateway2.URN_WANIPConnection_2, internetgateway2.NewWANIPConnection2ClientsByURLCtx)
		searchFrom(ctx, &searches, found, ip, internetgateway2.URN_WANPPPConnection_1, internetgateway2.NewWANPPPConnection1ClientsByURLCtx)
	}
	go func() {
		searches.Wait()
		close(found)
	}()
	return found
}

func searchFrom[G gateway](ctx context.Context, searches *sync.WaitGroup, found chan<- gateway, ip netip.Addr,
	service string, connect func(context.Context, *url.URL) ([]G, error)) {
	searches.Go(func() {
		client, err := httpu.NewHTTPUClientAddr(ip.String())
		if err != nil {
			return
		}
		defer client.Close()
		waiting, cancel := context.WithTimeout(ctx, searchTime)
		defer cancel()
		answers, _ := ssdp.RawSearch(waiting, client, service, 3)
		for _, a := range answers {
			location, err := a.Location()
			if err != nil {
				continue
			}
			clients, _ := connect(ctx, location)
			for _, c := range clients {
				select {
				case found <- reached{c, ip.AsSlice()}:
				default:
				}
			}
		}
	})
}

// searchTime is how long routers get to answer.
const searchTime = 2 * time.Second

// reached is a gateway together with our address that it was found from.
type reached struct {
	gateway
	from net.IP
}

func (r reached) LocalAddr() net.IP { return r.from }

// shared is the range providers use for customers behind a common address.
var shared = netip.MustParsePrefix("100.64.0.0/10")

func public(ip netip.Addr) bool {
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !shared.Contains(ip)
}
