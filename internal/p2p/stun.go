package p2p

import (
	"bytes"
	"encoding/binary"
	"net/netip"
)

// The sliver of STUN (RFC 8489) needed to ask a server which address and port
// our packets come from.
const (
	stunHeader  = 20
	stunRequest = 0x0001
	stunSuccess = 0x0101
	stunMapped  = 0x0020 // XOR-MAPPED-ADDRESS
	stunCookie  = 0x2112A442
)

type transaction [12]byte

func bindingRequest(id transaction) []byte {
	b := make([]byte, 8, stunHeader)
	binary.BigEndian.PutUint16(b, stunRequest)
	binary.BigEndian.PutUint32(b[4:], stunCookie)
	return append(b, id[:]...)
}

// parseBinding returns the address in a successful answer to request id.
func parseBinding(b []byte, id transaction) (netip.AddrPort, bool) {
	none := netip.AddrPort{}
	if len(b) < stunHeader || binary.BigEndian.Uint16(b) != stunSuccess ||
		binary.BigEndian.Uint32(b[4:]) != stunCookie || !bytes.Equal(b[8:stunHeader], id[:]) {
		return none, false
	}
	mask := b[4:stunHeader] // the cookie and the transaction ID
	for rest := b[stunHeader:]; len(rest) >= 4; {
		typ, n := binary.BigEndian.Uint16(rest), int(binary.BigEndian.Uint16(rest[2:]))
		rest = rest[4:]
		if n > len(rest) {
			break
		}
		if typ == stunMapped && (n == 8 || n == 20) {
			ip := bytes.Clone(rest[4:n])
			for i := range ip {
				ip[i] ^= mask[i]
			}
			addr, _ := netip.AddrFromSlice(ip)
			port := binary.BigEndian.Uint16(rest[2:]) ^ stunCookie>>16
			return netip.AddrPortFrom(addr.Unmap(), port), port != 0
		}
		rest = rest[min(len(rest), (n+3)&^3):]
	}
	return none, false
}
