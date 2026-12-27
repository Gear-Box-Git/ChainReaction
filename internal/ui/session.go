package ui

import (
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

// board is what a session needs from the animated board. *boardview.View
// implements it.
type board interface {
	Show(b game.Board, last *game.Move)
	Animate(t game.Turn)
	Busy() bool
	Skip()
}

// live is the value of session.review while the current position is on show.
const live = -1

// session is the game screen without its pixels. It mirrors the match by
// applying the events it emits, and separates what has happened from what the
// players have been shown: turns[:revealed] have finished animating and
// everything the screen says is derived from those alone.
type session struct {
	m     match.Match
	board board
	hold  bool // a question is open, so the computer should wait

	limit    float64 // seconds the players here have for a turn, or 0 for as long as they like
	left     float64 // seconds left of the current turn, if there is a limit
	timedOut bool    // the move on its way was made for a player who ran out of time

	started  bool
	state    *game.State
	turns    []game.Turn
	winsAt   [][2]int // the score after each turn
	baseWins [2]int   // the score when the round was started or resynchronised
	names    [2]string
	round    int

	revealed  int
	animating bool // turns[revealed] is on its way to being revealed
	review    int  // index of the turn being looked back at, or live

	submitted bool   // a move of ours is on its way to the authority
	asking    bool   // we asked for a new round and wait for the opponent
	asked     bool   // the opponent asked for a new round and waits for us
	rematch   bool   // what asked refers to
	lost      string // why the connection dropped, while it may still return
	ended     string // why the match is over for good
	seenEnd   bool   // the ended notice has been dismissed

	notice string // one-off message for the screen to pick up
	won    bool   // set when a winning turn is revealed, for the screen to pick up
}

func newSession(m match.Match, b board, events []match.Event) *session {
	s := &session{m: m, board: b, state: game.New(game.P1), round: 1, review: live}
	for _, e := range events {
		s.handle(e)
	}
	return s
}

// update applies what the match reports and moves the animation queue on.
func (s *session) update() {
	for _, e := range s.m.Poll() {
		s.handle(e)
	}
	if s.review != live {
		return
	}
	if s.animating && !s.board.Busy() {
		s.animating = false
		s.revealed++
		s.won = s.turns[s.revealed-1].Winner.Valid()
	}
	if !s.animating && s.revealed < len(s.turns) {
		s.board.Animate(s.turns[s.revealed])
		s.animating = true
	}
	if m, ok := s.m.(match.Paced); ok && !s.hold && s.settled() {
		m.Proceed()
	}
}

func (s *session) handle(e match.Event) {
	switch e := e.(type) {
	case match.RoundStarted:
		s.start(e)
	case match.MovePlayed:
		if s.asking && e.Move.Player != s.me() {
			s.notice = s.opponentName() + " played on instead"
		}
		// A move makes any request for a new round lapse, on both sides.
		s.submitted, s.asking, s.asked = false, false, false
		t, err := s.state.Play(e.Move)
		if err != nil {
			s.outOfStep(err)
			return
		}
		s.left = s.limit
		if s.timedOut {
			s.timedOut = false
			s.notice = "Time's up! " + s.name(e.Move.Player) + "'s orb went to " + e.Move.Pos.String()
		}
		s.turns = append(s.turns, t)
		s.winsAt = append(s.winsAt, e.Wins)
	case match.MoveRejected:
		s.submitted, s.timedOut = false, false
		s.notice = capitalise(e.Reason)
	case match.NewRoundRequested:
		if s.asking {
			// Both players asked at the same time, so both already agree.
			s.m.AnswerNewRound(true)
			return
		}
		s.asked, s.rematch = true, e.Rematch
	case match.NewRoundDeclined:
		s.asking = false
		s.notice = s.opponentName() + " declined"
	case match.ConnectionLost:
		s.submitted, s.asking, s.asked = false, false, false
		s.lost = sentence(orDefault(e.Reason, "The connection dropped"))
	case match.Ended:
		s.submitted, s.asking, s.asked, s.lost = false, false, false, ""
		s.ended = sentence(orDefault(e.Reason, "The match is over"))
	}
}

func (s *session) start(e match.RoundStarted) {
	state, turns, err := game.Replay(e.Starter, e.Moves)
	if err != nil {
		s.outOfStep(err)
		return
	}
	*s = session{
		m: s.m, board: s.board, hold: s.hold, limit: s.limit, left: s.limit, started: true, state: state, turns: turns,
		baseWins: e.Wins, names: e.Names, round: e.Round,
		winsAt: make([][2]int, len(turns)), revealed: len(turns), review: live,
	}
	for i := range s.winsAt {
		s.winsAt[i] = e.Wins
	}
	s.showLive()
}

// outOfStep ends a match whose events contradict the rules. It cannot happen
// between two intact copies of the game.
func (s *session) outOfStep(err error) {
	s.m.Close()
	s.lost = ""
	s.ended = fmt.Sprintf("The two games no longer agree (%v).", err)
}

// showLive puts the last revealed position on the board.
func (s *session) showLive() {
	if s.revealed == 0 {
		s.board.Show(game.Board{}, nil)
		return
	}
	t := &s.turns[s.revealed-1]
	s.board.Show(t.Final(), &t.Move)
}

// lookBack shows the position after turn i, or returns to live play when i is
// the newest turn and there is nothing else to come.
func (s *session) lookBack(i int) {
	if s.revealed == 0 {
		return
	}
	i = min(max(i, 0), s.revealed-1)
	if i == len(s.turns)-1 {
		s.goLive()
		return
	}
	s.review = i
	// A turn interrupted half-way stays unrevealed and plays again later.
	s.animating = false
	t := &s.turns[i]
	s.board.Show(t.Final(), &t.Move)
}

// step moves the review position by d turns, starting from the newest one.
func (s *session) step(d int) {
	from := s.review
	if from == live {
		if d > 0 {
			return
		}
		from = s.revealed - 1
		if s.animating {
			// The position before the turn that is playing.
			from = s.revealed
		}
	}
	if from+d >= s.revealed {
		s.goLive()
		return
	}
	s.lookBack(from + d)
}

// goLive leaves the review. Turns that arrived meanwhile are then animated in
// order, from the position they started in.
func (s *session) goLive() {
	if s.review == live {
		return
	}
	s.review = live
	s.showLive()
}

// unseen counts the turns that arrived but have not been shown yet.
func (s *session) unseen() int { return len(s.turns) - s.revealed }

// settled reports whether the screen has caught up with the match.
func (s *session) settled() bool { return s.unseen() == 0 }

// chain is the turn whose explosions are playing right now, or nil.
func (s *session) chain() *game.Turn {
	if s.animating && len(s.turns[s.revealed].Waves) > 0 {
		return &s.turns[s.revealed]
	}
	return nil
}

// toMove is the player whose turn the screen should announce, or None while
// nobody may move or saying so would give a result away.
func (s *session) toMove() game.Player {
	if !s.started || s.ended != "" || s.review != live {
		return game.None
	}
	// A turn without explosions has no outcome to hide.
	if s.settled() || (s.unseen() == 1 && s.animating && s.chain() == nil) {
		return s.state.Turn()
	}
	return game.None
}

// winner is the winner once the winning chain has been shown.
func (s *session) winner() game.Player {
	if s.settled() {
		return s.state.Winner()
	}
	return game.None
}

// wins is the score as far as it has been shown.
func (s *session) wins() [2]int {
	if s.revealed > 0 {
		return s.winsAt[s.revealed-1]
	}
	return s.baseWins
}

// position is the board behind the numbers on the screen.
func (s *session) position() game.Board {
	n := s.revealed
	switch {
	case s.review != live:
		n = s.review + 1
	case s.animating && s.chain() == nil:
		n++
	}
	if n == 0 {
		return game.Board{}
	}
	return s.turns[n-1].Final()
}

// shared reports whether both players are people at this machine.
func (s *session) shared() bool {
	return s.m.Controls(game.P1) && s.m.Controls(game.P2)
}

// solo reports whether the opponent is the computer.
func (s *session) solo() bool {
	_, ok := s.m.(match.Paced)
	return ok
}

// networked reports whether the opponent is on another machine.
func (s *session) networked() bool { return !s.shared() && !s.solo() }

// me is the player on this machine, or None when both are.
func (s *session) me() game.Player {
	switch {
	case s.shared():
		return game.None
	case s.m.Controls(game.P1):
		return game.P1
	}
	return game.P2
}

func (s *session) name(p game.Player) string {
	if p.Valid() && s.names[p-1] != "" {
		return s.names[p-1]
	}
	return fmt.Sprintf("Player %d", p)
}

func (s *session) opponentName() string { return s.name(s.me().Other()) }

// canPlay reports whether a click on the board may place an orb.
func (s *session) canPlay() bool {
	return s.started && s.ended == "" && s.lost == "" && !s.submitted &&
		s.review == live && s.settled() && !s.board.Busy() &&
		s.state.Turn().Valid() && s.m.Controls(s.state.Turn())
}

// legal reports whether the player to move may place an orb at p.
func (s *session) legal(p game.Pos) bool {
	return s.state.Validate(game.Move{Player: s.state.Turn(), Pos: p}) == nil
}

// place reacts to a click or key press on a cell. It returns false, usually
// with a notice, if nothing could be placed there.
func (s *session) place(p game.Pos) bool {
	switch {
	case s.review != live:
		s.notice = "Go back to the live board to play"
		return false
	case s.board.Busy():
		s.board.Skip()
		return true
	case !s.canPlay():
		if t := s.toMove(); t.Valid() && !s.m.Controls(t) {
			s.notice = "Waiting for " + s.name(t)
		}
		return false
	case !s.legal(p):
		s.notice = s.name(s.state.Turn().Other()) + " holds " + p.String()
		return false
	}
	s.submitted = true
	s.m.Submit(p)
	return true
}

// setLimit gives the players at this machine a number of seconds for each turn.
func (s *session) setLimit(seconds int) {
	s.limit = float64(seconds)
	s.left = s.limit
}

// counting reports whether a turn is running against the clock. Looking back
// does not stop it, or that would buy time, but an animation does: the turn has
// yet to begin then.
func (s *session) counting() bool {
	return s.limit > 0 && s.started && s.ended == "" && s.lost == "" && !s.submitted &&
		(s.settled() || s.review != live) && s.m.Controls(s.state.Turn())
}

// secondsLeft is what a clock shows: whole seconds, rounded up.
func (s *session) secondsLeft() int { return int(math.Ceil(s.left)) }

// countDown takes dt seconds off the current turn, unless a question is open.
// It reports whether time ran out, in which case a random cell is played.
func (s *session) countDown(dt float64) bool {
	if s.hold || !s.counting() {
		return false
	}
	if s.left = max(0, s.left-dt); s.left > 0 {
		return false
	}
	s.goLive()
	cells := s.state.Legal()
	s.submitted, s.timedOut = true, true
	s.m.Submit(cells[rand.IntN(len(cells))])
	return true
}

// running reports whether leaving now would abandon a round.
func (s *session) running() bool {
	return s.ended == "" && s.winner() == game.None && (s.networked() || len(s.turns) > 0)
}

// canAsk reports whether a restart or rematch can be requested.
func (s *session) canAsk() bool {
	return s.started && s.ended == "" && s.lost == "" && !s.asking && !s.asked && len(s.turns) > 0
}

func (s *session) askNewRound() {
	if !s.canAsk() {
		return
	}
	s.asking = s.networked()
	s.m.RequestNewRound()
}

func (s *session) answer(accept bool) {
	s.asked = false
	s.m.AnswerNewRound(accept)
}

// prompt is the dialog the match itself calls for.
type prompt int

const (
	promptNone prompt = iota
	promptNewRound
	promptLost
	promptEnded
)

// pending returns the dialog to show. Prompts wait for a running chain, since
// "rematch?" or "opponent left" would reveal how it ends.
func (s *session) pending() prompt {
	switch {
	case s.review == live && !s.settled():
		return promptNone
	case s.ended != "" && !s.seenEnd:
		return promptEnded
	case s.lost != "":
		return promptLost
	case s.asked:
		return promptNewRound
	}
	return promptNone
}

func (s *session) takeNotice() string {
	n := s.notice
	s.notice = ""
	return n
}

func (s *session) takeWin() bool {
	w := s.won
	s.won = false
	return w
}
