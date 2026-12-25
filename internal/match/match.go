// Package match defines what the interface needs from a match, whoever is on
// the other side, and implements the local (hot-seat) one. Networked matches
// live in package netplay and satisfy the same interface.
package match

import (
	"sync"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
)

// Match is a running session of one or more rounds. The user interface never
// decides anything: it submits intentions and draws the events that come back.
// All methods are safe for concurrent use and none of them block.
type Match interface {
	// Controls reports whether moves for p are made on this machine.
	Controls(p game.Player) bool
	// Submit asks to place an orb for the player to move. The outcome arrives
	// as a MovePlayed or MoveRejected event.
	Submit(at game.Pos)
	// RequestNewRound asks for a new round: a restart while a round is running,
	// a rematch once it is over. A remote opponent has to agree first.
	RequestNewRound()
	// AnswerNewRound replies to a NewRoundRequested event.
	AnswerNewRound(accept bool)
	// Poll returns the events since the last call, oldest first.
	Poll() []Event
	// Close leaves the match and releases its resources. It is idempotent.
	Close()
}

// Event is something that happened in a match.
type Event interface{ isEvent() }

// RoundStarted begins a round, or resynchronises one after a reconnection when
// Moves is not empty. The receiver resets to this position without animating.
type RoundStarted struct {
	Round   int // 1-based
	Starter game.Player
	Moves   []game.Move
	Wins    [2]int    // rounds won so far by P1 and P2
	Names   [2]string // display names of P1 and P2
}

// MovePlayed reports a move the authority has accepted.
type MovePlayed struct {
	Move game.Move
	Wins [2]int // updated when this move ended the round
}

// MoveRejected reports that the local player's submission was refused.
type MoveRejected struct{ Reason string }

// NewRoundRequested means the opponent wants a restart (Rematch false) or a
// rematch (Rematch true) and is waiting for AnswerNewRound.
type NewRoundRequested struct{ Rematch bool }

// NewRoundDeclined means the opponent turned down our request.
type NewRoundDeclined struct{}

// ConnectionLost means the opponent dropped out but may still come back; no
// moves can be made until RoundStarted arrives.
type ConnectionLost struct{ Reason string }

// Ended means the match is over for good, for example because the opponent left.
type Ended struct{ Reason string }

func (RoundStarted) isEvent()      {}
func (MovePlayed) isEvent()        {}
func (MoveRejected) isEvent()      {}
func (NewRoundRequested) isEvent() {}
func (NewRoundDeclined) isEvent()  {}
func (ConnectionLost) isEvent()    {}
func (Ended) isEvent()             {}

// Queue is an unbounded, concurrency-safe event queue whose zero value is ready
// to use.
type Queue struct {
	mu     sync.Mutex
	events []Event
}

// Push appends an event.
func (q *Queue) Push(e Event) {
	q.mu.Lock()
	q.events = append(q.events, e)
	q.mu.Unlock()
}

// Drain removes and returns all queued events.
func (q *Queue) Drain() []Event {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := q.events
	q.events = nil
	return out
}

// Series is the authoritative record of a match: the current round plus the
// running score. Both the local match and the network host are built on it. It
// is not safe for concurrent use; its owner does the locking.
type Series struct {
	State *game.State
	Round int
	Wins  [2]int
	Names [2]string
}

// NewSeries returns a series at the start of its first round, which P1 opens.
func NewSeries(names [2]string) *Series {
	return &Series{State: game.New(game.P1), Round: 1, Names: names}
}

// Play applies a move and scores the round if it ends it.
func (s *Series) Play(m game.Move) (MovePlayed, error) {
	t, err := s.State.Play(m)
	if err != nil {
		return MovePlayed{}, err
	}
	if t.Winner.Valid() {
		s.Wins[t.Winner-1]++
	}
	return MovePlayed{Move: m, Wins: s.Wins}, nil
}

// NextRound starts afresh. A rematch swaps who opens; restarting an unfinished
// round keeps the opener and the round number.
func (s *Series) NextRound() RoundStarted {
	starter := s.State.Starter()
	if s.State.Winner() != game.None {
		starter = starter.Other()
		s.Round++
	}
	s.State = game.New(starter)
	return s.Snapshot()
}

// Snapshot describes the current position.
func (s *Series) Snapshot() RoundStarted {
	return RoundStarted{
		Round: s.Round, Starter: s.State.Starter(), Moves: s.State.Moves(),
		Wins: s.Wins, Names: s.Names,
	}
}

// Local is a match between two people sharing this machine.
type Local struct {
	mu     sync.Mutex
	series *Series
	queue  Queue
}

// NewLocal starts a local match.
func NewLocal(names [2]string) *Local {
	l := &Local{series: NewSeries(names)}
	l.queue.Push(l.series.Snapshot())
	return l
}

func (l *Local) Controls(p game.Player) bool { return p.Valid() }

func (l *Local) Submit(at game.Pos) {
	l.mu.Lock()
	defer l.mu.Unlock()
	played, err := l.series.Play(game.Move{Player: l.series.State.Turn(), Pos: at})
	if err != nil {
		l.queue.Push(MoveRejected{Reason: err.Error()})
		return
	}
	l.queue.Push(played)
}

func (l *Local) RequestNewRound() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queue.Push(l.series.NextRound())
}

func (l *Local) AnswerNewRound(bool) {}
func (l *Local) Poll() []Event       { return l.queue.Drain() }
func (l *Local) Close()              {}

var _ Match = (*Local)(nil)
