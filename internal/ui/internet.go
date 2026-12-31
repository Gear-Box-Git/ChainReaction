package ui

import (
	"context"
	"net/netip"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
	"github.com/Gear-Box-Git/ChainReaction/internal/netplay"
	"github.com/Gear-Box-Git/ChainReaction/internal/p2p"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

const (
	codeLimit = 400 // characters in a field for codes, with room to spare
	codeLine  = 38  // characters of a code per line
	codeStep  = 26.0
	besideX   = margin + columnWidth + 16 // buttons next to a field or code
	patience  = 40.0                      // seconds before suggesting that it will not work
)

const stuck = "Still trying. If your friend has entered the reply code, a router is probably blocking direct connections. Turning on UPnP in either router's settings, or using a different internet connection, can help."

// homeAddresses lists where a friend in the same home could reach us.
func homeAddresses() []netip.Addr {
	var out []netip.Addr
	for _, s := range netplay.LocalAddresses() {
		if a, err := netip.ParseAddr(s); err == nil && len(out) < 2 {
			out = append(out, a)
		}
	}
	return out
}

// internetScreen asks for a name and whether to send an invite or to use one.
type internetScreen struct {
	form         *form
	name, invite *field
	time         *choice // for the matches we invite to
	fail         string
}

func newInternetScreen(a *App, invite, fail string) *internetScreen {
	s := &internetScreen{
		name:   newField(columnField(280), "Your name", "Player", a.settings.Name, nameLimit),
		invite: newField(columnField(568), "Or enter a friend's invite code", "Paste the code here", invite, codeLimit),
		time:   newTimeChoice(384, a.settings.turnTime()),
		fail:   fail,
	}
	s.time.label = "Seconds per turn when you invite"
	create := func() {
		s.remember(a)
		a.show(newInviteScreen(a))
	}
	join := func() { s.join(a) }
	s.form = newForm(s.name, s.time,
		&button{rect: gfx.Rect{X: margin, Y: 456, W: 200, H: buttonHeight}, label: "Invite a friend", kind: primary, action: create},
		s.invite)
	if clipboardAvailable() {
		s.form.widgets = append(s.form.widgets, pasteButton(568, func(code string) {
			s.invite.set(code)
			join()
		}))
	}
	s.form.widgets = append(s.form.widgets,
		&button{rect: gfx.Rect{X: margin, Y: 636, W: 160, H: buttonHeight}, label: "Join", action: join},
		&button{rect: gfx.Rect{X: margin + 172, Y: 636, W: 104, H: buttonHeight}, label: "Back", kind: quiet, action: a.showTitle})
	s.form.submit = func() {
		if s.invite.value() == "" && (s.form.focused(s.name) || s.form.focused(s.time)) {
			create()
		} else {
			join()
		}
	}
	s.form.focusOn(s.name)
	if a.settings.Name != "" {
		s.form.focusOn(s.invite)
	}
	return s
}

func (s *internetScreen) remember(a *App) {
	a.settings.Name = s.name.value()
	a.settings.TurnTime = turnTimes[s.time.chosen]
	a.settings.save()
}

func (s *internetScreen) join(a *App) {
	if err := p2p.CheckInvite(s.invite.value()); err != nil {
		s.fail = sentence(err.Error())
		if s.invite.value() == "" {
			s.fail = "Enter the invite code your friend sent you."
		}
		s.form.focusOn(s.invite)
		return
	}
	s.remember(a)
	a.show(newGuestScreen(a, s.invite.value()))
}

func (s *internetScreen) close() {}

func (s *internetScreen) update(a *App, in *input) {
	if in.hit(ebiten.KeyEscape) {
		a.showTitle()
		return
	}
	s.form.update(a, in)
}

func (s *internetScreen) draw(c *gfx.Canvas) {
	heading(c, "Play over the internet", "Connect straight to a friend, wherever they are. One of you sends an invite and the other uses it.")
	s.form.draw(c)
	timeNote(c, margin+216, 480, s.time)
	failure(c, s.fail, 724)
}

// pasteButton hands the clipboard to use. y is that of the field beside it.
func pasteButton(y float64, use func(string)) *button {
	return &button{
		rect: gfx.Rect{X: besideX, Y: y + (fieldHeight-buttonHeight)/2, W: 96, H: buttonHeight}, label: "Paste",
		action: func() { use(readClipboard()) },
	}
}

// codeBox shows a code to send to the other player, with a button to copy it.
type codeBox struct {
	code   string
	y      float64 // top edge
	copy   *button
	share  *button
	copied float64 // seconds left of saying so
}

func newCodeBox(code string, y float64) *codeBox {
	b := &codeBox{code: code, y: y}
	if clipboardAvailable() {
		b.copy = &button{rect: gfx.Rect{X: besideX, Y: y, W: 96, H: buttonHeight}, label: "Copy", kind: primary}
		b.copy.action = func() {
			if writeClipboard(code) {
				b.copy.label, b.copied = "Copied", 2
			}
		}
	}
	if system != nil {
		b.share = &button{rect: gfx.Rect{X: besideX, Y: y + buttonHeight + 8, W: 96, H: buttonHeight}, label: "Share", kind: primary, action: func() { system.Share(code) }}
		b.copy.kind = secondary
	}
	return b
}

func (b *codeBox) widgets() []widget {
	var out []widget
	for _, w := range []*button{b.copy, b.share} {
		if w != nil {
			out = append(out, w)
		}
	}
	return out
}

func (b *codeBox) update(dt float64) {
	if b.copied > 0 {
		if b.copied -= dt; b.copied <= 0 {
			b.copy.label = "Copy"
		}
	}
}

func (b *codeBox) lines() []string {
	var out []string
	for rest := b.code; rest != ""; {
		n := min(codeLine, len(rest))
		out = append(out, rest[:n])
		rest = rest[n:]
	}
	return out
}

// bottom is the y below the box.
func (b *codeBox) bottom() float64 { return b.y + 20 + float64(len(b.lines()))*codeStep }

func (b *codeBox) draw(c *gfx.Canvas) {
	r := gfx.Rect{X: margin, Y: b.y, W: columnWidth, H: b.bottom() - b.y}
	c.FillRect(r, 6, theme.Panel)
	c.StrokeRect(r, 6, 1.5, theme.Line)
	for i, l := range b.lines() {
		c.Text(fit(l, theme.Body, sizeBody, columnWidth-2*fieldPadding), theme.Body, sizeBody, margin+fieldPadding, b.y+10+codeStep*(float64(i)+0.5), gfx.Left, theme.Text)
	}
}

// background runs f on a goroutine of its own. The function it returns
// abandons the result, passing it to discard if it still comes.
func background[T any](f func(context.Context) (T, error), discard func(T)) (<-chan outcome[T], func()) {
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan outcome[T], 1)
	go func() {
		v, err := f(ctx)
		result <- outcome[T]{v, err}
	}()
	return result, func() {
		cancel()
		go func() {
			if r := <-result; r.err == nil {
				discard(r.value)
			}
		}()
	}
}

