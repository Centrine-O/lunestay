package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ClientIP returns the address rate limits should be counted against.
//
// X-Forwarded-For is attacker-controlled unless a proxy we trust wrote it, so
// the header is read only when the request actually arrived from a trusted
// address. From there the chain is walked right to left, skipping hops we
// also trust, and the first address we do not trust is the client. Anyone
// else's invented header is ignored, and they are limited by their socket.
func ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	socket := addrFromRemote(r.RemoteAddr)
	if !isTrusted(socket, trusted) {
		return socket
	}

	hops := forwardedHops(r)
	for i := len(hops) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if !isTrusted(addr, trusted) {
			return addr
		}
	}
	return socket
}

// forwardedHops collects every X-Forwarded-For entry, in order.
func forwardedHops(r *http.Request) []string {
	var hops []string
	for _, header := range r.Header.Values("X-Forwarded-For") {
		for _, hop := range strings.Split(header, ",") {
			if hop = strings.TrimSpace(hop); hop != "" {
				hops = append(hops, hop)
			}
		}
	}
	return hops
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	if !addr.IsValid() {
		return false
	}
	for _, prefix := range trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func addrFromRemote(remoteAddr string) netip.Addr {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	addr, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return netip.Addr{}
	}
	return addr.Unmap()
}
