package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/sellon/sellon/api/internal/repository"
)

// WithSalesPages lets checkout attribute orders to a Halaman Jualan. Optional
// so the handler keeps working (without attribution) if it is never set.
func (h *StorefrontHandler) WithSalesPages(pages *repository.SalesPageRepo) *StorefrontHandler {
	h.salesPages = pages
	return h
}

// Ad-click attribution the browser may send with an order. Everything here is
// attacker-controlled, so each key is allow-listed and bounded; unknown keys
// are dropped rather than stored.
var (
	attrCampaignKeys = []string{"utm_source", "utm_medium", "utm_campaign", "utm_content", "utm_term"}
	// Click ids and Meta browser cookies identify a device: kept only when
	// the buyer accepted tracking cookies.
	attrClickKeys = []string{"fbclid", "ttclid", "gclid"}

	fbpRe = regexp.MustCompile(`^fb\.[0-9]\.[0-9]{10,16}\.[0-9]{1,30}$`)
	fbcRe = regexp.MustCompile(`^fb\.[0-9]\.[0-9]{10,16}\.[A-Za-z0-9_\-]{1,500}$`)
	// Click ids are opaque vendor tokens; letters, digits, - and _ only.
	clickIDRe = regexp.MustCompile(`^[A-Za-z0-9_\-.]{1,500}$`)
)

func cleanAttrText(v string, max int) string {
	v = strings.TrimSpace(v)
	var b strings.Builder
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	if len([]rune(out)) > max {
		out = string([]rune(out)[:max])
	}
	return out
}

// buildAttribution returns the JSON to store on the order, or nil when there
// is nothing worth keeping.
//
// Consent decides what survives. Campaign parameters (utm_*) describe the
// ad, not the person, so they are kept regardless. Click ids, the _fbp/_fbc
// cookies, IP and user agent are what Meta matches a person on; they are
// kept only on an explicit "accepted" — the same rule the CAPI notifier
// applies, so a "Tolak" on the banner reaches the server side too.
func buildAttribution(r *http.Request, raw map[string]string, consent *bool) []byte {
	out := map[string]string{}
	for _, k := range attrCampaignKeys {
		if v := cleanAttrText(raw[k], 150); v != "" {
			out[k] = v
		}
	}
	if lu := cleanAttrText(raw["landing_url"], maxSalesPageURL); lu != "" && safePageURL(lu) &&
		(strings.HasPrefix(strings.ToLower(lu), "https://") || strings.HasPrefix(strings.ToLower(lu), "http://")) {
		out["landing_url"] = lu
	}
	if consent != nil && *consent {
		for _, k := range attrClickKeys {
			if v := strings.TrimSpace(raw[k]); clickIDRe.MatchString(v) {
				out[k] = v
			}
		}
		if v := strings.TrimSpace(raw["fbp"]); fbpRe.MatchString(v) {
			out["fbp"] = v
		}
		if v := strings.TrimSpace(raw["fbc"]); fbcRe.MatchString(v) {
			out["fbc"] = v
		}
		if ip := clientIP(r); ip != "" {
			out["client_ip"] = ip
		}
		if ua := cleanAttrText(r.UserAgent(), 400); ua != "" {
			out["user_agent"] = ua
		}
	}
	if len(out) == 0 {
		return nil
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return b
}

// resolveSalesPage returns the page id an order may be attributed to: only a
// published page of this same store. Anything else is ignored rather than
// rejected — a buyer must never lose their order because the seller
// unpublished the page mid-checkout.
func (h *StorefrontHandler) resolveSalesPage(ctx context.Context, storeID uuid.UUID, raw string) *uuid.UUID {
	if h.salesPages == nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil
	}
	if _, err := h.salesPages.FindPublishedByID(ctx, storeID, id); err != nil {
		return nil
	}
	return &id
}

// orderPageTrackers returns the tracker ids of the page an order came from,
// or nil. Re-checks the store's entitlement: a lapsed plan stops serving the
// page, and must stop firing its pixels from the order page too.
func (h *StorefrontHandler) orderPageTrackers(ctx context.Context, store *repository.Store, orderID uuid.UUID) map[string]string {
	if h.salesPages == nil {
		return nil
	}
	sp, err := h.salesPages.ForOrder(ctx, store.ID, orderID)
	if err != nil || sp.PageID == nil {
		return nil
	}
	if sp.TikTokPixelID == "" && sp.GA4MeasurementID == "" && sp.GTMContainerID == "" {
		return nil
	}
	if h.subs != nil {
		if plan, perr := h.subs.GetPlan(ctx, store.ID); perr == nil && plan != "pro" && plan != "bisnis" {
			return nil
		}
	}
	domain := ""
	if store.CustomDomain != nil && store.DomainStatus == "active" {
		domain = *store.CustomDomain
	}
	return map[string]string{
		"tiktok_pixel_id":    sp.TikTokPixelID,
		"ga4_measurement_id": sp.GA4MeasurementID,
		"gtm_container_id":   sp.GTMContainerID,
		"custom_domain":      domain,
	}
}
