package netplay

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// Winsock's codes: on Windows the syscall package's portable names have values
// of their own that the network stack never returns.
const (
	wsaAddrInUse   = syscall.Errno(10048)
	wsaConnRefused = syscall.Errno(10061)
)

func isErrno(err error, codes ...syscall.Errno) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && slices.Contains(codes, errno)
}

// normaliseAddr turns what a player typed into host:port form.
func normaliseAddr(addr string) (string, error) {
	addr = strings.Join(strings.Fields(addr), "")
	if addr == "" {
		return "", errors.New("Enter the address shown on the host's screen")
	}
	// A bare IPv6 address is full of colons that do not introduce a port.
	bare := strings.TrimSuffix(strings.TrimPrefix(addr, "["), "]")
	if _, err := netip.ParseAddr(bare); err == nil || !strings.Contains(addr, ":") {
		return net.JoinHostPort(bare, strconv.Itoa(DefaultPort)), nil
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return "", fmt.Errorf("%q is not an address: it should look like 192.168.1.20 or 192.168.1.20:%d", addr, DefaultPort)
	}
	if port == "" {
		port = strconv.Itoa(DefaultPort)
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return "", fmt.Errorf("%q is not a port: it should be a number from 1 to 65535", port)
	}
	return net.JoinHostPort(host, port), nil
}

// ListAddresses returns the addresses of this machine's network interfaces.
// Android lets only its own Java API see them, so there the app replaces this
// before anything else runs.
var ListAddresses = interfaceAddresses

// LocalAddresses lists this machine's IPv4 addresses that an opponent on the
// same network might reach it at, the likeliest first.
func LocalAddresses() []string { return lanAddresses(ListAddresses()) }

func interfaceAddresses() []netip.Addr {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var ips []netip.Addr
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if prefix, err := netip.ParsePrefix(a.String()); err == nil {
				ips = append(ips, prefix.Addr())
			}
		}
	}
	return ips
}

// lanAddresses picks the usable IPv4 addresses, private ranges first.
func lanAddresses(ips []netip.Addr) []string {
	var private, public []string
	for _, ip := range ips {
		switch {
		case !ip.Is4() || ip.IsLoopback() || ip.IsLinkLocalUnicast():
		case ip.IsPrivate():
			private = append(private, ip.String())
		default:
			public = append(public, ip.String())
		}
	}
	return append(private, public...)
}
