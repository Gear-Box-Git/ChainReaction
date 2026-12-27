// Package game implements the Chain Reaction rules.
//
// It is pure and deterministic: no clocks, randomness, goroutines or map
// iteration. The same starting player and the same moves always produce the
// same boards, explosion waves and winner on every machine, which is what lets
// two networked peers stay in step by exchanging moves alone.
package game

import (
	"errors"
	"fmt"
)

// Size is the number of rows and columns on the board.
const Size = 8

// Player identifies a side. The zero value None means "nobody".
type Player uint8

const (
	None Player = iota
	P1
	P2
)

// Other returns the opponent of p, or None for None.
func (p Player) Other() Player {
	switch p {
	case P1:
		return P2
	case P2:
		return P1
	}
	return None
}

// Valid reports whether p is one of the two sides.
func (p Player) Valid() bool { return p == P1 || p == P2 }

// Pos addresses a cell. Row 0 is the top row and column 0 the leftmost column.
type Pos struct {
	Row int `json:"r"`
	Col int `json:"c"`
}

// InBounds reports whether p lies on the board.
func (p Pos) InBounds() bool {
	return p.Row >= 0 && p.Row < Size && p.Col >= 0 && p.Col < Size
}

// String returns the cell's name, column letter first: the top-left is "A1".
func (p Pos) String() string {
	if !p.InBounds() {
		return fmt.Sprintf("(%d,%d)", p.Row, p.Col)
	}
	return fmt.Sprintf("%c%d", 'A'+p.Col, p.Row+1)
}

// Neighbours returns the orthogonal neighbours of p in the fixed order
// up, right, down, left.
func (p Pos) Neighbours() []Pos {
	out := make([]Pos, 0, 4)
	for _, d := range [4]Pos{{-1, 0}, {0, 1}, {1, 0}, {0, -1}} {
		if n := (Pos{p.Row + d.Row, p.Col + d.Col}); n.InBounds() {
			out = append(out, n)
		}
	}
	return out
}

// Capacity is the orb count at which a cell explodes: its number of
// orthogonal neighbours (2 in corners, 3 on edges, 4 elsewhere).
func Capacity(p Pos) int { return len(p.Neighbours()) }

// Cell is one square of the board. Owner is None exactly when Count is 0.
type Cell struct {
	Owner Player
	Count int
}

// Board is the full grid. It is a value type: assignment copies it.
type Board [Size][Size]Cell

// At returns the cell at p, which must be in bounds.
func (b *Board) At(p Pos) Cell { return b[p.Row][p.Col] }

// Orbs returns the total number of orbs p has on the board.
func (b *Board) Orbs(p Player) int {
	n := 0
	for r := range b {
		for _, c := range b[r] {
			if c.Owner == p {
				n += c.Count
			}
		}
	}
	return n
}

// Cells returns the number of cells p controls.
func (b *Board) Cells(p Player) int {
	n := 0
	for r := range b {
		for _, c := range b[r] {
			if c.Owner == p && c.Count > 0 {
				n++
			}
		}
	}
	return n
}

