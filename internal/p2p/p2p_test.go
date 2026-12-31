package p2p

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
	"github.com/Gear-Box-Git/ChainReaction/internal/netplay"
)

func invite(t *testing.T, w *world, kind nat, upnp bool) *Host {
	t.Helper()
	h, err := newHost(t.Context(), w.home("81.2.3.4", kind, upnp))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func accept(t *testing.T, w *world, invite string, kind nat) *Guest {
	t.Helper()
	g, err := newGuest(t.Context(), invite, w.home("92.5.6.7", kind, false))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestWhichRoutersConnect(t *testing.T) {
	names := map[nat]string{open_: "open", byAddress: "by address", byPort: "by port", symmetricNAT: "symmetric"}
	const (
		never = iota
		withReply
		withInviteAlone
	)
	for _, c := range []struct {
		host  nat
		upnp  bool
		guest nat
		want  int
	}{
		{open_, false, open_, withInviteAlone},
		{open_, false, symmetricNAT, withInviteAlone},
		{byAddress, false, byPort, withReply},
		{byAddress, false, symmetricNAT, withReply},
		{byPort, false, open_, withReply},
		{byPort, false, byPort, withReply},
		{byPort, false, symmetricNAT, never},
		{symmetricNAT, false, open_, withReply},
		{symmetricNAT, false, byAddress, withReply},
		{symmetricNAT, false, byPort, never},
		{symmetricNAT, false, symmetricNAT, never},
		{byPort, true, byPort, withInviteAlone},
		{symmetricNAT, true, symmetricNAT, withInviteAlone},
	} {
		name := names[c.host] + " to " + names[c.guest]
		if c.upnp {
			name = "opened " + name
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w := newWorld()
				h := invite(t, w, c.host, c.upnp)
				defer h.Release()
				g := accept(t, w, h.Invite(), c.guest)
				defer g.Release()
				if want := c.host == symmetricNAT && c.guest == symmetricNAT && !c.upnp; g.Hopeless() != want {
					t.Errorf("Hopeless = %v", !want)
				}
				connects := func() bool {
					ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
					defer cancel()
					conn, err := g.Dial(ctx)
					if err != nil {
						return false
					}
					defer conn.Close()
					greet(t, h, conn)
					return true
				}
				if got := connects(); got != (c.want == withInviteAlone) {
					t.Fatalf("connected without a reply: %v", got)
				}
				if err := h.AddReply(g.Reply()); err != nil {
					t.Fatal(err)
				}
				if got := connects(); got != (c.want != never) {
					t.Fatalf("connected with a reply: %v", got)
				}
			})
		})
	}
}

// greet sends something each way over a fresh connection.
func greet(t *testing.T, h *Host, guest net.Conn) {
	t.Helper()
	if _, err := guest.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	host, err := h.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	buf := make([]byte, 5)
	if _, err := io.ReadFull(host, buf); err != nil || string(buf) != "hello" {
		t.Fatalf("%q, %v", buf, err)
	}
	if _, err := host.Write([]byte("howdy")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(guest, buf); err != nil || string(buf) != "howdy" {
		t.Fatalf("%q, %v", buf, err)
	}
}

// A long wait for the reply must not cost the host its place in the router.
func TestReplyAfterAnHour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld()
		h := invite(t, w, byPort, false)
		defer h.Release()
		time.Sleep(time.Hour)
		g := accept(t, w, h.Invite(), byPort)
		defer g.Release()
		if err := h.AddReply(g.Reply()); err != nil {
			t.Fatal(err)
		}
		conn, err := g.Dial(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		greet(t, h, conn)
		conn.Close()
	})
}

func TestStrangersStayOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld()
		h := invite(t, w, open_, false)
		defer h.Release()
		c, _ := parseCode(h.Invite(), kindInvite)
		c.key[0]++
		g := accept(t, w, c.String(), open_)
		defer g.Release()
		if err := h.AddReply(g.Reply()); err == nil {
			t.Error("took a reply to another invite")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		if conn, err := g.Dial(ctx); err == nil {
			conn.Close()
			t.Fatal("got in with the wrong secret")
		}
	})
}

func TestOffline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld()
		w.down = true
		if _, err := newHost(t.Context(), w.home("81.2.3.4", open_, false)); !errors.Is(err, errOffline) {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := newHost(ctx, w.home("81.2.3.4", open_, false)); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	})
}

