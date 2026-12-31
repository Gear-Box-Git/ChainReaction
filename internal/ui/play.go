package ui

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/boardview"
	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// The game screen: the board on the left and one panel column on the right.
var (
	boardRect   = gfx.Rect{X: 32, Y: 32, W: 736, H: 736}
	panel       = gfx.Rect{X: 800, Y: 32, W: 448, H: 736}
	resultRect  = gfx.Rect{X: panel.X, Y: 32, W: panel.W, H: 248}
	historyRect = gfx.Rect{X: panel.X, Y: 296, W: panel.W, H: 408}
)

const toastTime = 2.4

// hurry is how many seconds before the end the countdown turns urgent.
const hurry = 3

// playScreen draws a session and turns input into calls on it.
type playScreen struct {
	s    *session
	view *boardview.View

	form    *form
	grid    *grid
	history *history
	back    *button
	round   *button // Restart or Rematch
	sound   *button

	confirm *dialog // asked for by the player
	prompt  *dialog // asked for by the match
	kind    prompt  // which prompt that is

	toast     string
	toastLeft float64
	toastTurn int        // how many turns had been played when the toast appeared
	active    [2]float64 // how far each player's card is lit
	result    float64    // how far the result has been unrolled
	booms     int        // explosions of the running chain so far
	second    int        // the last one shown by the countdown
}

// grid makes the board a widget, so that it takes part in the Tab order.
type grid struct {
	cell     game.Pos // under the pointer or the keyboard cursor
	pointing bool     // whether there is such a cell
	keys     bool     // it was the keyboard that put it there
	held     bool     // a finger came down on the board and is still there
}

func (g *grid) bounds() gfx.Rect { return boardRect }
func (g *grid) enabled() bool    { return true }

func (g *grid) cursor() ebiten.CursorShapeType { return ebiten.CursorShapeDefault }

// update never reports an activation: placing is up to the screen.
func (g *grid) update(in *input, focused bool) bool {
	if !focused {
		return false
	}
	for _, k := range []struct {
		key ebiten.Key
		by  game.Pos
	}{
		{ebiten.KeyArrowUp, game.Pos{Row: -1}},
		{ebiten.KeyArrowDown, game.Pos{Row: 1}},
		{ebiten.KeyArrowLeft, game.Pos{Col: -1}},
		{ebiten.KeyArrowRight, game.Pos{Col: 1}},
	} {
		if !in.repeat(k.key) {
			continue
		}
		if !g.pointing && !g.keys {
			// The first press only shows where the cursor is.
			g.pointing, g.keys = true, true
			return false
		}
		g.pointing, g.keys = true, true
		if to := (game.Pos{Row: g.cell.Row + k.by.Row, Col: g.cell.Col + k.by.Col}); to.InBounds() {
			g.cell = to
		}
	}
	return false
}

func (g *grid) draw(c *gfx.Canvas, focused bool) {
	// The cell cursor shows the focus, unless it has not been used yet.
	if focused && !g.pointing {
		c.StrokeRect(boardRect.Inset(-4), 16, 2, theme.Text)
	}
}

func newPlayScreen(a *App, m match.Match, events []match.Event) *playScreen {
	view := boardview.New(boardRect)
	s := newSession(m, view, events)
	bottom := func(x, w float64) gfx.Rect {
		return gfx.Rect{X: panel.X + x, Y: panel.Y + panel.H - buttonHeight, W: w, H: buttonHeight}
	}
	p := &playScreen{s: s, view: view, grid: &grid{cell: game.Pos{Row: 3, Col: 3}}, history: newHistory(s, historyRect)}
	p.back = &button{rect: gfx.Rect{X: panel.X + panel.W - 152, Y: 40, W: 152, H: buttonHeight}, kind: primary, action: p.goLive}
	p.round = &button{rect: bottom(0, 152), action: func() { p.askNewRound() }}
	p.sound = a.newSoundButton(bottom(328, 120))
	menu := &button{rect: bottom(164, 152), label: "Menu", action: func() { p.leave(a) }}
	p.form = newForm(p.grid, p.back, p.history, p.round, menu, p.sound)
	p.form.focusOn(p.grid)
	p.sync(a)
	return p
}

