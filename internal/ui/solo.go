package ui

import (
	"math/rand/v2"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/ai"
	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// levels describes the computer's levels in the order of ai.Level.
var levels = [ai.Levels]struct{ name, about string }{
	ai.Easy:   {"Easy", "Sees only its own next move, and sometimes just guesses."},
	ai.Medium: {"Medium", "Considers how you could answer each of its moves."},
	ai.Hard:   {"Hard", "Plans several turns ahead and punishes loose cells."},
}

// soloScreen sets up a match against the computer.
type soloScreen struct {
	form  *form
	name  *field
	level *choice
}

func newSoloScreen(a *App) *soloScreen {
	s := &soloScreen{
		name:  newField(columnField(284), "Your name", "Player 1", a.settings.Players[0], nameLimit),
		level: &choice{rect: columnField(388), label: "Level", chosen: a.settings.level(), hover: -1},
	}
	s.name.swatch = game.P1
	for _, l := range levels {
		s.level.options = append(s.level.options, l.name)
	}
	start := func() {
		level := s.level.chosen
		a.settings.Players[0] = s.name.value()
		a.settings.Level = &level
		a.settings.save()
		think := func(b game.Board, me game.Player) game.Pos {
			return ai.Choose(b, me, ai.Level(level), rand.Uint64())
		}
		a.play(match.NewSolo([2]string{s.name.value(), "Computer"}, think), nil)
	}
	s.form = newForm(s.name, s.level,
		&button{rect: gfx.Rect{X: margin, Y: 520, W: 160, H: buttonHeight}, label: "Start game", kind: primary, action: start},
		&button{rect: gfx.Rect{X: margin + 172, Y: 520, W: 104, H: buttonHeight}, label: "Back", kind: quiet, action: a.showTitle},
	)
	s.form.submit = start
	s.form.focusOn(s.name)
	return s
}

func (s *soloScreen) close() {}

func (s *soloScreen) update(a *App, in *input) {
	if in.hit(ebiten.KeyEscape) {
		a.showTitle()
		return
	}
	s.form.update(a, in)
}

func (s *soloScreen) draw(c *gfx.Canvas) {
	heading(c, "Play against the computer", "You are orange and open the first round. Openings then alternate.")
	s.form.draw(c)
	c.Text(levels[s.level.chosen].about, theme.Body, sizeBody, margin, 468, gfx.Left, theme.Muted)
}