// Plays over a connection between two homes, loses it and gets it back.
func TestMatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld()
		h := invite(t, w, byPort, false)
		host := netplay.HostOn("Ann", 0, h)
		g := accept(t, w, h.Invite(), byPort)
		if err := h.AddReply(g.Reply()); err != nil {
			t.Fatal(err)
		}
		guest, err := netplay.JoinVia(t.Context(), "Bo", g)
		if err != nil {
			t.Fatal(err)
		}
		next := func(m match.Match) match.Event {
			t.Helper()
			var buffered []match.Event
			for range 6000 {
				if buffered = m.Poll(); len(buffered) > 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if len(buffered) != 1 {
				t.Fatalf("got %d events: %+v", len(buffered), buffered)
			}
			return buffered[0]
		}
		both := func(want match.Event) {
			t.Helper()
			for _, m := range []match.Match{host, guest} {
				if e := next(m); reflect.TypeOf(e) != reflect.TypeOf(want) {
					t.Fatalf("got %T %+v, want %T", e, e, want)
				}
			}
		}
		both(match.RoundStarted{})
		host.Submit(game.Pos{})
		both(match.MovePlayed{})
		set := func(down bool) {
			w.mu.Lock()
			w.down = down
			w.mu.Unlock()
		}
		set(true)
		both(match.ConnectionLost{})
		time.Sleep(20 * time.Second)
		set(false)
		both(match.RoundStarted{})
		guest.Submit(game.Pos{Row: 3})
		both(match.MovePlayed{})
		guest.Close()
		<-guest.Done()
		if e, ok := next(host).(match.Ended); !ok || e.Reason != "Bo left the match" {
			t.Fatalf("%+v", e)
		}
		<-host.Done()
	})
}

func TestCodes(t *testing.T) {
	c := code{kind: kindInvite, key: make([]byte, secretSize), strict: true, addrs: []netip.AddrPort{
		netip.MustParseAddrPort("81.2.3.4:50000"), netip.MustParseAddrPort("[2001:db8::1]:4000"),
	}}
	s := c.String()
	for _, pasted := range []string{s, strings.ToLower(s), "\"" + s[:30] + "\r\n " + s[30:] + "\"\n"} {
		if got, err := parseCode(pasted, kindInvite); err != nil || !reflect.DeepEqual(got, c) {
			t.Errorf("%q: %+v, %v", pasted, got, err)
		}
	}
	reply := code{kind: kindReply, key: make([]byte, tagSize), addrs: c.addrs}.String()
	for pasted, want := range map[string]string{
		"":              "not an invite code",
		"192.168.1.20":  "not an invite code",
		s[:len(s)-4]:    "missing",
		s[:9] + s[10:]:  "",
		reply:           "is a reply code",
		"A" + s[1:]:     "missing",
		s + s:           "",
		s[:8] + "10189": "",
	} {
		if _, err := parseCode(pasted, kindInvite); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", pasted, err)
		}
	}
	if _, err := parseCode(s, kindReply); err == nil || !strings.Contains(err.Error(), "is an invite code") {
		t.Error(err)
	}
}

func FuzzParseCode(f *testing.F) {
	f.Add(code{kind: kindInvite, key: make([]byte, secretSize), addrs: []netip.AddrPort{netip.MustParseAddrPort("1.2.3.4:5")}}.String())
	f.Fuzz(func(t *testing.T, s string) {
		for _, k := range []kind{kindInvite, kindReply} {
			if c, err := parseCode(s, k); err == nil && (len(c.addrs) == 0 || len(c.addrs) > maxAddrs) {
				t.Fatalf("%+v", c)
			}
		}
	})
}

func TestParseBinding(t *testing.T) {
	id := transaction{1, 2, 3}
	want := netip.MustParseAddrPort("81.2.3.4:50000")
	good := answer(bindingRequest(id), want)
	if got, ok := parseBinding(good, id); !ok || got != want {
		t.Fatal(got, ok)
	}
	if _, ok := parseBinding(good, transaction{}); ok {
		t.Error("took the answer to another request")
	}
	for n := range good {
		if _, ok := parseBinding(good[:n], id); ok {
			t.Errorf("took %d bytes of an answer", n)
		}
	}
}