func (p *playScreen) close() { p.s.m.Close() }

func (p *playScreen) goLive() {
	p.s.goLive()
	p.form.focusOn(p.grid)
}

// askNewRound restarts or asks for a rematch. Throwing away a round needs a
// second thought; over a network the opponent's consent serves as that.
func (p *playScreen) askNewRound() {
	if !p.s.canAsk() {
		return
	}
	if !p.s.networked() && !p.s.settled() {
		// Finish the running chain first: it may decide the round, and then
		// there is a result to see and nothing left to restart.
		p.s.goLive()
		for !p.s.settled() {
			p.s.update()
			p.view.Skip()
		}
		if p.s.winner().Valid() {
			return
		}
	}
	if p.s.networked() || !p.s.running() {
		p.s.askNewRound()
		return
	}
	dismiss := func() { p.confirm = nil }
	p.confirm = newDialog("Restart this round?", "The board is cleared and "+p.s.name(p.s.state.Starter())+" starts again. The score stays as it is.", dismiss,
		&button{label: "Keep playing", kind: quiet, action: dismiss},
		&button{label: "Restart", kind: primary, action: func() {
			p.confirm = nil
			p.s.askNewRound()
		}})
}

func (p *playScreen) leave(a *App) {
	if !p.s.running() {
		a.showTitle()
		return
	}
	body := "This round and the score will be lost."
	if p.s.networked() {
		body = "This ends the match for " + p.s.opponentName() + " as well."
	}
	dismiss := func() { p.confirm = nil }
	p.confirm = newDialog("Leave the game?", body, dismiss,
		&button{label: "Keep playing", kind: quiet, action: dismiss},
		&button{label: "Leave", kind: primary, action: a.showTitle})
}

// openPrompt shows the dialog the match calls for, if that has changed.
func (p *playScreen) openPrompt(a *App) {
	kind := p.s.pending()
	if kind == p.kind {
		return
	}
	p.kind, p.prompt = kind, nil
	name := p.s.opponentName()
	switch kind {
	case promptNewRound:
		title, body := "Restart this round?", name+" would like to clear the board and start again."
		if p.s.rematch {
			title, body = "Rematch?", name+" would like to play another round."
		}
		p.prompt = newDialog(title, body, nil,
			&button{label: "No thanks", kind: quiet, action: func() { p.s.answer(false) }},
			&button{label: "Agree", kind: primary, action: func() { p.s.answer(true) }})
	case promptLost:
		p.prompt = newDialog("Connection lost", p.s.lost+" Trying to get it back. The game continues where it stopped.", nil,
			&button{label: "Leave", action: a.showTitle})
		p.prompt.wait = &waiting{}
	case promptEnded:
		look := func() { p.s.seenEnd = true }
		p.prompt = newDialog("The match is over", p.s.ended, look,
			&button{label: "Look at the board", kind: quiet, action: look},
			&button{label: "Menu", kind: primary, action: a.showTitle})
	}
	if p.prompt != nil {
		p.confirm = nil
	}
}

func (p *playScreen) update(a *App, in *input) {
	reviewing := p.s.review != live
	p.s.hold = p.confirm != nil
	p.s.update()
	if p.s.countDown(in.dt) {
		p.grid.held = false // or a finger lifted now would play for the opponent
	}
	p.openPrompt(a)

	behind := in
	switch {
	case p.prompt != nil:
		behind = in.silent()
		p.prompt.update(a, in)
	case p.confirm != nil:
		behind = in.silent()
		p.confirm.update(a, in)
	}
	p.keys(a, behind)
	p.form.update(a, behind)
	if reviewing && p.s.review == live {
		p.form.focusOn(p.grid) // the arrow keys belong to the board again
	}
	if behind.click && !p.form.focused(p.history) {
		// Leave the arrow and space keys to the board after using a button.
		p.form.focusOn(p.grid)
	}
	p.point(a, behind)
	p.sync(a)
	p.animate(a, in.dt)
}