// critical lists every cell at or over capacity in row-major order.
func (b *Board) critical() []Pos {
	var out []Pos
	for r := 0; r < Size; r++ {
		for c := 0; c < Size; c++ {
			if p := (Pos{r, c}); b[r][c].Count >= Capacity(p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// Move is one placement.
type Move struct {
	Player Player `json:"p"`
	Pos    Pos    `json:"at"`
}

// Wave is one simultaneous round of explosions within a chain reaction. Every
// cell in Exploding sends one orb to each of its neighbours.
type Wave struct {
	Exploding []Pos
	After     Board // the board once all of the wave's orbs have landed
}

// Turn describes everything one accepted move did, in enough detail to
// animate it.
type Turn struct {
	Number   int // 1-based
	Move     Move
	Placed   Board  // the board right after the orb was placed, before any explosion
	Waves    []Wave // empty when nothing exploded
	Captured int    // opponent cells that belong to the mover once the turn ends
	Winner   Player // None unless this move won the game
}

// Final returns the board at the end of the turn.
func (t *Turn) Final() Board {
	if len(t.Waves) == 0 {
		return t.Placed
	}
	return t.Waves[len(t.Waves)-1].After
}

// Exploded returns the number of explosions in the turn.
func (t *Turn) Exploded() int {
	n := 0
	for _, w := range t.Waves {
		n += len(w.Exploding)
	}
	return n
}

// Reasons a move can be refused.
var (
	ErrGameOver    = errors.New("the game is over")
	ErrNotYourTurn = errors.New("it is not your turn")
	ErrOutOfBounds = errors.New("that cell is not on the board")
	ErrOccupied    = errors.New("your opponent controls that cell")
)

// State is a game in progress. Create one with New or Replay.
type State struct {
	board   Board
	starter Player
	turn    Player
	winner  Player
	moves   []Move
}

// New returns an empty game in which starter moves first. An invalid starter
// is treated as P1.
func New(starter Player) *State {
	if !starter.Valid() {
		starter = P1
	}
	return &State{starter: starter, turn: starter}
}

// Replay rebuilds a game from its move list, validating every move.
func Replay(starter Player, moves []Move) (*State, []Turn, error) {
	s := New(starter)
	turns := make([]Turn, 0, len(moves))
	for i, m := range moves {
		t, err := s.Play(m)
		if err != nil {
			return nil, nil, fmt.Errorf("move %d (%v): %w", i+1, m.Pos, err)
		}
		turns = append(turns, t)
	}
	return s, turns, nil
}

func (s *State) Board() Board    { return s.board }
func (s *State) Starter() Player { return s.starter }

// Turn returns the player to move, or None once the game is over.
func (s *State) Turn() Player {
	if s.winner != None {
		return None
	}
	return s.turn
}

// Winner returns the winning player, or None while the game is running.
func (s *State) Winner() Player { return s.winner }

// MoveCount returns the number of moves played.
func (s *State) MoveCount() int { return len(s.moves) }

// Moves returns a copy of the moves played so far.
func (s *State) Moves() []Move { return append([]Move(nil), s.moves...) }

// Validate reports why m cannot be played now, or nil if it can.
func (s *State) Validate(m Move) error {
	switch {
	case s.winner != None:
		return ErrGameOver
	case m.Player != s.turn:
		return ErrNotYourTurn
	case !m.Pos.InBounds():
		return ErrOutOfBounds
	case s.board.At(m.Pos).Owner == m.Player.Other():
		return ErrOccupied
	}
	return nil
}

// Legal lists the cells the player to move may place an orb in, in row-major
// order. It is empty once the game is over.
func (s *State) Legal() []Pos {
	var out []Pos
	for r := range Size {
		for c := range Size {
			if p := (Pos{r, c}); s.Validate(Move{Player: s.turn, Pos: p}) == nil {
				out = append(out, p)
			}
		}
	}
	return out
}

// Play validates and applies m. On error the state is unchanged.
//
// Each wave explodes every critical cell at once. Exploding cells lose their
// capacity in orbs, so any surplus stays behind. The winner is checked after
// each wave, not after the chain: once one side owns every orb a crowded board
// can keep exploding for ever, so the chain stops the moment the game is won.
func (s *State) Play(m Move) (Turn, error) {
	if err := s.Validate(m); err != nil {
		return Turn{}, err
	}
	before := s.board
	cell := &s.board[m.Pos.Row][m.Pos.Col]
	cell.Owner = m.Player
	cell.Count++
	s.moves = append(s.moves, m)

	t := Turn{Number: len(s.moves), Move: m, Placed: s.board}
	for s.winner == None {
		boom := s.board.critical()
		if len(boom) == 0 {
			break
		}
		s.explode(boom, m.Player)
		t.Waves = append(t.Waves, Wave{Exploding: boom, After: s.board})
		// An explosion needs at least two orbs in one cell, so by now both
		// players have made their first move.
		if s.board.Orbs(m.Player.Other()) == 0 {
			s.winner = m.Player
		}
	}
	for r := range before {
		for c := range before[r] {
			if before[r][c].Owner == m.Player.Other() && s.board[r][c].Owner == m.Player {
				t.Captured++
			}
		}
	}
	t.Winner = s.winner
	s.turn = m.Player.Other()
	return t, nil
}

func (s *State) explode(cells []Pos, by Player) {
	for _, p := range cells {
		c := &s.board[p.Row][p.Col]
		c.Count -= Capacity(p)
		if c.Count == 0 {
			c.Owner = None
		}
	}
	for _, p := range cells {
		for _, n := range p.Neighbours() {
			c := &s.board[n.Row][n.Col]
			c.Owner = by
			c.Count++
		}
	}
}

// Hash returns a stable 64-bit FNV-1a digest of the position (board, player to
// move, winner and move count). Peers compare it to detect divergence.
func (s *State) Hash() uint64 {
	h := uint64(14695981039346656037)
	mix := func(v uint64) {
		for i := 0; i < 8; i++ {
			h ^= v & 0xff
			h *= 1099511628211
			v >>= 8
		}
	}
	for r := range s.board {
		for _, c := range s.board[r] {
			mix(uint64(c.Owner)<<32 | uint64(uint32(c.Count)))
		}
	}
	mix(uint64(s.starter))
	mix(uint64(s.turn))
	mix(uint64(s.winner))
	mix(uint64(len(s.moves)))
	return h
}
