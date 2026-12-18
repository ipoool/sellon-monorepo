package handler

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Promo Kue Lebaran 2026!":  "promo-kue-lebaran-2026",
		"  --Diskon__Akhir/Tahun ": "diskon-akhir-tahun",
		"Kopi Susu  Gula Aren":     "kopi-susu-gula-aren",
		"Ñandú ☕":                  "and",
		"":                         "",
	}
	for in, want := range cases {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
	long := slugify(strings.Repeat("abc ", 40))
	if len(long) > 60 || strings.HasSuffix(long, "-") {
		t.Errorf("long slug not bounded/trimmed: %q", long)
	}
}

// A public page renders these as hrefs and srcs: anything that is not plain
// http(s), an anchor, or a same-site path is a stored-XSS vector.
func TestSafePageURL(t *testing.T) {
	ok := []string{"", "https://wa.me/62812", "http://a.b/c", "#pesan", "/toko/product/x"}
	bad := []string{
		"javascript:alert(1)", " JavaScript:alert(1)", "data:text/html,x",
		"vbscript:x", "java\tscript:x", "//evil.example/x", "ftp://x",
	}
	for _, u := range ok {
		if !safePageURL(u) {
			t.Errorf("safePageURL(%q) = false, want true", u)
		}
	}
	for _, u := range bad {
		if safePageURL(u) {
			t.Errorf("safePageURL(%q) = true, want false", u)
		}
	}
}

func TestContentURLWalkFindsNestedLinks(t *testing.T) {
	var tree any
	_ = json.Unmarshal([]byte(`{"sections":[{"type":"hero","cta":{"label":"x","link_url":"https://ok"}},
		{"type":"gallery","images":[{"image_url":"https://ok"},{"image_url":"javascript:alert(1)"}]}]}`), &tree)
	if bad, ok := checkContentURLs(tree); ok || bad != "javascript:alert(1)" {
		t.Fatalf("walker missed nested javascript: URL (ok=%v bad=%q)", ok, bad)
	}
	// A plain text field may say anything — only URL-named keys are checked.
	_ = json.Unmarshal([]byte(`{"sections":[{"type":"text","body":"javascript: is a word"}]}`), &tree)
	if _, ok := checkContentURLs(tree); !ok {
		t.Fatal("walker rejected a non-URL text field")
	}
}

func TestSalesPageReqValidate(t *testing.T) {
	base := func() salesPageReq {
		return salesPageReq{Title: "Promo Lebaran", Content: json.RawMessage(`{"sections":[]}`)}
	}

	r := base()
	if msg := r.validate(); msg != "" || r.Slug != "promo-lebaran" {
		t.Fatalf("valid request refused (%q) or slug not derived (%q)", msg, r.Slug)
	}

	r = base()
	r.Title = "  "
	if r.validate() == "" {
		t.Error("empty title accepted")
	}

	r = base()
	r.Slug = "Bad Slug!"
	if r.validate() == "" {
		t.Error("invalid slug accepted")
	}

	r = base()
	r.Content = json.RawMessage(`[1,2]`)
	if r.validate() == "" {
		t.Error("non-object content accepted")
	}

	r = base()
	r.Content = json.RawMessage(`{"sections":[{"link_url":"javascript:alert(1)"}]}`)
	if r.validate() == "" {
		t.Error("javascript: link inside content accepted")
	}

	// Tracker ids go into <script> tags: only the vendor's exact shape.
	for _, tc := range []struct {
		set  func(*salesPageReq)
		good bool
	}{
		{func(r *salesPageReq) { r.TikTokPixelID = "c4abcdefghij1234567" }, true},
		{func(r *salesPageReq) { r.TikTokPixelID = "C4AB');alert(1);//" }, false},
		{func(r *salesPageReq) { r.GA4MeasurementID = "g-abc123xyz" }, true},
		{func(r *salesPageReq) { r.GA4MeasurementID = "UA-1234-1" }, false},
		{func(r *salesPageReq) { r.GTMContainerID = "GTM-ABC1234" }, true},
		{func(r *salesPageReq) { r.GTMContainerID = "GTM-ABC</script>" }, false},
	} {
		r := base()
		tc.set(&r)
		msg := r.validate()
		if (msg == "") != tc.good {
			t.Errorf("tracker case good=%v got msg %q (req %+v)", tc.good, msg, r)
		}
	}
	// Normalised to upper case before storage.
	r = base()
	r.GA4MeasurementID = "g-abc123xyz"
	_ = r.validate()
	if r.GA4MeasurementID != "G-ABC123XYZ" {
		t.Errorf("GA4 id not upper-cased: %q", r.GA4MeasurementID)
	}
}

// Campaign parameters describe the ad and are always kept; device
// identifiers are what Meta matches a person on, so a "Tolak" on the cookie
// banner must keep them off the order.
func TestBuildAttributionHonoursConsent(t *testing.T) {
	raw := map[string]string{
		"utm_source":   "facebook",
		"utm_campaign": "lebaran\x00-2026",
		"fbclid":       "IwAR0abc",
		"fbp":          "fb.1.1700000000000.123456789",
		"fbc":          "fb.1.1700000000000.IwAR0abc",
		"landing_url":  "https://sellon.id/toko/p/promo?utm_source=facebook",
		"evil":         "x",
	}
	req := httptest.NewRequest("POST", "/", nil)
	req.Header.Set("CF-Connecting-IP", "203.0.113.9")
	req.Header.Set("User-Agent", "Mozilla/5.0 Test")

	no := false
	var refused map[string]string
	_ = json.Unmarshal(buildAttribution(req, raw, &no), &refused)
	if refused["utm_source"] != "facebook" || refused["utm_campaign"] != "lebaran-2026" {
		t.Errorf("campaign params not kept/cleaned: %v", refused)
	}
	for _, k := range []string{"fbclid", "fbp", "fbc", "client_ip", "user_agent", "evil"} {
		if _, has := refused[k]; has {
			t.Errorf("refused consent still stored %q", k)
		}
	}

	yes := true
	var accepted map[string]string
	_ = json.Unmarshal(buildAttribution(req, raw, &yes), &accepted)
	for _, k := range []string{"fbclid", "fbp", "fbc", "client_ip", "user_agent", "landing_url"} {
		if accepted[k] == "" {
			t.Errorf("accepted consent dropped %q: %v", k, accepted)
		}
	}
	if _, has := accepted["evil"]; has {
		t.Error("unknown key stored")
	}

	bad := map[string]string{"fbp": "fb.1.x');", "landing_url": "javascript:alert(1)"}
	var rejected map[string]string
	_ = json.Unmarshal(buildAttribution(req, bad, &yes), &rejected)
	if rejected["fbp"] != "" || rejected["landing_url"] != "" {
		t.Errorf("malformed values stored: %v", rejected)
	}

	if b := buildAttribution(httptest.NewRequest("POST", "/", nil), map[string]string{}, nil); b != nil {
		t.Errorf("empty attribution should store NULL, got %s", b)
	}
}
