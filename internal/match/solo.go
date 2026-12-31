package match

import (
	"sync"
	"time"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
)

// Paced is a match whose opponent waits to be told that the player has seen
// the last move, so that it never plays into a running animation.
type Paced interface {
	Match
	// Proceed lets the opponent move if it is their turn. It may be called at
	// any time and as often as convenient.
	Proceed()
}

// thinkTime is the least time the computer takes over a move. Instant replies
// are hard to follow.
const thinkTime = 600 * time.Millisecond

// Solo is a match between the player on this machine, who is P1, and the
// computer.
type Solo struct {
	think func(b game.Board, me game.Player) game.Pos
	pause time.Duration

	mu       sync.Mutex
	series   *Series
	queue    Queue
	thinking bool
	epoch    int // counts rounds and closing, to recognise an outdated move
	closed   bool
}

// NewSolo starts a match against a computer that chooses its moves with think,
// which is called on a goroutine of its own and may take its time. The player has
// turnTime seconds for each turn, or no limit if it is 0.
func NewSolo(names [2]string, turnTime int, think func(b game.Board, me game.Player) game.Pos) *Solo {
	s := &Solo{think: think, pause: thinkTime, series: NewSeries(names, turnTime)}
	s.queue.Push(s.series.Snapshot())
	return s
}

func (s *Solo) Controls(p game.Player) bool { return p == game.P1 }

func (s *Solo) Submit(at game.Pos) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.play(game.Move{Player: game.P1, Pos: at})
}

func (s *Solo) TimeUp() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.series.State.Turn() != game.P1 {
		return
	}
	if played, err := s.series.PlayRandom(); err == nil {
		s.queue.Push(played)
	}
}

func (s *Solo) play(m game.Move) {
	played, err := s.series.Play(m)
	if err != nil {
		s.queue.Push(MoveRejected{Reason: err.Error()})
		return
	}
	s.queue.Push(played)
}

func (s *Solo) Proceed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.thinking || s.series.State.Turn() != game.P2 {
		return
	}
	s.thinking = true
	go s.reply(s.series.State.Board(), s.epoch)
}

func (s *Solo) reply(b game.Board, epoch int) {
	ready := time.After(s.pause)
	at := s.think(b, game.P2)
	<-ready
	s.mu.Lock()
	defer s.mu.Unlock()
	if epoch != s.epoch {
		return // the round this move was meant for is gone
	}
	s.thinking = false
	s.play(game.Move{Player: game.P2, Pos: at})
}

func (s *Solo) RequestNewRound() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.thinking = false
	s.queue.Push(s.series.NextRound())
}

func (s *Solo) AnswerNewRound(bool) {}
func (s *Solo) Poll() []Event       { return s.queue.Drain() }

func (s *Solo) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.closed = true
}

var _ Paced = (*Solo)(nil)
