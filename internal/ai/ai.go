// Package ai chooses moves for the computer opponent.
//
// It looks a few turns ahead with an alpha-beta search. The amount of work is
// limited by counting positions, never by the clock, so the same position,
// level and seed give the same move on every machine.
package ai

import (
	"math/rand/v2"
	"slices"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
)

// Level is how well the computer plays.
type Level int

const (
	Easy Level = iota
	Medium
	Hard
	Levels int = iota // the number of levels
)

const (
	easyBlunder = 0.3     // share of Easy's moves made without thinking
	mediumDepth = 2       // turns Medium looks ahead, its own included
	hardDepth   = 12      // never reached except when the board is nearly full
	hardBudget  = 600_000 // positions Hard looks at, a second or so of work
)

// Choose returns a legal move for me, who must be to move in a game that is
// still running. The seed decides between moves of equal merit.
func Choose(b game.Board, me game.Player, level Level, seed uint64) game.Pos {
	rng := rand.New(rand.NewPCG(seed, 0))
	s := &search{budget: hardBudget}
	root := newBoard(&b, me)
	moves := root.moves(1, nil)
	// Among equals the search keeps the first, so shuffle for variety.
	rng.Shuffle(len(moves), func(i, j int) { moves[i], moves[j] = moves[j], moves[i] })
	switch level {
	case Easy:
		if rng.Float64() < easyBlunder {
			return position(int(moves[0]))
		}
		return position(int(s.best(&root, moves, 1)))
	case Medium:
		return position(int(s.best(&root, moves, mediumDepth)))
	}
	return position(int(s.best(&root, moves, hardDepth)))
}

const (
	winScore = 1_000_000
	infinity = 2 * winScore
)

type search struct {
	budget int // positions left to look at
}

// best searches one turn deeper at a time until depth or the budget is
// reached. Each pass tries the previous favourite first, so that even an
// unfinished pass can only improve on it.
func (s *search) best(b *board, moves []int8, depth int) int8 {
	slices.SortStableFunc(moves, func(x, y int8) int { return b.promise(y, 1) - b.promise(x, 1) })
	favourite := moves[0]
	for d := 1; d <= depth; d++ {
		top := -infinity
		for i, m := range moves {
			next := *b
			var score int
			if next.play(int(m), 1) {
				return m
			}
			score = -s.value(&next, -1, d-1, 1, -infinity, -top)
			if s.budget <= 0 {
				return favourite
			}
			if score > top {
				top, favourite = score, m
				copy(moves[1:i+1], moves[:i])
				moves[0] = m
			}
		}
		if top > winScore/2 || top < -winScore/2 {
			break // decided; looking further changes nothing
		}
	}
	return favourite
}

// value returns how good the position is for side, who is to move, looking
// depth turns ahead. ply is the distance from the root: earlier wins are worth
// more, and later losses are preferred.
func (s *search) value(b *board, side int8, depth, ply, alpha, beta int) int {
	s.budget--
	if s.budget <= 0 {
		return 0 // ignored by best
	}
	if depth == 0 {
		return b.score() * int(side)
	}
	var store [cells]int8
	moves := b.moves(side, store[:0])
	b.sort(moves, side)
	top := -infinity
	for _, m := range moves {
		next := *b
		if next.play(int(m), side) {
			return winScore - ply
		}
		top = max(top, -s.value(&next, -side, depth-1, ply+1, -beta, -max(alpha, top)))
		if top >= beta || s.budget <= 0 {
			break
		}
	}
	return top
}

// moves appends the cells side may play in. There is always one while the game
// runs, since every orb a player has lies in a cell they hold.
func (b *board) moves(side int8, out []int8) []int8 {
	for i := range b.cell {
		if b.cell[i]*side >= 0 {
			out = append(out, int8(i))
		}
	}
	return out
}

// sort puts promising moves first, which lets the search skip most others.
func (b *board) sort(moves []int8, side int8) {
	var key [cells]int
	for _, m := range moves {
		key[m] = b.promise(m, side)
	}
	for i := 1; i < len(moves); i++ {
		for j := i; j > 0 && key[moves[j]] > key[moves[j-1]]; j-- {
			moves[j], moves[j-1] = moves[j-1], moves[j]
		}
	}
}

// promise guesses how good a move is without playing it: explosions first, the
// more they take the better, then corners and edges.
func (b *board) promise(m, side int8) int {
	p := 4 - int(capacity[m])
	if b.cell[m]*side == capacity[m]-1 {
		p += 5
		for _, n := range neighbours[m] {
			c := b.cell[n] * side
			if c < 0 {
				p += 4 * int(-c)
			}
			if c == capacity[n]-1 || -c == capacity[n]-1 {
				p += 6
			}
		}
	}
	return p
}

// score rates a quiet position for the thinking side. Orbs count for
// themselves. A cell is worth more when it is hard to reach or about to
// explode, and less than nothing next to an enemy cell that is about to
// explode, because it would be taken. Full cells side by side go off together.
func (b *board) score() int {
	total := 2 * (b.orbs[0] - b.orbs[1])
	for i, v := range b.cell {
		if v == 0 {
			continue
		}
		side := int8(1)
		if v < 0 {
			side = -1
		}
		full := v*side == capacity[i]-1
		threats, allies := 0, 0
		for _, n := range neighbours[i] {
			switch b.cell[n] * side {
			case capacity[n] - 1:
				allies++
			case 1 - capacity[n]:
				threats++
			}
		}
		worth := 0
		if threats > 0 {
			worth = -2 * (5 - int(capacity[i])) * threats
		} else {
			worth = 2 * (4 - int(capacity[i]))
			if full {
				worth += 4
			}
		}
		if full {
			worth += 2 * allies
		}
		total += worth * int(side)
	}
	return total
}
