package game

import (
	"errors"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func at(r, c int) Pos { return Pos{r, c} }

func play(t *testing.T, s *State, p Player, pos Pos) Turn {
	t.Helper()
	turn, err := s.Play(Move{p, pos})
	if err != nil {
		t.Fatalf("player %d at %v: %v", p, pos, err)
	}
	return turn
}

func TestCapacity(t *testing.T) {
	got := map[int]int{}
	for r := 0; r < Size; r++ {
		for c := 0; c < Size; c++ {
			got[Capacity(at(r, c))]++
		}
	}
	if want := map[int]int{2: 4, 3: 24, 4: 36}; !reflect.DeepEqual(got, want) {
		t.Fatalf("capacities = %v, want %v", got, want)
	}
}

func TestPosString(t *testing.T) {
	if a, b := at(0, 0).String(), at(7, 2).String(); a != "A1" || b != "C8" {
		t.Fatalf("got %s and %s", a, b)
	}
}

func TestRefusedMovesLeaveStateUnchanged(t *testing.T) {
	s := New(P1)
	play(t, s, P1, at(0, 0))
	h := s.Hash()
	for _, tc := range []struct {
		m    Move
		want error
	}{
		{Move{P1, at(3, 3)}, ErrNotYourTurn},
		{Move{None, at(3, 3)}, ErrNotYourTurn},
		{Move{P2, at(0, 0)}, ErrOccupied},
		{Move{P2, at(-1, 0)}, ErrOutOfBounds},
		{Move{P2, at(0, 8)}, ErrOutOfBounds},
	} {
		if _, err := s.Play(tc.m); !errors.Is(err, tc.want) {
			t.Errorf("%v: got %v, want %v", tc.m, err, tc.want)
		}
		if s.Hash() != h || s.MoveCount() != 1 {
			t.Fatalf("%v changed the state", tc.m)
		}
	}
}

func TestCornerExplosionCaptures(t *testing.T) {
	s := New(P1)
	play(t, s, P1, at(0, 0))
	play(t, s, P2, at(0, 1))
	play(t, s, P1, at(5, 5))
	play(t, s, P2, at(7, 7))
	turn := play(t, s, P1, at(0, 0))
	if len(turn.Waves) != 1 || turn.Captured != 1 || turn.Winner != None {
		t.Fatalf("turn = %+v", turn)
	}
	b := s.Board()
	if b.At(at(0, 0)) != (Cell{}) || b.At(at(0, 1)) != (Cell{P1, 2}) || b.At(at(1, 0)) != (Cell{P1, 1}) {
		t.Fatalf("board = %v", b)
	}
	if s.Turn() != P2 {
		t.Fatalf("turn = %d", s.Turn())
	}
}

func TestChainRunsInWaves(t *testing.T) {
	s := New(P1)
	s.board[0][0] = Cell{P1, 1}
	s.board[0][1] = Cell{P2, 2}
	s.board[0][2] = Cell{P2, 2}
	s.board[7][7] = Cell{P2, 1}
	turn := play(t, s, P1, at(0, 0))
	want := [][]Pos{{at(0, 0)}, {at(0, 1)}, {at(0, 2)}}
	var got [][]Pos
	for _, w := range turn.Waves {
		got = append(got, w.Exploding)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("waves = %v, want %v", got, want)
	}
	if turn.Exploded() != 3 || turn.Final() != s.Board() {
		t.Fatalf("turn summary does not match the board")
	}
}

func TestNoWinnerBeforeBothHaveMoved(t *testing.T) {
	s := New(P2)
	play(t, s, P2, at(0, 0))
	if s.Winner() != None || s.Turn() != P1 {
		t.Fatal("game ended on the opening move")
	}
	play(t, s, P1, at(1, 0))
	if s.Winner() != None {
		t.Fatal("game ended before anyone was eliminated")
	}
}

func TestEliminationWins(t *testing.T) {
	s := New(P1)
	play(t, s, P1, at(0, 0))
	play(t, s, P2, at(0, 1))
	turn := play(t, s, P1, at(0, 0))
	if turn.Winner != P1 || s.Winner() != P1 || s.Turn() != None {
		t.Fatalf("winner = %d", s.Winner())
	}
	if _, err := s.Play(Move{P2, at(5, 5)}); !errors.Is(err, ErrGameOver) {
		t.Fatalf("err = %v", err)
	}
}

// On a board this full the chain would never settle; the win must end it.
func TestEndlessChainStopsAtWin(t *testing.T) {
	s := New(P1)
	for r := range s.board {
		for c := range s.board[r] {
			s.board[r][c] = Cell{P1, Capacity(at(r, c)) - 1}
		}
	}
	s.board[7][7].Owner = P2
	turn := play(t, s, P1, at(0, 0))
	if turn.Winner != P1 || len(turn.Waves) > 100 {
		t.Fatalf("winner %d after %d waves", turn.Winner, len(turn.Waves))
	}
}

func randomGame(t *testing.T, seed int64) *State {
	t.Helper()
	rng := rand.New(rand.NewSource(seed))
	s := New(Player(1 + seed%2))
	for s.Winner() == None {
		p := s.Turn()
		b := s.Board()
		var legal []Pos
		for r := 0; r < Size; r++ {
			for c := 0; c < Size; c++ {
				if b.At(at(r, c)).Owner != p.Other() {
					legal = append(legal, at(r, c))
				}
			}
		}
		if len(legal) == 0 {
			t.Fatalf("seed %d: player %d has no legal move", seed, p)
		}
		turn := play(t, s, p, legal[rng.Intn(len(legal))])
		after := s.Board()
		if got := after.Orbs(P1) + after.Orbs(P2); got != s.MoveCount() {
			t.Fatalf("seed %d: %d orbs after %d moves", seed, got, s.MoveCount())
		}
		for r := range after {
			for c, cell := range after[r] {
				if (cell.Owner == None) != (cell.Count == 0) {
					t.Fatalf("seed %d: bad cell %+v", seed, cell)
				}
				if turn.Winner == None && cell.Count >= Capacity(at(r, c)) {
					t.Fatalf("seed %d: board left unstable", seed)
				}
			}
		}
	}
	return s
}

func TestRandomGamesFinishAndReplayIdentically(t *testing.T) {
	for seed := int64(0); seed < 500; seed++ {
		s := randomGame(t, seed)
		r, turns, err := Replay(s.Starter(), s.Moves())
		if err != nil {
			t.Fatal(err)
		}
		if r.Hash() != s.Hash() || r.Board() != s.Board() || len(turns) != s.MoveCount() {
			t.Fatalf("seed %d: replay diverged", seed)
		}
	}
}

func TestReplayRejectsIllegalHistory(t *testing.T) {
	if _, _, err := Replay(P1, []Move{{P1, at(0, 0)}, {P1, at(0, 0)}}); !errors.Is(err, ErrNotYourTurn) {
		t.Fatalf("err = %v", err)
	}
}

// One whole game, pinned move by move and as a digest. If this fails, the rules
// have changed: old and new copies of the game can no longer play each other,
// so netplay.ProtocolVersion has to change too.
func TestGoldenGame(t *testing.T) {
	const script = `A3 E5 F1 E2 C8 A8 H3 H5 C2 B8 D3 D5 A7 D1 G4 F2 H8 H7 H6 G3 C3 F2 B5 G2 E4 B7 A5
		F6 F3 G7 F4 H5 C4 E1 A7 B3 F3 G8 H1 D6 D3 H5 H2 G6 A2 D6 C5 H5 D4 B6 E6 E8 B4 F7 E4 D6 H3 D5
		D4 E3 D8 H4 D8 H6 H2 B6 G4 F8 E6 E2 C6 F6 A2 F8 A3 B8 H6 B2 E7 H4 H5 F2 A6 A8 A8 D2 A5 H3 D3
		G5 A2 B7 D3 E8 A4 H1 H8 E5 A8 H2 B3 D3 E8 G3 H8 H3 E8`
	s := New(P1)
	waves, explosions, captured := 0, 0, 0
	for _, name := range strings.Fields(script) {
		turn := play(t, s, s.Turn(), at(int(name[1]-'1'), int(name[0]-'A')))
		waves += len(turn.Waves)
		explosions += turn.Exploded()
		captured += turn.Captured
	}
	if s.Winner() != P1 || s.MoveCount() != 107 || waves != 47 || explosions != 95 || captured != 58 {
		t.Errorf("winner %d after %d moves, %d waves, %d explosions and %d captures",
			s.Winner(), s.MoveCount(), waves, explosions, captured)
	}
	if got := s.Hash(); got != 0x46ec76a5f557d90f {
		t.Errorf("hash = %#x", got)
	}
}
