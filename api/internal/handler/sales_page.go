package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/sellon/sellon/api/internal/audit"
	"github.com/sellon/sellon/api/internal/auth"
	"github.com/sellon/sellon/api/internal/pkg/response"
	"github.com/sellon/sellon/api/internal/repository"
)

// SalesPageHandler serves Halaman Jualan: one-page sales sites a seller
// builds from sections and points their ads at.
//
// Every plan may use it; a tier buys how MANY pages (sales_page_limit: Free
// 1, Pro 3, Bisnis unlimited). The quota counts pages oldest-first: a store
// that downgrades keeps serving its oldest N pages, and the rest stop being
// public and cannot be republished until it upgrades or deletes some.
type SalesPageHandler struct {
	pages  *repository.SalesPageRepo
	stores *repository.StoreRepo
	subs   *repository.SubscriptionRepo
	audit  *audit.Logger
	logger *slog.Logger
}

func NewSalesPageHandler(
	pages *repository.SalesPageRepo,
	stores *repository.StoreRepo,
	subs *repository.SubscriptionRepo,
	auditLog *audit.Logger,
	logger *slog.Logger,
) *SalesPageHandler {
	return &SalesPageHandler{
		pages: pages, stores: stores, subs: subs,
		audit: auditLog, logger: logger,
	}
}

// Limits on what a page may hold. Content is generous — a long page with a
// dozen sections of copy is a few tens of KB — but bounded, because it is
// served to every ad visitor.
const (
	maxSalesPageContentBytes = 256 * 1024
	maxSalesPageTitle        = 120
	maxSalesPageSEOTitle     = 120
	maxSalesPageSEODesc      = 300
	maxSalesPageURL          = 1000
)

