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
	time  *choice
}

func newSoloScreen(a *App) *soloScreen {
	s := &soloScreen{
		name:  newField(columnField(284), "Your name", "Player 1", a.settings.Players[0], nameLimit),
		level: newLevelChoice(388, a.settings.level()),
		time:  newTimeChoice(532, a.settings.turnTime()),
	}
	s.name.swatch = game.P1
	start := func() {
		level := s.level.chosen
		a.settings.Players[0] = s.name.value()
		a.settings.Level = &level
		a.settings.TurnTime = turnTimes[s.time.chosen]
		a.settings.save()
		a.play(newSoloMatch(s.name.value(), level, a.settings.TurnTime), nil)
	}
	s.form = newForm(s.name, s.level, s.time,
		&button{rect: gfx.Rect{X: margin, Y: 636, W: 160, H: buttonHeight}, label: "Start game", kind: primary, action: start},
		&button{rect: gfx.Rect{X: margin + 172, Y: 636, W: 104, H: buttonHeight}, label: "Back", kind: quiet, action: a.showTitle},
	)
	s.form.submit = start
	s.form.focusOn(s.name)
	return s
}

func newLevelChoice(y float64, chosen int) *choice {
	o := &choice{rect: columnField(y), label: "Level", chosen: chosen, hover: -1}
	for _, l := range levels {
		o.options = append(o.options, l.name)
	}
	return o
}

// newSoloMatch starts a match between the named player and the computer.
func newSoloMatch(name string, level, turnTime int) *match.Solo {
	return match.NewSolo([2]string{name, "Computer"}, turnTime, func(b game.Board, me game.Player) game.Pos {
		return ai.Choose(b, me, ai.Level(level), rand.Uint64())
	})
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
	timeNote(c, margin, 724, s.time)
}
