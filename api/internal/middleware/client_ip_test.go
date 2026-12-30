package middleware

import (
	"net/http"
	"testing"
)

func TestVisitorKey(t *testing.T) {
	const caddy, cfEdge = "172.18.0.1", "162.158.10.20"
	cases := []struct {
		name, peer, xff, cf, want string
	}{
		{"platform domain, via Cloudflare", caddy, cfEdge, "203.0.113.9", "203.0.113.9"},
		{"custom domain, no Cloudflare", caddy, "203.0.113.9", "", "203.0.113.9"},
		{"forged CF header on a custom domain", caddy, "203.0.113.9", "1.2.3.4", "203.0.113.9"},
		{"forged leading hop", caddy, "1.2.3.4, 203.0.113.9", "", "203.0.113.9"},
		{"direct to the API port, headers forged", "203.0.113.9", cfEdge, "1.2.3.4", "203.0.113.9"},
		{"internal call without headers", caddy, "", "", caddy},
		{"garbage headers", caddy, "nonsense", "1.2.3.4", caddy},
		{"Cloudflare without visitor header", caddy, cfEdge, "", cfEdge},
		{"IPv6 shares its /64", caddy, cfEdge, "2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64"},
	}
	for _, c := range cases {
		h := http.Header{}
		if c.xff != "" {
			h.Set("X-Forwarded-For", c.xff)
		}
		if c.cf != "" {
			h.Set("CF-Connecting-IP", c.cf)
		}
		if got := visitorKey(c.peer, h); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
