package ui

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

// turnTimes are the seconds per turn to choose from.
var turnTimes = []int{5, 10, 15, 20, 30, 60}

const defaultTurnTime = 10

// Options of countdownScreen.opponent.
const (
	againstComputer = iota
	againstFriend
)

// countdownScreen sets up a match in which every turn has a time limit.
type countdownScreen struct {
	form     *form
	opponent *choice
	names    [2]*field
	level    *choice // in the place of the second name against the computer
	time     *choice
	start    *button
	back     *button
}

func newCountdownScreen(a *App) *countdownScreen {
	s := &countdownScreen{
		opponent: &choice{rect: columnField(268), label: "Opponent", options: []string{"Computer", "Friend beside you"}, hover: -1},
		level:    newLevelChoice(468, a.settings.level()),
		time:     &choice{rect: columnField(568), label: "Seconds per turn", chosen: a.settings.turnTime(), hover: -1},
	}
	if a.settings.Friend {
		s.opponent.chosen = againstFriend
	}
	for i := range s.names {
		name := "Player " + itoa(i+1)
		s.names[i] = newField(columnField(368+float64(i)*100), name, name, a.settings.Players[i], nameLimit)
		s.names[i].swatch = game.Player(i + 1)
	}
	for _, n := range turnTimes {
		s.time.options = append(s.time.options, itoa(n))
	}
	start := func() { s.play(a) }
	s.start = &button{rect: gfx.Rect{X: margin, Y: 660, W: 160, H: buttonHeight}, label: "Start game", kind: primary, action: start}
	s.back = &button{rect: gfx.Rect{X: margin + 172, Y: 660, W: 104, H: buttonHeight}, label: "Back", kind: quiet, action: a.showTitle}
	s.form = newForm(s.opponent, s.names[0], s.second(), s.time, s.start, s.back)
	s.form.submit = start
	s.form.focusOn(s.opponent)
	return s
}

// second is the widget that describes the chosen opponent.
func (s *countdownScreen) second() widget {
	if s.opponent.chosen == againstFriend {
		return s.names[1]
	}
	return s.level
}

func (s *countdownScreen) play(a *App) {
	seconds := turnTimes[s.time.chosen]
	names := [2]string{s.names[0].value(), s.names[1].value()}
	a.settings.Players = names
	a.settings.TurnTime = seconds
	a.settings.Friend = s.opponent.chosen == againstFriend
	var m match.Match
	if a.settings.Friend {
		m = match.NewLocal(names)
	} else {
		level := s.level.chosen
		a.settings.Level = &level
		m = newSoloMatch(names[0], level)
	}
	a.settings.save()
	a.playTimed(m, seconds)
}

func (s *countdownScreen) close() {}

func (s *countdownScreen) update(a *App, in *input) {
	if in.hit(ebiten.KeyEscape) {
		a.showTitle()
		return
	}
	s.form.update(a, in)
	s.form.widgets[2] = s.second()
}

func (s *countdownScreen) draw(c *gfx.Canvas) {
	heading(c, "Beat the countdown", "Place your orb before time runs out, or it lands in a random cell.")
	s.form.draw(c)
}
