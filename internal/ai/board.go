package ai

import "github.com/Gear-Box-Git/ChainReaction/internal/game"

const cells = game.Size * game.Size

// Per-cell facts, indexed by row*Size+col.
var (
	capacity   [cells]int8
	neighbours [cells][]int8
)

func init() {
	for i := range cells {
		p := position(i)
		capacity[i] = int8(game.Capacity(p))
		for _, n := range p.Neighbours() {
			neighbours[i] = append(neighbours[i], int8(n.Row*game.Size+n.Col))
		}
	}
}

func position(i int) game.Pos { return game.Pos{Row: i / game.Size, Col: i % game.Size} }

// board is a compact copy of the position for the search. A cell holds its
// number of orbs, positive for the side that is thinking and negative for its
// opponent. It follows exactly the rules of game.State, which a test checks.
type board struct {
	cell [cells]int8
	orbs [2]int // of the thinking side and of its opponent
}

func newBoard(b *game.Board, me game.Player) board {
	var out board
	for i := range cells {
		switch c := b.At(position(i)); c.Owner {
		case me:
			out.cell[i] = int8(c.Count)
			out.orbs[0] += c.Count
		case me.Other():
			out.cell[i] = -int8(c.Count)
			out.orbs[1] += c.Count
		}
	}
	return out
}

func index(side int8) int {
	if side > 0 {
		return 0
	}
	return 1
}

// play places an orb for side (1 or -1) and runs the chain. It reports whether
// that won the game.
func (b *board) play(at int, side int8) (won bool) {
	b.cell[at] += side
	b.orbs[index(side)]++
	if b.cell[at]*side < capacity[at] {
		return false
	}
	var store [2][cells]int8
	wave, next := append(store[0][:0], int8(at)), store[1][:0]
	foe := index(-side)
	for len(wave) > 0 {
		for _, i := range wave {
			b.cell[i] -= side * capacity[i]
		}
		for _, i := range wave {
			for _, n := range neighbours[i] {
				if c := b.cell[n] * side; c < 0 {
					b.orbs[foe] += int(c)
					b.orbs[1-foe] -= int(c)
					b.cell[n] = -b.cell[n]
				}
				b.cell[n] += side
			}
		}
		if b.orbs[foe] == 0 {
			return true
		}
		// Only cells this wave touched can be full now.
		next = next[:0]
		var seen uint64
		add := func(i int8) {
			if seen&(1<<i) == 0 && b.cell[i]*side >= capacity[i] {
				seen |= 1 << i
				next = append(next, i)
			}
		}
		for _, i := range wave {
			add(i)
			for _, n := range neighbours[i] {
				add(n)
			}
		}
		wave, next = next, wave
	}
	return false
}