type outcome[T any] struct {
	value T
	err   error
}

// inviteScreen shows an invite and waits for the friend who uses it.
type inviteScreen struct {
	form  *form
	wait  waiting
	since float64 // seconds since the reply was entered

	preparing <-chan outcome[*p2p.Host] // nil once the invite is there
	abandon   func()

	link    *p2p.Host
	m       *netplay.HostMatch
	box     *codeBox
	reply   *field
	tried   string // the last reply looked at
	replied bool
	fail    string
}

func newInviteScreen(a *App) *inviteScreen {
	s := &inviteScreen{form: newForm(cancelInternet(a))}
	local := homeAddresses()
	s.preparing, s.abandon = background(func(ctx context.Context) (*p2p.Host, error) {
		return p2p.NewHost(ctx, local)
	}, (*p2p.Host).Release)
	return s
}

func cancelInternet(a *App) *button {
	return &button{rect: gfx.Rect{X: margin, Y: 676, W: 120, H: buttonHeight}, label: "Cancel", action: func() { a.show(newInternetScreen(a, "", "")) }}
}

// open shows the invite once it is ready.
func (s *inviteScreen) open(a *App, h *p2p.Host) {
	s.preparing = nil
	s.link = h
	s.m = netplay.HostOn(orDefault(a.settings.Name, "Player 1"), a.settings.TurnTime, h)
	a.match = s.m // so that quitting right after waits for the router's port to close
	s.box = newCodeBox(h.Invite(), 268)
	y := s.box.bottom() + 64
	s.reply = newField(columnField(y), "Your friend's reply code", "Paste the code here", "", codeLimit)
	s.form = newForm(append(s.box.widgets(), s.reply)...)
	if clipboardAvailable() {
		s.form.widgets = append(s.form.widgets, pasteButton(y, func(code string) {
			s.reply.set(code)
			s.tried = "" // looked at again even if it is the same
			s.form.focusOn(s.reply)
		}))
	}
	s.form.widgets = append(s.form.widgets, cancelInternet(a))
	s.form.submit = func() { s.tried = "" }
	s.form.focusOn(s.reply)
}

func (s *inviteScreen) close() {
	if s.preparing != nil {
		s.abandon()
	}
	if s.m != nil {
		s.m.Close()
	}
}

func (s *inviteScreen) update(a *App, in *input) {
	if in.hit(ebiten.KeyEscape) {
		a.show(newInternetScreen(a, "", ""))
		return
	}
	s.wait.update(in.dt)
	if s.preparing != nil {
		select {
		case r := <-s.preparing:
			if r.err != nil {
				s.preparing = nil
				a.show(newInternetScreen(a, "", sentence(r.err.Error())))
				return
			}
			s.open(a, r.value)
		default:
		}
	}
	form := s.form
	form.update(a, in)
	if s.m == nil || s.form != form || a.screen != screen(s) {
		return
	}
	s.box.update(in.dt)
	s.read()
	if s.replied {
		s.since += in.dt
	}
	events := s.m.Poll()
	for _, e := range events {
		if _, ok := e.(match.RoundStarted); ok {
			m := s.m
			s.m = nil
			a.play(m, events)
			return
		}
		if e, ok := e.(match.Ended); ok {
			a.show(newInternetScreen(a, "", sentence(orDefault(e.Reason, "The invite is no longer valid"))))
			return
		}
	}
}

