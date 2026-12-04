package ultimate

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// DefaultPort is the port of the device's web server.
const DefaultPort = "80"

// maxAddress bounds the text of an address.
const maxAddress = 255

// ParseAddress checks the address the user typed in the settings and returns
// it as "host:port" (the default port is added). It accepts a host name or an
// IP address, optionally with a port, and optionally behind "http://". It
// refuses anything else: other schemes (the device speaks plain HTTP), user
// information, paths, queries, fragments, spaces and control characters. The
// device is meant to sit on the local network; an IP address that is not a
// private, loopback or link-local one is refused here, and the same rule is
// applied again to every address a host name resolves to when connecting.
func ParseAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("ultimate: no address")
	}
	if len(s) > maxAddress {
		return "", errors.New("ultimate: the address is too long")
	}
	for _, r := range s {
		if r < 0x21 || r > 0x7e {
			return "", errors.New("ultimate: the address has a space, control or non-ASCII character")
		}
	}
	if i := strings.Index(s, "://"); i >= 0 {
		if !strings.EqualFold(s[:i], "http") {
			return "", errors.New("ultimate: only http addresses are supported")
		}
		s = s[i+3:]
	}
	if strings.ContainsAny(s, "/\\?#@%") {
		return "", errors.New("ultimate: the address must be a host or host:port, without credentials or a path")
	}
	host, port := s, DefaultPort
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return "", errors.New("ultimate: bad IPv6 address")
		}
		host = s[1:end]
		if rest := s[end+1:]; rest != "" {
			if rest[0] != ':' {
				return "", errors.New("ultimate: bad address")
			}
			port = rest[1:]
		}
		if a, err := netip.ParseAddr(host); err != nil || !a.Is6() {
			return "", errors.New("ultimate: bad IPv6 address")
		}
	} else if i := strings.LastIndexByte(s, ':'); i >= 0 {
		if strings.Count(s, ":") > 1 {
			return "", errors.New("ultimate: an IPv6 address needs square brackets")
		}
		host, port = s[:i], s[i+1:]
	}
	if host == "" {
		return "", errors.New("ultimate: no host in the address")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || len(port) > 5 {
		return "", fmt.Errorf("ultimate: bad port %q", port)
	}
	port = strconv.Itoa(n)
	if a, err := netip.ParseAddr(host); err == nil {
		if !lanAddr(a) {
			return "", errors.New("ultimate: the address is not on the local network")
		}
	} else if !validHostName(host) {
		return "", errors.New("ultimate: bad host name")
	}
	return net.JoinHostPort(host, port), nil
}

// validHostName accepts letters, digits, hyphens, underscores and dots, in
// labels of 1 to 63 characters that do not start or end with a hyphen.
func validHostName(h string) bool {
	h = strings.TrimSuffix(h, ".")
	if h == "" || len(h) > 253 {
		return false
	}
	start := 0
	for i := 0; i <= len(h); i++ {
		if i < len(h) && h[i] != '.' {
			c := h[i]
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
			continue
		}
		if l := i - start; l < 1 || l > 63 || h[start] == '-' || h[i-1] == '-' {
			return false
		}
		start = i + 1
	}
	return true
}

// lanAddr reports whether a is a private, loopback or link-local address.
func lanAddr(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast()
}