func (p *playScreen) keys(a *App, in *input) {
	switch {
	case in.hit(ebiten.KeyEscape):
		if p.s.review != live {
			p.goLive()
		} else {
			p.leave(a)
		}
	case in.letter("r"):
		p.askNewRound()
	case in.letter("m"):
		a.toggleSound()
	case in.repeat(ebiten.KeyPageUp):
		p.s.step(-1)
	case in.repeat(ebiten.KeyPageDown):
		p.s.step(1)
	}
	if p.s.review != live && p.form.focused(p.grid) {
		// The board cannot be played on now, so its arrow keys turn the pages.
		p.form.focusOn(p.history)
	}
}

// point follows the pointer over the board and places orbs.
func (p *playScreen) point(a *App, in *input) {
	at, over := p.view.CellAt(in.x, in.y)
	if in.moved || in.click {
		p.grid.pointing, p.grid.keys = over, false
		if over {
			p.grid.cell = at
		}
	}
	act := in.click && over
	if in.touch {
		// A finger covers what it points at, so it may still slide to another
		// cell, or off the board, before it lifts and that counts.
		act = in.release && p.grid.held && over
		p.grid.held = in.down && (p.grid.held || in.click && over)
	}
	if p.form.focused(p.grid) && p.grid.keys && in.hit(ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeySpace) {
		act = true
	}
	if act && !p.s.place(p.grid.cell) {
		a.sound.Reject()
	}
	if over && p.s.canPlay() && p.s.legal(at) {
		a.cursor = ebiten.CursorShapePointer
	}
}

// sync brings the controls in line with the session.
func (p *playScreen) sync(a *App) {
	s := p.s
	a.syncSoundButton(p.sound)
	p.round.label, p.round.kind = "Restart", secondary
	if s.winner().Valid() {
		p.round.label = "Rematch"
		if s.canAsk() {
			p.round.kind = primary
		}
	}
	p.round.disabled = !s.canAsk()
	p.back.disabled = s.review == live
	p.back.label = "Back to live"
	if s.state.Winner().Valid() && s.settled() {
		p.back.label = "Back to result"
	}
	if s.asking {
		p.round.label = "Asked"
	}
}

func (p *playScreen) animate(a *App, dt float64) {
	s := p.s
	if len(s.turns) != p.toastTurn {
		p.toastLeft = min(p.toastLeft, 0.2) // it was about an earlier position
	}
	if n := s.takeNotice(); n != "" {
		p.toast, p.toastLeft, p.toastTurn = n, toastTime, len(s.turns)
	}
	p.toastLeft = max(0, p.toastLeft-dt)
	if s.takeWin() {
		a.sound.Win()
	}

	if n := p.s.secondsLeft(); n != p.second {
		if n < p.second && n > 0 && n <= hurry && p.s.m.Controls(p.s.state.Turn()) {
			a.sound.Tick()
		}
		p.second = n
	}

	var high boardview.Highlight
	if s.canPlay() && p.grid.pointing && p.prompt == nil && p.confirm == nil {
		high = boardview.Highlight{Player: s.state.Turn(), Hover: &p.grid.cell, Legal: s.legal(p.grid.cell)}
	}
	if s.chain() == nil {
		p.booms = 0
	}
	for _, cue := range p.view.Update(dt, high) {
		switch cue.Sound {
		case boardview.SoundPlace:
			a.sound.Place(int(s.turns[s.revealed].Move.Player))
		case boardview.SoundExplode:
			a.sound.Explode(cue.Wave, cue.Size)
			p.booms += cue.Size
		}
	}

	for i := range p.active {
		ease(&p.active[i], s.toMove() == game.Player(i+1), dt)
	}
	ease(&p.result, p.showsResult(), dt/3)
}

// showsResult reports whether the result takes the place of the players' cards.
func (p *playScreen) showsResult() bool {
	return p.s.review == live && p.s.winner().Valid()
}

func (p *playScreen) draw(c *gfx.Canvas) {
	p.view.Draw(c)
	if p.s.review != live {
		c.StrokeRect(boardRect, 14, 3, theme.Text)
	}
	if p.showsResult() {
		p.drawResult(c)
	} else {
		p.drawStatus(c)
		p.drawCard(c, game.P1, 112)
		p.drawCard(c, game.P2, 200)
	}
	for i, w := range p.form.widgets {
		if w == widget(p.back) && p.back.disabled {
			continue
		}
		w.draw(c, i == p.form.focus && p.form.ring)
	}
	p.drawToast(c)
	switch {
	case p.prompt != nil:
		p.prompt.draw(c)
	case p.confirm != nil:
		p.confirm.draw(c)
	}
}

