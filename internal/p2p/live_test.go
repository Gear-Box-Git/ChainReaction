package p2p

import (
	"context"
	"net/netip"
	"os"
	"testing"
	"time"
)

// Uses the real internet, so it runs only on request.
func TestLive(t *testing.T) {
	if os.Getenv("P2P_LIVE") == "" {
		t.Skip("P2P_LIVE is not set")
	}
	local := []netip.Addr{netip.MustParseAddr("127.0.0.1")}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	start := time.Now()
	h, err := NewHost(ctx, local)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Release()
	t.Logf("host ready after %v with %d addresses, strict %v", time.Since(start), len(h.addrs), h.strict)
	g, err := NewGuest(ctx, h.Invite(), local)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Release()
	if err := h.AddReply(g.Reply()); err != nil {
		t.Fatal(err)
	}
	conn, err := g.Dial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	greet(t, h, conn)
}
