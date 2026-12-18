package handler

import "testing"

func TestNormalizeSocialHandle(t *testing.T) {
	cases := []struct {
		raw   string
		re    string // "threads" | "x"
		want  string
		valid bool
	}{
		{"", "x", "", true},
		{"  @kortingid ", "x", "@kortingid", true},
		{"kortingid", "threads", "@kortingid", true},
		{"https://www.threads.net/@korting.id", "threads", "@korting.id", true},
		{"threads.com/@korting.id?igshid=x", "threads", "@korting.id", true},
		{"https://x.com/kortingid/status/123", "x", "@kortingid", true},
		{"twitter.com/kortingid", "x", "@kortingid", true},
		{"korting.id", "x", "", false},                       // X has no dots
		{"a_very_long_handle_for_x", "x", "", false},         // > 15
		{"@evil\"><script>", "threads", "", false},           // never reaches a link
		{"https://evil.example/@toko", "threads", "", false}, // foreign host stays a path -> invalid
	}
	for _, c := range cases {
		re, hosts := threadsHandleRe, []string{"threads.net/", "threads.com/"}
		if c.re == "x" {
			re, hosts = xHandleRe, []string{"x.com/", "twitter.com/"}
		}
		got, ok := normalizeSocialHandle(c.raw, re, hosts...)
		if ok != c.valid || got != c.want {
			t.Errorf("normalize(%q, %s) = %q,%v; want %q,%v", c.raw, c.re, got, ok, c.want, c.valid)
		}
	}
}
