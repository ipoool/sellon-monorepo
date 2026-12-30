package middleware

import (
	"net/http"
	"net/netip"
	"strings"
)

// cloudflareRanges is https://www.cloudflare.com/ips/ (checked 2026-12-30).
// Cloudflare announces additions well ahead. A missing range is not a hole:
// visitors arriving through it merely share a bucket per edge address.
var cloudflareRanges = mustPrefixes(
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
	"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
	"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
)

func mustPrefixes(cidrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(cidrs))
	for i, c := range cidrs {
		out[i] = netip.MustParsePrefix(c)
	}
	return out
}

// visitorKey turns the TCP peer into the address of the actual visitor,
// believing a header only when the hop that wrote it is one of ours:
//
//  1. A public peer connected to us directly; its headers mean nothing.
//  2. A private/loopback peer is Caddy (or the web container relaying the
//     headers Caddy gave it). The LAST X-Forwarded-For entry is the address
//     that connected to Caddy; anything before it is caller-supplied.
//  3. When that address is Cloudflare's, CF-Connecting-IP is the visitor.
//     Custom domains skip Cloudflare, so there the header is ignored.
//
// IPv6 is bucketed by /64: one subscriber holds a whole /64, and per-address
// buckets would hand them an unlimited supply.
func visitorKey(peer string, h http.Header) string {
	addr, ok := parseIP(peer)
	if !ok {
		return peer
	}
	if !addr.IsPrivate() && !addr.IsLoopback() {
		return bucketAddr(addr)
	}
	values := h.Values("X-Forwarded-For")
	if len(values) == 0 {
		return bucketAddr(addr)
	}
	hops := strings.Split(values[len(values)-1], ",")
	edge, ok := parseIP(hops[len(hops)-1])
	if !ok {
		return bucketAddr(addr)
	}
	if isCloudflare(edge) {
		if visitor, ok := parseIP(h.Get("CF-Connecting-IP")); ok {
			return bucketAddr(visitor)
		}
	}
	return bucketAddr(edge)
}

func parseIP(s string) (netip.Addr, bool) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}, false
	}
	return a.Unmap().WithZone(""), true
}

func isCloudflare(a netip.Addr) bool {
	for _, p := range cloudflareRanges {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func bucketAddr(a netip.Addr) string {
	if a.Is4() {
		return a.String()
	}
	p, err := a.Prefix(64)
	if err != nil {
		return a.String()
	}
	return p.String()
}
