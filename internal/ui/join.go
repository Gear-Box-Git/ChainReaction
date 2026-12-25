package ui

import (
	"context"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
	"github.com/Gear-Box-Git/ChainReaction/internal/netplay"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

type joined struct {
	m   match.Match
	err error
}

// joinScreen asks for a name and an address and connects to a host.
type joinScreen struct {
	form          *form
	name, address *field
	connect, back *button
	fail          string

	result chan joined        // nil unless connecting
	stop   context.CancelFunc // abandons the attempt
	wait   waiting
}

func newJoinScreen(a *App) *joinScreen {
	s := &joinScreen{
		name:    newField(columnField(284), "Your name", "Player 2", a.settings.Name, nameLimit),
		address: newField(columnField(388), "Host's address", "192.168.1.20", a.settings.Address, 64),
	}
	start := func() { s.start(a) }
	s.connect = &button{rect: gfx.Rect{X: margin, Y: 492, W: 160, H: buttonHeight}, label: "Join", kind: primary, action: start}
	s.back = &button{rect: gfx.Rect{X: margin + 172, Y: 492, W: 104, H: buttonHeight}, kind: quiet, action: func() { s.leave(a) }}
	s.form = newForm(s.name, s.address, s.connect, s.back)
	s.form.submit = start
	s.form.focusOn(s.address)
	if a.settings.Name == "" {
		s.form.focusOn(s.name)
	}
	s.label()
	return s
}

func (s *joinScreen) start(a *App) {
	addr := s.address.value()
	if addr == "" {
		s.fail = "Enter the address shown on the host's screen."
		s.form.focusOn(s.address)
		return
	}
	a.settings.Name, a.settings.Address = s.name.value(), addr
	a.settings.save()
	s.fail = ""
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan joined, 1)
	s.result, s.stop = result, cancel
	name := orDefault(s.name.value(), "Player 2")
	go func() {
		m, err := netplay.Join(ctx, name, addr)
		if err != nil {
			result <- joined{err: err}
			return
		}
		result <- joined{m: m}
	}()
	s.label()
}

// leave cancels a running attempt, or goes back if there is none.
func (s *joinScreen) leave(a *App) {
	if s.result == nil {
		a.showTitle()
		return
	}
	s.close()
	s.label()
	s.form.focusOn(s.address)
}

// close abandons a running attempt. It may still succeed at the last moment,
// in which case the host must not be left with a ghost.
func (s *joinScreen) close() {
	if s.result == nil {
		return
	}
	s.stop()
	go func(result chan joined) {
		if r := <-result; r.m != nil {
			r.m.Close()
		}
	}(s.result)
	s.result = nil
}

// label matches the controls to whether an attempt is running.
func (s *joinScreen) label() {
	busy := s.result != nil
	s.name.disabled, s.address.disabled, s.connect.disabled = busy, busy, busy
	s.connect.label, s.back.label = "Join", "Back"
	if busy {
		s.connect.label, s.back.label = "Joining", "Cancel"
	}
}

func (s *joinScreen) update(a *App, in *input) {
	if in.hit(ebiten.KeyEscape) {
		s.leave(a)
		return
	}
	s.form.update(a, in)
	if s.result == nil {
		return
	}
	s.wait.update(in.dt)
	select {
	case r := <-s.result:
		s.stop()
		s.result = nil
		s.label()
		if r.err != nil {
			s.fail = sentence(r.err.Error())
			s.form.focusOn(s.address)
			return
		}
		a.play(r.m, nil)
	default:
	}
}

func (s *joinScreen) draw(c *gfx.Canvas) {
	heading(c, "Join a LAN game", "The other player hosts the game first. The address is shown on their screen.")
	s.form.draw(c)
	if s.result != nil {
		c.Text("Looking for the game at "+fit(s.address.value(), theme.Body, sizeBody, 380), theme.Body, sizeBody, margin, 584, gfx.Left, theme.Muted)
		s.wait.draw(c, margin+312, 516)
	}
	failure(c, s.fail, 584)
}
