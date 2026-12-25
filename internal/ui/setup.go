package ui

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// nameLimit is the longest player name in characters.
const nameLimit = 16

// The screens outside the game share one column of fields and buttons.
const (
	columnWidth = 448.0
	headY       = 136.0
)

func heading(c *gfx.Canvas, title, intro string) {
	c.Text(title, theme.DisplayBold, sizeTitle, margin-2, headY, gfx.Left, theme.Text)
	paragraph(c, intro, margin, headY+52, 560, theme.Muted)
}

func columnField(y float64) gfx.Rect {
	return gfx.Rect{X: margin, Y: y, W: columnWidth, H: fieldHeight}
}

// setupScreen asks for the names of two players sharing this machine.
type setupScreen struct {
	form  *form
	names [2]*field
}

func newSetupScreen(a *App) *setupScreen {
	s := &setupScreen{}
	for i := range s.names {
		y := 284 + float64(i)*104
		s.names[i] = newField(columnField(y), "Player "+itoa(i+1), "Player "+itoa(i+1), a.settings.Players[i], nameLimit)
		s.names[i].swatch = game.Player(i + 1)
	}
	start := func() {
		names := [2]string{s.names[0].value(), s.names[1].value()}
		a.settings.Players = names
		a.settings.save()
		a.play(match.NewLocal(names), nil)
	}
	s.form = newForm(s.names[0], s.names[1],
		&button{rect: gfx.Rect{X: margin, Y: 492, W: 160, H: buttonHeight}, label: "Start game", kind: primary, action: start},
		&button{rect: gfx.Rect{X: margin + 172, Y: 492, W: 104, H: buttonHeight}, label: "Back", kind: quiet, action: a.showTitle},
	)
	s.form.submit = start
	s.form.focusOn(s.names[0])
	return s
}

func (s *setupScreen) close() {}

func (s *setupScreen) update(a *App, in *input) {
	if in.hit(ebiten.KeyEscape) {
		a.showTitle()
		return
	}
	s.form.update(a, in)
}

func (s *setupScreen) draw(c *gfx.Canvas) {
	heading(c, "Two players, one computer", "Take turns at the same screen. Orange opens the first round, and whoever went second opens the next.")
	s.form.draw(c)
}