// status returns the headline of the panel, the player it is about, and the
// line below.
func (p *playScreen) status() (who game.Player, head, sub string) {
	s := p.s
	sub = "Turn " + itoa(s.revealed+1) + ", round " + itoa(s.round)
	switch {
	case !s.started:
		return game.None, "Starting", ""
	case s.review != live:
		t := &s.turns[s.review]
		sub = s.name(t.Move.Player) + " played " + t.Move.Pos.String()
		if n := s.unseen(); n > 0 {
			sub = count(n, "new move") + " waiting"
		}
		return game.None, "Turn " + itoa(t.Number) + " of " + itoa(s.revealed), sub
	case s.chain() != nil:
		m := s.chain().Move
		sub = s.name(m.Player) + " played " + m.Pos.String()
		if p.booms > 0 {
			sub = count(p.booms, "explosion")
		}
		if p.booms > 9 { // long enough for someone to be in a hurry
			if tablet {
				sub += ", tap the board to skip"
			} else {
				sub += ", click the board to skip"
			}
		}
		return s.chain().Move.Player, "Chain reaction", sub
	case s.ended != "":
		return game.None, "Match over", s.ended
	}
	if s.asking {
		sub = "Asked to restart, waiting for " + s.opponentName()
	}
	who = s.toMove()
	switch {
	case !who.Valid():
		return who, "", sub
	case s.shared():
		return who, s.name(who) + " to move", sub
	case s.m.Controls(who):
		return who, "Your turn", sub
	case s.solo():
		return who, s.name(who) + " is thinking", sub
	}
	return who, "Waiting for " + s.name(who), sub
}

func (p *playScreen) drawStatus(c *gfx.Canvas) {
	who, head, sub := p.status()
	x, w := panel.X, panel.W
	if p.s.review != live {
		w -= p.back.rect.W + 16
	}
	if p.s.counting() && p.s.review == live {
		c.Text(itoa(p.s.secondsLeft()), theme.DisplayBold, 64, x+w, 64, gfx.Right, p.clockColor())
		w -= 92
	}
	if who.Valid() {
		orb(c, x+13, 52, 13, who)
		x += 40
		w -= 40
	}
	c.Text(fitStatus(head, w), theme.DisplayBold, sizeHead, x, 52, gfx.Left, theme.Text)
	c.Text(fit(sub, theme.Body, sizeBody, w), theme.Body, sizeBody, x, 85, gfx.Left, theme.Muted)
}

func (p *playScreen) clockColor() color.NRGBA {
	if p.s.secondsLeft() <= hurry {
		return theme.Danger
	}
	return theme.Text
}

// fitStatus shortens a long name rather than the words that follow it.
func fitStatus(head string, w float64) string {
	const suffix = " to move"
	if n := len(head) - len(suffix); n > 0 && head[n:] == suffix {
		tail := gfx.TextWidth(suffix, theme.DisplayBold, sizeHead)
		return fit(head[:n], theme.DisplayBold, sizeHead, w-tail) + suffix
	}
	return fit(head, theme.DisplayBold, sizeHead, w)
}

