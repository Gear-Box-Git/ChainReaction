package ui

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// margin is the left edge shared by the screens outside the game.
const margin = 96.0

type titleScreen struct {
	form  *form
	sound *button
}

func newTitleScreen(a *App) *titleScreen {
	row := func(i int) gfx.Rect { return gfx.Rect{X: margin, Y: 336 + float64(i)*56, W: 320, H: buttonHeight} }
	small := func(x, w float64) gfx.Rect { return gfx.Rect{X: x, Y: 684, W: w, H: buttonHeight} }
	s := &titleScreen{sound: a.newSoundButton(small(margin+115, 108))}
	s.form = newForm(
		&button{rect: row(0), label: "Play against the computer", kind: primary, menu: true, action: func() { a.show(newSoloScreen(a)) }},
		&button{rect: row(1), label: "Two players, one screen", menu: true, action: func() { a.show(newSetupScreen(a)) }},
		&button{rect: row(2), label: "Beat the countdown", menu: true, action: func() { a.show(newCountdownScreen(a)) }},
		&button{rect: row(3), label: "Play over the internet", menu: true, action: func() { a.show(newInternetScreen(a, "", "")) }},
		&button{rect: row(4), label: "Host a LAN game", menu: true, action: func() { a.show(newHostScreen(a)) }},
		&button{rect: row(5), label: "Join a LAN game", menu: true, action: func() { a.show(newJoinScreen(a)) }},
		&button{rect: small(margin-9, 120), label: "How to play", kind: quiet, action: func() { a.show(newHelpScreen(a)) }},
		s.sound,
	)
	if !tablet { // where apps are left rather than ended
		s.form.widgets = append(s.form.widgets,
			&button{rect: small(margin+227, 84), label: "Quit", kind: quiet, action: func() { a.quit = true }})
	}
	return s
}

func (s *titleScreen) close() {}

func (s *titleScreen) update(a *App, in *input) {
	if system != nil && in.hit(ebiten.KeyEscape) {
		system.Leave()
	}
	if in.letter("m") {
		a.toggleSound()
	}
	a.syncSoundButton(s.sound)
	s.form.arrows(in)
	s.form.update(a, in)
}

func (s *titleScreen) draw(c *gfx.Canvas) {
	wordmark(c, "Cha", "n", margin-4, 164, game.P1)
	wordmark(c, "React", "on", margin-4, 260, game.P2)
	s.form.draw(c)
}

// wordmark draws before+"i"+after in display type with an orb for the i's dot.
func wordmark(c *gfx.Canvas, before, after string, x, y float64, dot game.Player) {
	const size = 104.0
	src := theme.DisplayBold
	stem := gfx.TextWidth("ı", src, size)
	at := x + gfx.TextWidth(before, src, size)
	c.Text(before+"ı"+after, src, size, x, y, gfx.Left, theme.Text)
	c.FillCircle(at+stem/2, y-35, 10, theme.PlayerColor(dot))
}
