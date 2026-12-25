package p2p

import (
	"bytes"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"
)

// kind is the first byte of a code. A change to the format needs new values.
type kind byte

const (
	kindInvite kind = 0x11
	kindReply  kind = 0x12
)

const (
	secretSize   = 16
	tagSize      = 4 // ties a reply to its invite
	checksumSize = 3
	maxAddrs     = 8
	flagStrict   = 1
)

// code is what the players send each other: where the sender can be reached,
// and either the secret of the match or proof of knowing it.
type code struct {
	kind   kind
	key    []byte // the secret of an invite, the tag of a reply
	strict bool   // the sender's router picks a new port for every destination
	addrs  []netip.AddrPort
}

// Letters and digits survive any chat program, and are selected as one word.
var alphabet = base32.StdEncoding.WithPadding(base32.NoPadding)

func (c code) String() string {
	data := append([]byte{byte(c.kind)}, c.key...)
	var flags byte
	if c.strict {
		flags |= flagStrict
	}
	data = append(data, flags)
	for _, a := range c.addrs {
		ip := a.Addr().AsSlice()
		data = append(data, byte(len(ip)))
		data = append(data, ip...)
		data = binary.BigEndian.AppendUint16(data, a.Port())
	}
	sum := sha256.Sum256(data)
	return alphabet.EncodeToString(append(data, sum[:checksumSize]...))
}

// parseCode reads a code of the wanted kind as pasted by a player. Its errors
// are meant for them.
func parseCode(s string, want kind) (code, error) {
	noun := "an invite code"
	if want == kindReply {
		noun = "a reply code"
	}
	s = strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' {
			return r
		}
		return -1 // line breaks and quotation marks picked up on the way
	}, strings.ToUpper(s))
	data, err := alphabet.DecodeString(s)
	if err != nil || len(data) < 1+tagSize+1+checksumSize {
		return code{}, errors.New("That is not " + noun + ": copy the whole code and paste it again")
	}
	data, sum := data[:len(data)-checksumSize], data[len(data)-checksumSize:]
	if whole := sha256.Sum256(data); !bytes.Equal(sum, whole[:checksumSize]) {
		return code{}, errors.New("Part of that code is missing: copy the whole code and paste it again")
	}
	c := code{kind: kind(data[0])}
	size := secretSize
	switch {
	case c.kind != kindInvite && c.kind != kindReply:
		return code{}, errors.New("That code comes from a different version of the game: both players need the same one")
	case c.kind != want && want == kindInvite:
		return code{}, errors.New("That is a reply code: it goes to the player who sent the invite")
	case c.kind != want:
		return code{}, errors.New("That is an invite code: your friend has to send you the reply code it gives them")
	case c.kind == kindReply:
		size = tagSize
	}
	malformed := errors.New("That is not " + noun + " this version of the game understands")
	data = data[1:]
	if len(data) < size+1 {
		return code{}, malformed
	}
	c.key, c.strict, data = data[:size], data[size]&flagStrict != 0, data[size+1:]
	for len(data) > 0 {
		n := int(data[0])
		if (n != 4 && n != 16) || len(data) < 1+n+2 || len(c.addrs) == maxAddrs {
			return code{}, malformed
		}
		ip, _ := netip.AddrFromSlice(data[1 : 1+n])
		a := netip.AddrPortFrom(ip.Unmap(), binary.BigEndian.Uint16(data[1+n:]))
		if a.Port() == 0 || ip.IsMulticast() || ip.IsUnspecified() {
			return code{}, malformed
		}
		c.addrs = append(c.addrs, a)
		data = data[1+n+2:]
	}
	if len(c.addrs) == 0 {
		return code{}, malformed
	}
	return c, nil
}