func (p *playScreen) drawCard(c *gfx.Canvas, who game.Player, y float64) {
	s := p.s
	lit := p.active[who-1]
	col := theme.PlayerColor(who)
	r := gfx.Rect{X: panel.X, Y: y, W: panel.W, H: 80}
	c.FillRect(r, 8, theme.Mix(theme.Panel, theme.Mix(theme.Panel, col, 0.2), lit))
	if lit > 0 {
		c.StrokeRect(r.Inset(1), 7, 2, theme.Alpha(col, lit))
	}
	orb(c, r.X+32, y+40, 12, who)

	x := r.X + 60
	room := r.W - 60 - 116
	you := s.me() == who
	if you {
		room -= 48
	}
	name := fit(s.name(who), theme.Display, 22, room)
	c.Text(name, theme.Display, 22, x, y+27, gfx.Left, theme.Mix(theme.Mix(theme.Muted, theme.Text, 0.6), theme.Text, lit))
	if you {
		tag := gfx.Rect{X: x + gfx.TextWidth(name, theme.Display, 22) + 10, Y: y + 16, W: 38, H: 23}
		c.FillRect(tag, 5, theme.Alpha(theme.Text, 0.16))
		c.Text("You", theme.BodyBold, sizeSmall, tag.X+tag.W/2, tag.Y+tag.H/2, gfx.Center, theme.Text)
	}
	b := s.position()
	c.Text(count(b.Orbs(who), "orb")+" in "+count(b.Cells(who), "cell"), theme.Body, sizeBody, x, y+54, gfx.Left, theme.Muted)

	c.Text(itoa(s.wins()[who-1]), theme.DisplayBold, 28, r.X+r.W-20, y+28, gfx.Right, theme.Text)
	c.Text("rounds won", theme.Body, sizeSmall, r.X+r.W-20, y+54, gfx.Right, theme.Muted)

	if s.counting() && s.state.Turn() == who {
		bar := gfx.Rect{X: r.X + 14, Y: r.Y + r.H - 11, W: r.W - 28, H: 4}
		c.FillRect(bar, 2, theme.Alpha(theme.Text, 0.16))
		bar.W *= s.left / s.limit
		c.FillRect(bar, min(2, bar.W/2), p.clockColor())
	}
}

// drawResult covers the players' cards in the winner's colour, leaving the
// final board in full view.
func (p *playScreen) drawResult(c *gfx.Canvas) {
	s := p.s
	who := s.winner()
	k := 1 - p.result
	r := resultRect
	r.W *= 1 - k*k*k
	c.FillRect(r, 10, theme.PlayerColor(who))
	clip := c.Clip(r)
	ink := theme.Background
	x := resultRect.X + 28
	w := resultRect.W - 56

	verb := " wins"
	name := s.name(who)
	if s.me() == who {
		name, verb = "You", " win"
	}
	name = fit(name, theme.DisplayBold, sizeTitle, w-gfx.TextWidth(verb, theme.DisplayBold, sizeTitle))
	clip.Text(name+verb, theme.DisplayBold, sizeTitle, x-1, r.Y+48, gfx.Left, ink)
	sub := "Round " + itoa(s.round) + ", decided on turn " + itoa(len(s.turns))
	if s.asking {
		sub = "Asked for a rematch, waiting for " + s.opponentName()
	}
	clip.Text(fit(sub, theme.Body, sizeBody, w), theme.Body, sizeBody, x, r.Y+88, gfx.Left, ink)

	clip.Line(x, r.Y+122, x+w, r.Y+122, 1.5, theme.Alpha(ink, 0.35))
	for i, wins := range s.wins() {
		cx := x + float64(i)*(w/2+8)
		clip.Text(itoa(wins), theme.DisplayBold, 60, cx, r.Y+168, gfx.Left, ink)
		clip.Text(fit(s.name(game.Player(i+1)), theme.BodyBold, sizeBody, w/2-12), theme.BodyBold, sizeBody, cx, r.Y+216, gfx.Left, ink)
	}
}

// drawToast shows a passing message on the lower edge of the board.
func (p *playScreen) drawToast(c *gfx.Canvas) {
	if p.toastLeft == 0 {
		return
	}
	a := min(1, p.toastLeft/0.2, (toastTime-p.toastLeft)/0.1)
	tint := func(col color.NRGBA) color.NRGBA { return theme.Alpha(col, a) }
	msg := fit(p.toast, theme.BodyBold, sizeBody, boardRect.W-120)
	w := gfx.TextWidth(msg, theme.BodyBold, sizeBody) + 40
	cx, _ := boardRect.Center()
	r := gfx.Rect{X: cx - w/2, Y: boardRect.Y + boardRect.H - 68, W: w, H: 44}
	c.FillRect(r, 8, tint(theme.Text))
	c.Text(msg, theme.BodyBold, sizeBody, cx, r.Y+r.H/2, gfx.Center, tint(theme.Background))
}