var (
	salesPageSlugRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,58}[a-z0-9])?$`)

	// Tracker ids end up inside inline <script> tags on a public page, so
	// each is held to the exact shape its vendor issues — nothing that could
	// close a string or a tag gets through.
	tiktokPixelIDRe = regexp.MustCompile(`^[A-Z0-9]{15,30}$`)
	ga4IDRe         = regexp.MustCompile(`^G-[A-Z0-9]{4,15}$`)
	gtmIDRe         = regexp.MustCompile(`^GTM-[A-Z0-9]{4,12}$`)
)

func salesPageLimitForSub(sub *repository.Subscription) int {
	if sub == nil {
		return -1
	}
	return sub.SalesPageLimit
}

// slugify turns a title into a URL slug: lowercase ASCII letters and digits
// separated by single hyphens, at most 60 characters.
func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '.':
			if b.Len() > 0 && !dash {
				b.WriteByte('-')
				dash = true
			}
		}
		if b.Len() >= 60 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// safePageURL accepts the link forms a public page may render: empty, an
// absolute http(s) URL, an in-page anchor (#pesan), or a same-site path.
// Everything else — javascript:, data:, vbscript: — is refused.
func safePageURL(v string) bool {
	t := strings.ToLower(strings.TrimSpace(v))
	if t == "" {
		return true
	}
	if len(v) > maxSalesPageURL {
		return false
	}
	// Control characters and whitespace inside a scheme are how
	// "java\tscript:" slips past naive prefix checks.
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return strings.HasPrefix(t, "https://") ||
		strings.HasPrefix(t, "http://") ||
		strings.HasPrefix(t, "#") ||
		(strings.HasPrefix(t, "/") && !strings.HasPrefix(t, "//"))
}

// isURLKey reports whether a JSON key names a link or media URL.
func isURLKey(k string) bool {
	k = strings.ToLower(k)
	return k == "url" || k == "href" || strings.HasSuffix(k, "_url")
}

// checkContentURLs walks the content tree and returns the first unsafe URL
// value it finds. The renderer also filters, but a page is public and the
// editor is not the only client that can call this API.
func checkContentURLs(v any) (string, bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if s, ok := val.(string); ok && isURLKey(k) && !safePageURL(s) {
				return s, false
			}
			if bad, ok := checkContentURLs(val); !ok {
				return bad, false
			}
		}
	case []any:
		for _, val := range t {
			if bad, ok := checkContentURLs(val); !ok {
				return bad, false
			}
		}
	}
	return "", true
}

type salesPageReq struct {
	Slug             string          `json:"slug"`
	Title            string          `json:"title"`
	Content          json.RawMessage `json:"content"`
	SEOTitle         string          `json:"seo_title"`
	SEODescription   string          `json:"seo_description"`
	OGImageURL       string          `json:"og_image_url"`
	TikTokPixelID    string          `json:"tiktok_pixel_id"`
	GA4MeasurementID string          `json:"ga4_measurement_id"`
	GTMContainerID   string          `json:"gtm_container_id"`
}

// validate normalises the request in place and returns a buyer-facing
// (Indonesian) error message, or "" when it is acceptable.
func (req *salesPageReq) validate() string {
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		return "Judul halaman wajib diisi"
	}
	if len([]rune(req.Title)) > maxSalesPageTitle {
		return "Judul halaman maksimal 120 karakter"
	}
	req.Slug = strings.ToLower(strings.TrimSpace(req.Slug))
	if req.Slug == "" {
		req.Slug = slugify(req.Title)
	}
	if !salesPageSlugRe.MatchString(req.Slug) {
		return "Alamat halaman hanya boleh huruf kecil, angka, dan tanda hubung (maks 60 karakter)"
	}

	if len(req.Content) == 0 {
		req.Content = json.RawMessage(`{}`)
	}
	if len(req.Content) > maxSalesPageContentBytes {
		return "Isi halaman terlalu besar"
	}
	var tree any
	if err := json.Unmarshal(req.Content, &tree); err != nil {
		return "Isi halaman tidak valid"
	}
	if _, isObj := tree.(map[string]any); !isObj {
		return "Isi halaman tidak valid"
	}
	if bad, ok := checkContentURLs(tree); !ok {
		if len(bad) > 60 {
			bad = bad[:60] + "…"
		}
		return "Link tidak valid: " + bad + " — gunakan alamat yang diawali https://"
	}

	req.SEOTitle = strings.TrimSpace(req.SEOTitle)
	req.SEODescription = strings.TrimSpace(req.SEODescription)
	if len([]rune(req.SEOTitle)) > maxSalesPageSEOTitle {
		return "Judul SEO maksimal 120 karakter"
	}
	if len([]rune(req.SEODescription)) > maxSalesPageSEODesc {
		return "Deskripsi SEO maksimal 300 karakter"
	}
	req.OGImageURL = strings.TrimSpace(req.OGImageURL)
	if req.OGImageURL != "" && !strings.HasPrefix(strings.ToLower(req.OGImageURL), "https://") &&
		!strings.HasPrefix(strings.ToLower(req.OGImageURL), "http://") {
		return "Gambar share harus berupa alamat https://"
	}
	if !safePageURL(req.OGImageURL) {
		return "Gambar share tidak valid"
	}

	req.TikTokPixelID = strings.ToUpper(strings.TrimSpace(req.TikTokPixelID))
	req.GA4MeasurementID = strings.ToUpper(strings.TrimSpace(req.GA4MeasurementID))
	req.GTMContainerID = strings.ToUpper(strings.TrimSpace(req.GTMContainerID))
	if req.TikTokPixelID != "" && !tiktokPixelIDRe.MatchString(req.TikTokPixelID) {
		return "ID TikTok Pixel tidak valid (contoh: C4ABCDEFGHIJ1234567)"
	}
	if req.GA4MeasurementID != "" && !ga4IDRe.MatchString(req.GA4MeasurementID) {
		return "ID Google Analytics tidak valid (contoh: G-ABC123XYZ)"
	}
	if req.GTMContainerID != "" && !gtmIDRe.MatchString(req.GTMContainerID) {
		return "ID Google Tag Manager tidak valid (contoh: GTM-ABC1234)"
	}
	return ""
}

func (req *salesPageReq) input() repository.SalesPageInput {
	return repository.SalesPageInput{
		Slug:             req.Slug,
		Title:            req.Title,
		Content:          req.Content,
		SEOTitle:         req.SEOTitle,
		SEODescription:   req.SEODescription,
		OGImageURL:       req.OGImageURL,
		TikTokPixelID:    req.TikTokPixelID,
		GA4MeasurementID: req.GA4MeasurementID,
		GTMContainerID:   req.GTMContainerID,
	}
}

func salesPageDTO(p *repository.SalesPage, withContent bool) map[string]any {
	out := map[string]any{
		"id":                 p.ID.String(),
		"slug":               p.Slug,
		"title":              p.Title,
		"status":             p.Status,
		"seo_title":          p.SEOTitle,
		"seo_description":    p.SEODescription,
		"og_image_url":       p.OGImageURL,
		"tiktok_pixel_id":    p.TikTokPixelID,
		"ga4_measurement_id": p.GA4MeasurementID,
		"gtm_container_id":   p.GTMContainerID,
		"created_at":         p.CreatedAt.Format(time.RFC3339),
		"updated_at":         p.UpdatedAt.Format(time.RFC3339),
		"published_at":       nil,
	}
	if p.PublishedAt != nil {
		out["published_at"] = p.PublishedAt.Format(time.RFC3339)
	}
	if withContent {
		content := p.Content
		if len(content) == 0 {
			content = json.RawMessage(`{}`)
		}
		out["content"] = content
	}
	return out
}

func (h *SalesPageHandler) storeFor(r *http.Request) (*repository.Store, error) {
	uid, _ := auth.UserIDFromContext(r.Context())
	return h.stores.FindByOwnerID(r.Context(), uid)
}

// storeURLInfo is what the dashboard needs to show a page's public address:
// the platform path always works; the custom domain only once it is active.
func storeURLInfo(s *repository.Store) map[string]any {
	domain := ""
	if s.CustomDomain != nil && s.DomainStatus == "active" {
		domain = *s.CustomDomain
	}
	return map[string]any{
		"slug":          s.Slug,
		"custom_domain": domain,
		"meta_pixel_id": s.MetaPixelID,
		"meta_enabled":  s.MetaEnabled,
	}
}

// quotaReached answers whether the store may create another page, and with
// what limit. Fails open on a lookup error, like every other quota here: a
// DB blip must not block a paying seller.
func (h *SalesPageHandler) quotaReached(r *http.Request, storeID uuid.UUID) (bool, int, string) {
	sub, err := h.subs.GetOrCreate(r.Context(), storeID)
	if err != nil {
		return false, -1, ""
	}
	limit := salesPageLimitForSub(sub)
	if limit < 0 {
		return false, limit, sub.Plan
	}
	over, err := h.pages.HasAtLeast(r.Context(), storeID, limit)
	if err != nil {
		return false, limit, sub.Plan
	}
	return over, limit, sub.Plan
}

// upgradeTarget is the next tier that holds more pages than plan does.
func upgradeTarget(plan string) string {
	if plan == "pro" {
		return "bisnis"
	}
	return "pro"
}

func writeQuotaReached(w http.ResponseWriter, limit int, plan string) {
	to := upgradeTarget(plan)
	label := "Pro"
	if to == "bisnis" {
		label = "Bisnis"
	}
	response.JSON(w, http.StatusPaymentRequired, map[string]any{
		"code": "LIMIT_REACHED",
		"error": "Kuota Halaman Jualan paketmu (" + strconv.Itoa(limit) +
			" halaman) sudah terpakai. Upgrade ke " + label + " untuk lebih banyak halaman.",
		"limit":      limit,
		"upgrade_to": to,
	})
}

// pageLimit is the store's current page quota; -1 (unlimited) on a lookup
// error so a DB blip never takes a seller's live ad page down.
func (h *SalesPageHandler) pageLimit(r *http.Request, storeID uuid.UUID) int {
	sub, err := h.subs.GetOrCreate(r.Context(), storeID)
	if err != nil {
		return -1
	}
	return salesPageLimitForSub(sub)
}

// withinQuota reports whether a page is one of the store's oldest `limit`
// pages — the ones its current plan pays for.
func (h *SalesPageHandler) withinQuota(r *http.Request, storeID, pageID uuid.UUID) bool {
	limit := h.pageLimit(r, storeID)
	if limit < 0 {
		return true
	}
	ok, err := h.pages.WithinOldest(r.Context(), storeID, pageID, limit)
	if err != nil {
		return true
	}
	return ok
}

func (h *SalesPageHandler) parseID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return uuid.Nil, false
	}
	return id, true
}

// GET /api/v1/sales-pages
func (h *SalesPageHandler) List(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	rows, err := h.pages.ListByStore(r.Context(), store.ID)
	if err != nil {
		h.logger.Error("sales pages list", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	limit := h.pageLimit(r, store.ID)
	// Which pages the plan still covers: the oldest `limit` by creation.
	covered := map[uuid.UUID]bool{}
	if limit >= 0 {
		byAge := make([]repository.SalesPageSummary, len(rows))
		copy(byAge, rows)
		sort.SliceStable(byAge, func(i, j int) bool {
			if byAge[i].CreatedAt.Equal(byAge[j].CreatedAt) {
				return byAge[i].ID.String() < byAge[j].ID.String()
			}
			return byAge[i].CreatedAt.Before(byAge[j].CreatedAt)
		})
		for i := 0; i < limit && i < len(byAge); i++ {
			covered[byAge[i].ID] = true
		}
	}
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		d := salesPageDTO(&rows[i].SalesPage, false)
		d["over_quota"] = limit >= 0 && !covered[rows[i].ID]
		d["views_30d"] = rows[i].Views30d
		d["orders"] = rows[i].Orders
		d["paid_orders"] = rows[i].PaidOrders
		d["revenue_cents"] = rows[i].RevenueCents
		out = append(out, d)
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"pages": out,
		"limit": limit,
		"store": storeURLInfo(store),
	})
}

// GET /api/v1/sales-pages/{id}
func (h *SalesPageHandler) Get(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	p, err := h.pages.Get(r.Context(), id, store.ID)
	if errors.Is(err, repository.ErrSalesPageNotFound) {
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return
	}
	if err != nil {
		h.logger.Error("sales page get", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"page":  salesPageDTO(p, true),
		"store": storeURLInfo(store),
	})
}

// POST /api/v1/sales-pages — new draft page. The body carries the starting
// content (the editor builds templates client-side, where the section
// schema lives).
func (h *SalesPageHandler) Create(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	if over, limit, plan := h.quotaReached(r, store.ID); over {
		writeQuotaReached(w, limit, plan)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSalesPageContentBytes+64*1024)
	var req salesPageReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return
	}
	p, err := h.createWithFreeSlug(r, store.ID, req.input())
	if err != nil {
		h.logger.Error("sales page create", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action: "sales_page.created", EntityType: "sales_page",
		EntityID: p.ID.String(),
		Summary:  "Halaman Jualan dibuat: " + p.Title,
		Metadata: map[string]any{"slug": p.Slug},
	})
	response.JSON(w, http.StatusCreated, map[string]any{"page": salesPageDTO(p, true)})
}

// createWithFreeSlug inserts, appending -2, -3 … when the slug is taken. A
// new page's slug is derived from its title, and two campaigns for the same
// product routinely share a title, so a 409 there would just be friction.
func (h *SalesPageHandler) createWithFreeSlug(r *http.Request, storeID uuid.UUID, in repository.SalesPageInput) (*repository.SalesPage, error) {
	base := in.Slug
	for i := 1; i <= 20; i++ {
		if i > 1 {
			suffix := "-" + strconv.Itoa(i)
			stem := base
			if len(stem)+len(suffix) > 60 {
				stem = strings.TrimRight(stem[:60-len(suffix)], "-")
			}
			in.Slug = stem + suffix
		}
		p, err := h.pages.Create(r.Context(), storeID, in)
		if errors.Is(err, repository.ErrSalesPageSlugTaken) {
			continue
		}
		return p, err
	}
	return nil, errors.New("no free slug after 20 attempts")
}

// PUT /api/v1/sales-pages/{id}
func (h *SalesPageHandler) Update(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSalesPageContentBytes+64*1024)
	var req salesPageReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return
	}
	p, err := h.pages.Update(r.Context(), id, store.ID, req.input())
	switch {
	case errors.Is(err, repository.ErrSalesPageNotFound):
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return
	case errors.Is(err, repository.ErrSalesPageSlugTaken):
		response.Error(w, http.StatusConflict, "Alamat halaman \""+req.Slug+"\" sudah dipakai halaman lain")
		return
	case err != nil:
		h.logger.Error("sales page update", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"page": salesPageDTO(p, true)})
}

// POST /api/v1/sales-pages/{id}/publish and /unpublish
func (h *SalesPageHandler) Publish(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, "published")
}

func (h *SalesPageHandler) Unpublish(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, "draft")
}

func (h *SalesPageHandler) setStatus(w http.ResponseWriter, r *http.Request, status string) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	if status == "published" && !h.withinQuota(r, store.ID, id) {
		sub, _ := h.subs.GetOrCreate(r.Context(), store.ID)
		plan := ""
		if sub != nil {
			plan = sub.Plan
		}
		response.JSON(w, http.StatusPaymentRequired, map[string]any{
			"code": "LIMIT_REACHED",
			"error": "Halaman ini di luar kuota paketmu, jadi tidak bisa diterbitkan. " +
				"Hapus halaman lain atau upgrade paket.",
			"upgrade_to": upgradeTarget(plan),
		})
		return
	}
	p, err := h.pages.SetStatus(r.Context(), id, store.ID, status)
	if errors.Is(err, repository.ErrSalesPageNotFound) {
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return
	}
	if err != nil {
		h.logger.Error("sales page status", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	action, summary := "sales_page.published", "Halaman Jualan diterbitkan: "
	if status != "published" {
		action, summary = "sales_page.unpublished", "Halaman Jualan dijadikan draft: "
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action: action, EntityType: "sales_page", EntityID: p.ID.String(),
		Summary: summary + p.Title, Metadata: map[string]any{"slug": p.Slug},
	})
	response.JSON(w, http.StatusOK, map[string]any{"page": salesPageDTO(p, true)})
}

// POST /api/v1/sales-pages/{id}/duplicate — a draft copy, counted against
// the quota like any new page.
func (h *SalesPageHandler) Duplicate(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	src, err := h.pages.Get(r.Context(), id, store.ID)
	if errors.Is(err, repository.ErrSalesPageNotFound) {
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return
	}
	if err != nil {
		h.logger.Error("sales page duplicate load", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	if over, limit, plan := h.quotaReached(r, store.ID); over {
		writeQuotaReached(w, limit, plan)
		return
	}
	title := src.Title + " (salinan)"
	if len([]rune(title)) > maxSalesPageTitle {
		title = string([]rune(title)[:maxSalesPageTitle])
	}
	slug := src.Slug
	if len(slug) > 52 {
		slug = strings.TrimRight(slug[:52], "-")
	}
	p, err := h.createWithFreeSlug(r, store.ID, repository.SalesPageInput{
		Slug:             slug + "-salinan",
		Title:            title,
		Content:          src.Content,
		SEOTitle:         src.SEOTitle,
		SEODescription:   src.SEODescription,
		OGImageURL:       src.OGImageURL,
		TikTokPixelID:    src.TikTokPixelID,
		GA4MeasurementID: src.GA4MeasurementID,
		GTMContainerID:   src.GTMContainerID,
	})
	if err != nil {
		h.logger.Error("sales page duplicate", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action: "sales_page.duplicated", EntityType: "sales_page", EntityID: p.ID.String(),
		Summary:  "Halaman Jualan diduplikat dari " + src.Title,
		Metadata: map[string]any{"source_id": src.ID.String(), "slug": p.Slug},
	})
	response.JSON(w, http.StatusCreated, map[string]any{"page": salesPageDTO(p, true)})
}

// DELETE /api/v1/sales-pages/{id}
func (h *SalesPageHandler) Delete(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	// Read first so the audit entry can name what was removed.
	p, err := h.pages.Get(r.Context(), id, store.ID)
	if errors.Is(err, repository.ErrSalesPageNotFound) {
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	if err := h.pages.Delete(r.Context(), id, store.ID); err != nil {
		if errors.Is(err, repository.ErrSalesPageNotFound) {
			response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
			return
		}
		h.logger.Error("sales page delete", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action: "sales_page.deleted", EntityType: "sales_page", EntityID: id.String(),
		Summary:  "Halaman Jualan dihapus: " + p.Title,
		Metadata: map[string]any{"slug": p.Slug},
	})
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/v1/sales-pages/{id}/stats?days=30
func (h *SalesPageHandler) Stats(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	if _, err := h.pages.Get(r.Context(), id, store.ID); err != nil {
		if errors.Is(err, repository.ErrSalesPageNotFound) {
			response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
			return
		}
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	days := 30
	switch r.URL.Query().Get("days") {
	case "7":
		days = 7
	case "90":
		days = 90
	}
	series, sources, err := h.pages.Stats(r.Context(), id, store.ID, days)
	if err != nil {
		h.logger.Error("sales page stats", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	type dayDTO struct {
		Day            string `json:"day"`
		Views          int    `json:"views"`
		CTAClicks      int    `json:"cta_clicks"`
		CheckoutStarts int    `json:"checkout_starts"`
		Orders         int    `json:"orders"`
		PaidOrders     int    `json:"paid_orders"`
		RevenueCents   int64  `json:"revenue_cents"`
	}
	type srcDTO struct {
		Source       string `json:"source"`
		Campaign     string `json:"campaign"`
		Orders       int    `json:"orders"`
		PaidOrders   int    `json:"paid_orders"`
		RevenueCents int64  `json:"revenue_cents"`
	}
	var totals dayDTO
	outDays := make([]dayDTO, 0, len(series))
	for _, d := range series {
		row := dayDTO{
			Day: d.Day.Format("2006-01-02"), Views: d.Views, CTAClicks: d.CTAClicks,
			CheckoutStarts: d.CheckoutStarts, Orders: d.Orders,
			PaidOrders: d.PaidOrders, RevenueCents: d.RevenueCents,
		}
		totals.Views += row.Views
		totals.CTAClicks += row.CTAClicks
		totals.CheckoutStarts += row.CheckoutStarts
		totals.Orders += row.Orders
		totals.PaidOrders += row.PaidOrders
		totals.RevenueCents += row.RevenueCents
		outDays = append(outDays, row)
	}
	outSrc := make([]srcDTO, 0, len(sources))
	for _, s := range sources {
		outSrc = append(outSrc, srcDTO(s))
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"days":    days,
		"series":  outDays,
		"totals":  totals,
		"sources": outSrc,
	})
}

// ── Public ──────────────────────────────────────────────────────────────

// publicPage resolves {slug}/{pageSlug} to a live page, or writes a 404.
func (h *SalesPageHandler) publicPage(w http.ResponseWriter, r *http.Request) (*repository.Store, *repository.SalesPage, bool) {
	store, err := h.stores.FindBySlug(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return nil, nil, false
	}
	pageSlug := strings.ToLower(chi.URLParam(r, "pageSlug"))
	if !salesPageSlugRe.MatchString(pageSlug) {
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return nil, nil, false
	}
	p, err := h.pages.FindPublished(r.Context(), store.ID, pageSlug)
	if err != nil {
		if !errors.Is(err, repository.ErrSalesPageNotFound) {
			h.logger.Error("sales page public", "err", err)
		}
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return nil, nil, false
	}
	// A page beyond what the current plan covers (after a downgrade) is
	// not served, so the quota cannot be dodged by creating pages on a
	// higher tier and dropping back.
	if !h.withinQuota(r, store.ID, p.ID) {
		response.Error(w, http.StatusNotFound, "halaman tidak ditemukan")
		return nil, nil, false
	}
	return store, p, true
}

// GET /api/v1/storefront/{slug}/pages/{pageSlug}
//
// Only what the public renderer needs: the content and the page's own
// trackers. Store, payment and product data come from the storefront
// endpoint the page already fetches for its order form.
func (h *SalesPageHandler) PublicGet(w http.ResponseWriter, r *http.Request) {
	store, p, ok := h.publicPage(w, r)
	if !ok {
		return
	}
	content := p.Content
	if len(content) == 0 {
		content = json.RawMessage(`{}`)
	}
	domain := ""
	if store.CustomDomain != nil && store.DomainStatus == "active" {
		domain = *store.CustomDomain
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"page": map[string]any{
			"id":                 p.ID.String(),
			"slug":               p.Slug,
			"title":              p.Title,
			"content":            content,
			"seo_title":          p.SEOTitle,
			"seo_description":    p.SEODescription,
			"og_image_url":       p.OGImageURL,
			"tiktok_pixel_id":    p.TikTokPixelID,
			"ga4_measurement_id": p.GA4MeasurementID,
			"gtm_container_id":   p.GTMContainerID,
			"updated_at":         p.UpdatedAt.Format(time.RFC3339),
		},
		// The renderer mounts GTM only when it is serving this exact host —
		// see the note on GTM in web/src/lib/sales-page.ts.
		"custom_domain": domain,
	})
}

// POST /api/v1/storefront/{slug}/pages/{pageSlug}/events {"type": "view"}
//
// Funnel counters. Anonymous and rate-limited per IP; the client sends one
// view per browser session, so a reload does not inflate the count.
func (h *SalesPageHandler) PublicEvent(w http.ResponseWriter, r *http.Request) {
	_, p, ok := h.publicPage(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	var req struct {
		Type string `json:"type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	ev := repository.SalesPageEvent(req.Type)
	switch ev {
	case repository.SalesPageEventView, repository.SalesPageEventCTAClick, repository.SalesPageEventCheckoutStart:
	default:
		response.Error(w, http.StatusBadRequest, "event tidak dikenal")
		return
	}
	if err := h.pages.RecordEvent(r.Context(), p.ID, ev); err != nil {
		h.logger.Warn("sales page event", "err", err, "page", p.ID)
	}
	w.WriteHeader(http.StatusNoContent)
}
