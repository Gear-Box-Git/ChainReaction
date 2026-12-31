package ui

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
	"github.com/Gear-Box-Git/ChainReaction/internal/netplay"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// hostScreen asks for a name, then shows where to reach this machine until an
// opponent joins.
type hostScreen struct {
	form *form
	name *field
	time *choice
	fail string

	m         *netplay.HostMatch // nil until hosting
	addresses []string
	copied    *button // says so for a moment after copying its address
	copiedFor float64 // seconds left of that
	wait      waiting
}

func newHostScreen(a *App) *hostScreen {
	s := &hostScreen{
		name: newField(columnField(284), "Your name", "Player 1", a.settings.Name, nameLimit),
		time: newTimeChoice(388, a.settings.turnTime()),
	}
	start := func() { s.start(a) }
	s.form = newForm(s.name, s.time,
		&button{rect: gfx.Rect{X: margin, Y: 492, W: 200, H: buttonHeight}, label: "Open the game", kind: primary, action: start},
		&button{rect: gfx.Rect{X: margin + 212, Y: 492, W: 104, H: buttonHeight}, label: "Back", kind: quiet, action: a.showTitle},
	)
	s.form.submit = start
	s.form.focusOn(s.name)
	return s
}

// Rows of the address list.
const (
	addressY    = 268.0
	addressStep = 60.0
	addressMax  = 3 // more than this is virtual adapters, not the network card
)

func (s *hostScreen) start(a *App) {
	a.settings.Name = s.name.value()
	a.settings.TurnTime = turnTimes[s.time.chosen]
	a.settings.save()
	m, err := netplay.Host(orDefault(s.name.value(), "Player 1"), a.port, a.settings.TurnTime)
	if err != nil {
		s.fail = sentence(err.Error())
		return
	}
	s.m = m
	s.addresses = netplay.LocalAddresses()
	s.addresses = s.addresses[:min(len(s.addresses), addressMax)]
	if m.Port() != netplay.DefaultPort {
		for i := range s.addresses {
			s.addresses[i] += ":" + itoa(m.Port())
		}
	}
	cancel := &button{rect: gfx.Rect{X: margin, Y: 640, W: 120, H: buttonHeight}, label: "Cancel", action: a.showTitle}
	s.form = newForm()
	if clipboardAvailable() {
		for i, addr := range s.addresses {
			y := addressY + float64(i)*addressStep
			b := &button{rect: gfx.Rect{X: margin + 464, Y: y - buttonHeight/2, W: 96, H: buttonHeight}, label: "Copy"}
			b.action = func() {
				if writeClipboard(addr) {
					s.copied, s.copiedFor = b, 2
				}
			}
			s.form.widgets = append(s.form.widgets, b)
		}
	}
	s.form.widgets = append(s.form.widgets, cancel)
}

// close stops hosting, unless the match has been handed over to the game.
func (s *hostScreen) close() {
	if s.m != nil {
		s.m.Close()
	}
}

func (s *hostScreen) update(a *App, in *input) {
	if in.hit(ebiten.KeyEscape) {
		a.showTitle()
		return
	}
	if s.copied != nil {
		s.copiedFor -= in.dt
		s.copied.label = "Copied"
		if s.copiedFor <= 0 {
			s.copied.label, s.copied = "Copy", nil
		}
	}
	s.wait.update(in.dt)
	s.form.update(a, in)
	if s.m == nil {
		return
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
			s.m.Close()
			*s = *newHostScreen(a)
			s.fail = sentence(orDefault(e.Reason, "Hosting stopped"))
			return
		}
	}
}

func (s *hostScreen) draw(c *gfx.Canvas) {
	if s.m == nil {
		heading(c, "Host a LAN game", "The other player joins from a computer or tablet on the same network. You play orange and open the first round.")
		s.form.draw(c)
		timeNote(c, margin, 580, s.time)
		failure(c, s.fail, 616)
		return
	}
	heading(c, "Waiting for a player", "On the other device, choose Join a LAN game and enter this address.")
	y := addressY
	for _, addr := range s.addresses {
		c.Text(fit(addr, theme.DisplayBold, 48, 448), theme.DisplayBold, 48, margin-2, y, gfx.Left, theme.Text)
		y += addressStep
	}
	if len(s.addresses) == 0 {
		y = paragraph(c, "This device does not seem to be on a network. Connect it to the same Wi-Fi or router as the other one, then try again.", margin, y, 560, theme.Text)
	}
	y += 4
	if len(s.addresses) > 1 {
		y = paragraph(c, "This device is on more than one network. Start with the first address, and try the next if it does not connect.", margin, y, 560, theme.Muted) + 12
	}
	y = paragraph(c, "Port "+itoa(s.m.Port()), margin, y, 560, theme.Muted) + 12
	if tablet {
		paragraph(c, "Both devices have to be on the same Wi-Fi. Guest networks often keep devices apart, so use the main one.", margin, y, 560, theme.Muted)
	} else {
		paragraph(c, "Windows may ask whether to let Chain Reaction through the firewall. Allow it on private networks, or nobody can reach you.", margin, y, 560, theme.Muted)
	}
	s.wait.draw(c, margin+160, 664)
	s.form.draw(c)
}
