package ui

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/boardview"
	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// figure is a window onto a small piece of a real board that repeats one move.
type figure struct {
	view     *boardview.View
	frame    gfx.Rect
	before   game.Board
	turn     game.Turn
	wait     float64
	finished bool
}

// Figures show three cells by three. The board behind is large enough that the
// rest of it falls outside the frame.
const (
	figureCell = 72.0
	figureSide = 3 * figureCell
)

// newFigure frames the cells from top left onwards, replays setup without
// showing it, and then keeps repeating the move that follows.
func newFigure(x, y float64, top game.Pos, setup []game.Move, m game.Move) *figure {
	f := &figure{frame: gfx.Rect{X: x, Y: y, W: figureSide, H: figureSide}}
	const side = figureCell * game.Size / 0.9 // the grid takes up 90% of the board
	rim := side * 0.05
	f.view = boardview.New(gfx.Rect{
		X: x - rim - float64(top.Col)*figureCell, Y: y - rim - float64(top.Row)*figureCell, W: side, H: side,
	})
	state, _, err := game.Replay(game.P1, setup)
	if err != nil {
		panic(err) // the figures are fixed and covered by a test
	}
	f.before = state.Board()
	if f.turn, err = state.Play(m); err != nil {
		panic(err)
	}
	f.rewind()
	return f
}

func (f *figure) rewind() {
	f.view.Show(f.before, nil)
	f.wait, f.finished = 1.2, false
}

func (f *figure) update(dt float64) {
	f.view.Update(dt, boardview.Highlight{})
	if f.view.Busy() {
		return
	}
	if f.wait -= dt; f.wait > 0 {
		return
	}
	if f.finished {
		f.rewind()
		return
	}
	f.view.Animate(f.turn)
	f.wait, f.finished = 2.2, true
}

func (f *figure) draw(c *gfx.Canvas) {
	f.view.Draw(c.Clip(f.frame))
	c.StrokeRect(f.frame, 4, 1.5, theme.Line)
}

type helpScreen struct {
	form    *form
	figures [4]*figure
}

// moves alternates between the players, starting with P1.
func moves(cells ...game.Pos) []game.Move {
	out := make([]game.Move, len(cells))
	for i, at := range cells {
		out[i] = game.Move{Player: game.Player(1 + i%2), Pos: at}
	}
	return out
}

const (
	figureTop = 236.0
	figureGap = 72.0
)

func figureX(i int) float64 { return margin + float64(i)*(figureSide+figureGap) }

func newHelpScreen(a *App) *helpScreen {
	at := func(r, c int) game.Pos { return game.Pos{Row: r, Col: c} }
	last := func(r, c int) game.Move { return game.Move{Player: game.P1, Pos: at(r, c)} }
	far := at(7, 7) // where P2 passes the time, outside every frame
	s := &helpScreen{figures: [4]*figure{
		newFigure(figureX(0), figureTop, at(0, 0), moves(at(0, 0), far), last(0, 0)),
		newFigure(figureX(1), figureTop, at(0, 2), moves(at(0, 3), far, at(0, 3), at(7, 5)), last(0, 3)),
		newFigure(figureX(2), figureTop, at(2, 2), moves(at(3, 3), far, at(3, 3), at(7, 5), at(3, 3), at(7, 3)), last(3, 3)),
		newFigure(figureX(3), figureTop, at(0, 0), moves(at(0, 0), at(0, 1), at(5, 5), at(0, 1), at(5, 5), far), last(0, 0)),
	}}
	s.form = newForm(&button{rect: gfx.Rect{X: margin, Y: 688, W: 120, H: buttonHeight}, label: "Back", kind: primary, action: a.showTitle})
	return s
}

func (s *helpScreen) close() {}

func (s *helpScreen) update(a *App, in *input) {
	if in.hit(ebiten.KeyEscape) {
		a.showTitle()
		return
	}
	for _, f := range s.figures {
		f.update(in.dt)
	}
	s.form.update(a, in)
}

func (s *helpScreen) draw(c *gfx.Canvas) {
	c.Text("How to play", theme.DisplayBold, sizeTitle, margin-2, 88, gfx.Left, theme.Text)
	paragraph(c, "Take turns adding one orb to an empty cell or to one of your own. A cell that is full explodes: it sends an orb to each of its neighbours. Take every orb your opponent has to win the round.", margin, 140, 900, theme.Text)
	captions := [4][2]string{
		{"Corner", "Has two neighbours, so it explodes at two orbs."},
		{"Edge", "Has three neighbours and explodes at three orbs."},
		{"Middle", "Has four neighbours and explodes at four orbs."},
		{"Capture", "Whatever an explosion reaches becomes yours, and may explode in turn."},
	}
	for i, f := range s.figures {
		f.draw(c)
		x := figureX(i)
		c.Text(captions[i][0], theme.Display, 22, x, figureTop+figureSide+36, gfx.Left, theme.Text)
		paragraph(c, captions[i][1], x, figureTop+figureSide+68, figureSide+24, theme.Muted)
	}
	c.Text("The pips in a cell's corner show how many orbs it takes to explode.", theme.Body, sizeBody, margin, 616, gfx.Left, theme.Muted)
	if tablet {
		c.Text("Tap a turn in the list to see the board after it, and tap the board during a chain to skip ahead.", theme.Body, sizeBody, margin, 644, gfx.Left, theme.Muted)
	} else {
		c.Text("Keys: arrows and Enter place an orb, Page Up and Page Down look back through the turns, R restarts, M mutes, F11 fills the screen.", theme.Body, sizeBody, margin, 644, gfx.Left, theme.Muted)
	}
	s.form.draw(c)
}
