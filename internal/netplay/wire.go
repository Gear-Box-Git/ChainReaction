// Package netplay plays a match between two machines.
//
// The host owns the only match.Series and is the sole authority: the client
// sends intentions ("this cell, at this point in the match") and applies
// nothing until the host has accepted it. Because the rules are deterministic,
// moves alone keep the client's mirror in step; a hash sent with every move
// proves that they did, and a full resynchronisation repairs it if they did not.
//
// The protocol is newline-delimited JSON over TCP, or over whatever
// connection HostOn and JoinVia are given. The client opens with
// msgHello and the host answers with msgWelcome or msgRefuse.
package netplay

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

const (
	// DefaultPort is the TCP port matches are hosted on unless told otherwise.
	DefaultPort = 47820
	// ProtocolVersion must be equal on both machines. The meaning of the t,
	// game, v and reason fields must survive version changes, so that a
	// mismatch can still be explained.
	ProtocolVersion = 1
)

// maxTurnTime is the longest time limit for a turn that makes sense, in seconds.
const maxTurnTime = 3600

const (
	// maxMessage bounds one message. The longest is a snapshot: the board holds
	// at most 160 orbs without exploding for ever, so no round lasts much more
	// than 160 moves of under 30 bytes each.
	maxMessage = 8 << 10
	maxName    = 20  // runes
	maxReason  = 100 // runes
	magic      = "chain-reaction"
)

// Message types. Position means the message carries Epoch and Count.
const (
	msgHello   = "hello"   // client: Game, Version, Name, Timer, and Token to reclaim a seat
	msgWelcome = "welcome" // host: Game, Version, Token, Snapshot
	msgRefuse  = "refuse"  // host: Game, Version, Reason (a code)

	msgPing = "ping" // both: proof of life
	msgBye  = "bye"  // both: Reason (a code); the sender has left for good

	msgMove     = "move"     // client: position, Cell
	msgTimeUp   = "timeup"   // client: position; pick a cell for me
	msgPlayed   = "played"   // host: position after the move, Cell, Player, Hash, Wins, Late
	msgRejected = "rejected" // host: Reason (text)

	msgAsk      = "ask"      // both: the sender wants a new round; position from the client
	msgAnswer   = "answer"   // client: position, Accept
	msgDeclined = "declined" // host

	msgResync = "resync" // client: the mirror is wrong, send a snapshot
	msgRound  = "round"  // host: Snapshot, for a new round or a resync
)

// Reason codes for msgRefuse and msgBye.
const (
	codeVersion = "version"
	codeFull    = "full"
	codeUnknown = "unknown" // the token does not belong to this match
	codeInvalid = "invalid" // the peer broke the protocol
	codeLeft    = "left"
)

// message is every message there is; unused fields stay off the wire.
type message struct {
	Type    string `json:"t"`
	Game    string `json:"game,omitempty"`
	Version int    `json:"v,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Name    string `json:"name,omitempty"`
	Token   string `json:"token,omitempty"`
	Timer   bool   `json:"timer,omitempty"` // the client can time turns; version 1 did not always

	// Epoch and Count pin a message to a position. Epoch counts every fresh
	// board; the round number would not do, as restarting a round keeps it.
	// Count is the number of moves on the board.
	Epoch int `json:"epoch,omitempty"`
	Count int `json:"n,omitempty"`

	Cell     *game.Pos   `json:"at,omitempty"`
	Player   game.Player `json:"p,omitempty"`
	Accept   bool        `json:"yes,omitempty"`
	Late     bool        `json:"late,omitempty"` // time ran out, so the host picked the cell
	Hash     string      `json:"hash,omitempty"`
	Wins     [2]int      `json:"wins,omitzero"`
	Snapshot *snapshot   `json:"round,omitempty"`
}

// snapshot is a match.RoundStarted on the wire.
type snapshot struct {
	Epoch   int         `json:"epoch"`
	Round   int         `json:"round"`
	Starter game.Player `json:"starter"`
	Moves   []game.Move `json:"moves"`
	Wins    [2]int      `json:"wins"`
	Names   [2]string   `json:"names"`
	Hash    string      `json:"hash"`

	TurnTime int `json:"turn,omitempty"` // seconds, or 0 for no limit
}

// restore rebuilds the game a snapshot describes, trusting none of it.
func (s *snapshot) restore() (*game.State, match.RoundStarted, error) {
	if s == nil || s.Round < 1 || !s.Starter.Valid() || s.TurnTime < 0 || s.TurnTime > maxTurnTime {
		return nil, match.RoundStarted{}, protocolError("incomplete snapshot")
	}
	state, _, err := game.Replay(s.Starter, s.Moves)
	if err != nil {
		return nil, match.RoundStarted{}, protocolError("unplayable snapshot: " + err.Error())
	}
	if hashOf(state) != s.Hash {
		return nil, match.RoundStarted{}, protocolError("snapshot does not match its hash")
	}
	return state, match.RoundStarted{
		Round: s.Round, Starter: s.Starter, Moves: s.Moves, Wins: s.Wins,
		Names:    [2]string{cleanName(s.Names[0], game.P1), cleanName(s.Names[1], game.P2)},
		TurnTime: s.TurnTime,
	}, nil
}

// protocolError means the peer sent something it should not have, as opposed
// to the connection failing.
type protocolError string

func (e protocolError) Error() string { return "protocol error: " + string(e) }

func encode(m message) []byte {
	data, err := json.Marshal(m)
	if err != nil {
		panic(err) // unreachable: message holds only plain values
	}
	return append(data, '\n')
}

func decode(line []byte) (message, error) {
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		return message{}, protocolError("malformed message")
	}
	return m, nil
}

// hashOf formats a state's hash as text, since many JSON implementations round
// 64-bit numbers.
func hashOf(s *game.State) string { return strconv.FormatUint(s.Hash(), 16) }

// cleanName makes a name from anywhere safe to show on one line.
func cleanName(name string, p game.Player) string {
	if name = cleanText(name, maxName); name != "" {
		return name
	}
	return "Player " + strconv.Itoa(int(p))
}

// cleanText drops unprintable runes, including those that reorder text,
// collapses white space and limits the length to limit runes.
func cleanText(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r) || r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, s)
	runes := []rune(strings.Join(strings.Fields(s), " "))
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return strings.TrimSpace(string(runes))
}

// timing holds every delay in the protocol so that tests can shorten them.
type timing struct {
	dial      time.Duration // to establish a TCP connection
	handshake time.Duration // for the first message to arrive
	beat      time.Duration // between pings
	silence   time.Duration // without any message before the peer counts as gone
	linger    time.Duration // to deliver a last message before closing
	grace     time.Duration // to come back after losing the connection
	retryMin  time.Duration // before the second attempt to reconnect, then doubling
	retryMax  time.Duration
	slack     time.Duration // for a move to arrive after its player's time ran out
}

var defaultTiming = timing{
	dial:      5 * time.Second,
	handshake: 5 * time.Second,
	beat:      2 * time.Second,
	silence:   8 * time.Second,
	linger:    time.Second,
	grace:     60 * time.Second,
	retryMin:  250 * time.Millisecond,
	retryMax:  4 * time.Second,
	slack:     5 * time.Second,
}
