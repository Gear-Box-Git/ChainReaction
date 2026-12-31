package ui

import (
	"strings"
	"testing"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

// fakeMatch plays the authority: tests push events and look at what was asked.
type fakeMatch struct {
	match.Queue
	controls  []game.Player
	submitted []game.Pos
	timeUps   int
	requests  int
	answers   []bool
}

func (m *fakeMatch) Controls(p game.Player) bool {
	for _, c := range m.controls {
		if c == p {
			return true
		}
	}
	return false
}
func (m *fakeMatch) Submit(at game.Pos)         { m.submitted = append(m.submitted, at) }
func (m *fakeMatch) TimeUp()                    { m.timeUps++ }
func (m *fakeMatch) RequestNewRound()           { m.requests++ }
func (m *fakeMatch) AnswerNewRound(accept bool) { m.answers = append(m.answers, accept) }
func (m *fakeMatch) Poll() []match.Event        { return m.Drain() }
func (m *fakeMatch) Close()                     {}

// fakeBoard is busy from Animate until the test calls finish.
type fakeBoard struct {
	board    game.Board
	animated []int
	busy     bool
	next     game.Board
}

func (b *fakeBoard) Show(p game.Board, _ *game.Move) { b.board, b.busy = p, false }
func (b *fakeBoard) Animate(t game.Turn) {
	b.animated = append(b.animated, t.Number)
	b.busy, b.next = true, t.Final()
}
func (b *fakeBoard) Busy() bool { return b.busy }
func (b *fakeBoard) Skip()      { b.finish() }
func (b *fakeBoard) finish()    { b.board, b.busy = b.next, false }

type rig struct {
	t *testing.T
	m *fakeMatch
	b *fakeBoard
	s *session
}

// newRig starts a session as the given players with the moves already played.
func newRig(t *testing.T, controls []game.Player, played []game.Move) *rig {
	r := &rig{t: t, m: &fakeMatch{controls: controls}, b: &fakeBoard{}}
	r.s = newSession(r.m, r.b, []match.Event{match.RoundStarted{Round: 1, Starter: game.P1, Moves: played, Names: [2]string{"Ada", "Ben"}}})
	return r
}

// newTimedRig is newRig with ten seconds for each turn.
func newTimedRig(t *testing.T, controls []game.Player, played []game.Move) *rig {
	r := newRig(t, controls, nil)
	r.push(match.RoundStarted{Round: 1, Starter: game.P1, Moves: played, Names: [2]string{"Ada", "Ben"}, TurnTime: 10})
	return r
}

func (r *rig) push(e ...match.Event) {
	for _, e := range e {
		r.m.Push(e)
	}
	r.s.update()
}

// finish lets the running animation end and the session notice.
func (r *rig) finish() {
	r.b.finish()
	r.s.update()
}

func shownOrbs(s *session, p game.Player) int {
	b := s.position()
	return b.Orbs(p)
}

func at(row, col int) game.Pos { return game.Pos{Row: row, Col: col} }

func played(p game.Player, at game.Pos) match.MovePlayed {
	return match.MovePlayed{Move: game.Move{Player: p, Pos: at}}
}

var (
	both   = []game.Player{game.P1, game.P2}
	onlyP1 = []game.Player{game.P1}
	// almostWon is a position in which A1 wins for P1.
	almostWon = moves(at(0, 0), at(0, 1))
	winning   = match.MovePlayed{Move: game.Move{Player: game.P1, Pos: at(0, 0)}, Wins: [2]int{1, 0}}
)

func TestSubmittedMoveWaitsForTheAuthority(t *testing.T) {
	r := newRig(t, onlyP1, nil)
	if !r.s.place(at(2, 2)) || len(r.m.submitted) != 1 {
		t.Fatal("move was not submitted")
	}
	if len(r.s.turns) != 0 || r.s.canPlay() {
		t.Fatal("the mirror ran ahead of the match")
	}
	r.push(match.MoveRejected{Reason: "not now"})
	if !r.s.canPlay() || r.s.takeNotice() != "Not now" {
		t.Fatal("a rejection must be reported and allow another try")
	}
	r.s.place(at(2, 2))
	r.push(played(game.P1, at(2, 2)))
	if r.s.toMove() != game.P2 || r.s.canPlay() {
		t.Fatal("the turn should have passed to the opponent")
	}
}

func TestIllegalCellsAreNotSubmitted(t *testing.T) {
	r := newRig(t, both, moves(at(0, 0)))
	if r.s.place(at(0, 0)) || len(r.m.submitted) != 0 {
		t.Fatal("an opponent's cell was submitted")
	}
	if n := r.s.takeNotice(); n != "Ada holds A1" {
		t.Fatalf("notice = %q", n)
	}
}

func TestOpponentsTurnIsNotPlayable(t *testing.T) {
	r := newRig(t, onlyP1, moves(at(0, 0)))
	if r.s.place(at(3, 3)) || r.s.takeNotice() != "Waiting for Ben" {
		t.Fatal("expected to be told who is being waited for")
	}
}

func TestClickDuringAnimationSkipsIt(t *testing.T) {
	r := newRig(t, both, nil)
	r.push(played(game.P1, at(2, 2)))
	if !r.s.place(at(4, 4)) || len(r.m.submitted) != 0 || r.b.busy {
		t.Fatal("the click should have skipped the animation and nothing else")
	}
}

func TestWinIsHiddenUntilTheChainHasPlayed(t *testing.T) {
	r := newRig(t, onlyP1, almostWon)
	r.push(winning, match.NewRoundRequested{Rematch: true}, match.Ended{Reason: "Ben left the match"})
	if r.s.winner() != game.None || r.s.wins() != [2]int{} || r.s.toMove() != game.None || r.s.pending() != promptNone {
		t.Fatal("the outcome leaked while the chain was playing")
	}
	if got := shownOrbs(r.s, game.P2); got != 1 {
		t.Fatalf("P2 is shown with %d orbs", got)
	}
	r.finish()
	if r.s.winner() != game.P1 || r.s.wins() != [2]int{1, 0} || !r.s.takeWin() || r.s.takeWin() {
		t.Fatal("the win was not announced exactly once")
	}
	if r.s.pending() != promptEnded || r.s.ended != "Ben left the match." {
		t.Fatalf("pending = %v, ended = %q", r.s.pending(), r.s.ended)
	}
}

func TestMovesDuringReviewArePlayedAfterwards(t *testing.T) {
	r := newRig(t, onlyP1, moves(at(0, 0), at(5, 5), at(2, 2)))
	r.s.lookBack(0)
	if r.b.board.Orbs(game.P2) != 0 || shownOrbs(r.s, game.P1) != 1 {
		t.Fatal("the board after turn 1 should be on show")
	}
	r.push(played(game.P2, at(6, 6)))
	if r.s.unseen() != 1 || len(r.b.animated) != 0 || r.s.review != 0 {
		t.Fatal("a live move disturbed the review")
	}
	if r.s.place(at(7, 7)) {
		t.Fatal("placed an orb while looking back")
	}
	r.s.goLive()
	r.s.update()
	if len(r.b.animated) != 1 || r.b.animated[0] != 4 {
		t.Fatalf("animated turns %v", r.b.animated)
	}
	r.finish()
	if !r.s.canPlay() || r.b.board != r.s.state.Board() {
		t.Fatal("the screen did not catch up")
	}
}

func TestReviewInterruptingAnAnimationReplaysIt(t *testing.T) {
	r := newRig(t, both, almostWon)
	r.push(winning)
	r.s.lookBack(1)
	r.s.update()
	if r.s.winner() != game.None || r.s.unseen() != 1 {
		t.Fatal("the interrupted turn counts as seen")
	}
	r.s.step(1)
	r.s.update()
	if r.s.review != live || len(r.b.animated) != 2 {
		t.Fatalf("review %d, animated %v", r.s.review, r.b.animated)
	}
}

func TestSteppingThroughTurns(t *testing.T) {
	r := newRig(t, both, moves(at(0, 0), at(5, 5), at(2, 2)))
	for _, step := range []struct{ d, want int }{{1, live}, {-1, 1}, {-1, 0}, {-1, 0}, {1, 1}, {1, live}} {
		r.s.step(step.d)
		if r.s.review != step.want {
			t.Fatalf("step %+d led to %d, want %d", step.d, r.s.review, step.want)
		}
	}
}

func TestNewRoundResetsEverything(t *testing.T) {
	r := newRig(t, onlyP1, almostWon)
	r.push(winning)
	r.s.lookBack(0)
	r.push(match.ConnectionLost{}, match.RoundStarted{Round: 2, Starter: game.P2, Wins: [2]int{1, 0}, Names: [2]string{"Ada", "Ben"}})
	s := r.s
	if s.review != live || s.lost != "" || len(s.turns) != 0 || s.round != 2 || s.wins() != [2]int{1, 0} || s.toMove() != game.P2 {
		t.Fatalf("session = %+v", s)
	}
	if r.b.board != (game.Board{}) || r.b.busy {
		t.Fatal("the old board is still on show")
	}
}

func TestAskingForANewRound(t *testing.T) {
	r := newRig(t, onlyP1, moves(at(0, 0), at(5, 5)))
	r.s.askNewRound()
	r.s.askNewRound()
	if r.m.requests != 1 || !r.s.asking {
		t.Fatalf("%d requests", r.m.requests)
	}
	r.push(match.NewRoundDeclined{})
	if r.s.asking || !strings.HasPrefix(r.s.takeNotice(), "Ben") {
		t.Fatal("the refusal was not reported")
	}
	r.s.askNewRound()
	r.push(match.NewRoundRequested{})
	if len(r.m.answers) != 1 || !r.m.answers[0] || r.s.pending() != promptNone {
		t.Fatal("two players asking at once agree with each other")
	}
	// The opponent playing on lets the request lapse.
	r.push(played(game.P1, at(1, 1)))
	r.finish()
	r.s.askNewRound()
	r.push(played(game.P2, at(6, 6)))
	if r.s.asking || r.s.takeNotice() != "Ben played on instead" {
		t.Fatal("the request should have lapsed")
	}
}

func TestAnsweringARequest(t *testing.T) {
	r := newRig(t, onlyP1, moves(at(0, 0), at(5, 5)))
	r.push(match.NewRoundRequested{})
	if r.s.pending() != promptNewRound {
		t.Fatal("no prompt")
	}
	r.s.answer(false)
	if r.s.pending() != promptNone || len(r.m.answers) != 1 || r.m.answers[0] {
		t.Fatalf("answers = %v", r.m.answers)
	}
}

func TestLostConnectionBlocksPlay(t *testing.T) {
	r := newRig(t, onlyP1, nil)
	r.push(match.ConnectionLost{Reason: "lost the connection to Ben"})
	if r.s.canPlay() || r.s.pending() != promptLost || r.s.lost != "Lost the connection to Ben." {
		t.Fatalf("lost = %q", r.s.lost)
	}
}

func TestContradictoryEventsEndTheMatch(t *testing.T) {
	r := newRig(t, onlyP1, nil)
	r.push(played(game.P2, at(0, 0)))
	if r.s.ended == "" || r.s.canPlay() {
		t.Fatal("play went on although the games disagree")
	}
}

func TestLeavingARunningRound(t *testing.T) {
	r := newRig(t, both, nil)
	if r.s.running() {
		t.Fatal("an empty local board is nothing to lose")
	}
	r = newRig(t, both, almostWon)
	if !r.s.running() {
		t.Fatal("a round is under way")
	}
	r.push(winning)
	r.finish()
	if r.s.running() {
		t.Fatal("the round is over")
	}
}