// read uses the reply as soon as it is complete.
func (s *inviteScreen) read() {
	v := s.reply.value()
	if v == s.tried {
		return
	}
	s.tried, s.fail = v, ""
	if v == "" {
		return
	}
	if err := s.link.AddReply(v); err != nil {
		s.fail = sentence(err.Error())
		return
	}
	s.replied, s.since = true, 0
}

func (s *inviteScreen) draw(c *gfx.Canvas) {
	if s.box == nil {
		heading(c, "Invite a friend", "Preparing your invite. This takes a few seconds.")
		s.wait.draw(c, margin+16, 284)
		s.form.draw(c)
		return
	}
	heading(c, "Invite a friend", "Send this code to your friend, in a chat for example. It contains your internet address, so give it to nobody else.")
	s.box.draw(c)
	s.form.draw(c)
	y := s.reply.rect.Y + fieldHeight + 32
	switch {
	case s.fail != "":
		failure(c, s.fail, y)
	case s.replied && s.since > patience:
		paragraph(c, stuck, margin, y, 560, theme.Text)
	case s.replied:
		paragraph(c, "Connecting to your friend. This can take a few seconds.", margin, y, 560, theme.Text)
	default:
		hint := "The code they enter gives them a reply code. If they are not connected by then, they send it to you and you enter it here."
		if !tablet {
			hint += " If Windows asks, let the game through the firewall."
		}
		paragraph(c, hint, margin, y, 560, theme.Muted)
	}
	s.wait.draw(c, margin+160, 700)
}

// guestScreen uses an invite and shows the reply to send back.
type guestScreen struct {
	form   *form
	invite string
	wait   waiting
	since  float64 // seconds since the reply was shown

	preparing <-chan outcome[*p2p.Guest] // nil once the reply is there
	joining   <-chan outcome[*netplay.ClientMatch]
	abandon   func() // gives up whichever of the two is going on

	box      *codeBox
	hopeless bool
}

func newGuestScreen(a *App, invite string) *guestScreen {
	s := &guestScreen{form: newForm(cancelInternet(a)), invite: invite}
	local := homeAddresses()
	s.preparing, s.abandon = background(func(ctx context.Context) (*p2p.Guest, error) {
		return p2p.NewGuest(ctx, invite, local)
	}, (*p2p.Guest).Release)
	return s
}

// open shows the reply once it is ready, and starts trying to connect.
func (s *guestScreen) open(a *App, g *p2p.Guest) {
	s.preparing = nil
	s.hopeless = g.Hopeless()
	s.box = newCodeBox(g.Reply(), 268)
	s.form = newForm(append(s.box.widgets(), cancelInternet(a))...)
	name := orDefault(a.settings.Name, "Player 2")
	s.joining, s.abandon = background(func(ctx context.Context) (*netplay.ClientMatch, error) {
		return netplay.JoinVia(ctx, name, g)
	}, (*netplay.ClientMatch).Close)
}

func (s *guestScreen) close() {
	if s.preparing != nil || s.joining != nil {
		s.abandon()
	}
}

func (s *guestScreen) update(a *App, in *input) {
	if in.hit(ebiten.KeyEscape) {
		a.show(newInternetScreen(a, "", ""))
		return
	}
	s.wait.update(in.dt)
	select {
	case r := <-s.preparing:
		if r.err != nil {
			s.preparing = nil
			a.show(newInternetScreen(a, s.invite, sentence(r.err.Error())))
			return
		}
		s.open(a, r.value)
	case r := <-s.joining:
		s.joining = nil
		if r.err != nil {
			a.show(newInternetScreen(a, "", sentence(r.err.Error())))
			return
		}
		a.play(r.value, nil)
		return
	default:
	}
	if s.box != nil {
		s.since += in.dt
		s.box.update(in.dt)
	}
	s.form.update(a, in)
}

func (s *guestScreen) draw(c *gfx.Canvas) {
	if s.box == nil {
		heading(c, "Join a friend", "Reading the invite and checking your connection. This takes a few seconds.")
		s.wait.draw(c, margin+16, 284)
		s.form.draw(c)
		return
	}
	heading(c, "Join a friend", "Send this reply code back to your friend. The game starts by itself once you are connected, sometimes before they enter it.")
	s.box.draw(c)
	s.form.draw(c)
	y := s.box.bottom() + 36
	switch {
	case s.hopeless:
		paragraph(c, "Your router and your friend's both block direct connections, so this is unlikely to work. Turning on UPnP in either router's settings, or using a different internet connection, can help.", margin, y, 560, theme.Text)
	case s.since > 3*patience:
		paragraph(c, stuck, margin, y, 560, theme.Text)
	default:
		paragraph(c, "Trying to reach your friend. Keep this screen open until they have entered the code.", margin, y, 560, theme.Muted)
	}
	s.wait.draw(c, margin+160, 700)
}
