package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/sellon/sellon/api/internal/audit"
	"github.com/sellon/sellon/api/internal/auth"
	"github.com/sellon/sellon/api/internal/pkg/response"
	"github.com/sellon/sellon/api/internal/repository"
)

type StoreHandler struct {
	stores *repository.StoreRepo
	subs   *repository.SubscriptionRepo
	audit  *audit.Logger
	logger *slog.Logger
}

func NewStoreHandler(stores *repository.StoreRepo, subs *repository.SubscriptionRepo, audit *audit.Logger, logger *slog.Logger) *StoreHandler {
	return &StoreHandler{stores: stores, subs: subs, audit: audit, logger: logger}
}

type storeDTO struct {
	ID                         string          `json:"id"`
	Slug                       string          `json:"slug"`
	Name                       string          `json:"name"`
	Description                string          `json:"description"`
	LogoURL                    string          `json:"logo_url"`
	BannerURL                  string          `json:"banner_url"`
	Tagline                    string          `json:"tagline"`
	Category                   string          `json:"category"`
	City                       string          `json:"city"`
	WhatsAppNumber             string          `json:"whatsapp_number"`
	NotificationWhatsAppNumber string          `json:"notification_whatsapp_number"`
	Instagram                  string          `json:"instagram"`
	TikTok                     string          `json:"tiktok"`
	Threads                    string          `json:"threads"`
	X                          string          `json:"x"`
	OpenHours                  json.RawMessage `json:"open_hours"`
	IsOpen                     bool            `json:"is_open"`
	ShippingOriginCity         string          `json:"shipping_origin_city"`
	ShippingOriginCityID       string          `json:"shipping_origin_city_id"`
	ShippingOriginCityName     string          `json:"shipping_origin_city_name"`
	EnabledCouriers            []string        `json:"enabled_couriers"`
	FreeShippingThresholdCents int64           `json:"free_shipping_threshold_cents"`
	ThemeHue                   int             `json:"theme_hue"`
	ProductLayout              string          `json:"product_layout"`
	ShowHoursPublic            bool            `json:"show_hours_public"`
	ShowSocialPublic           bool            `json:"show_social_public"`
	FooterText                 string          `json:"footer_text"`
	SegmentVipThreshold        int             `json:"segment_vip_threshold"`
	SegmentLoyalThreshold      int             `json:"segment_loyal_threshold"`
	SegmentBaruName            string          `json:"segment_baru_name"`
	SegmentRegulerName         string          `json:"segment_reguler_name"`
	SegmentLoyalName           string          `json:"segment_loyal_name"`
	SegmentVipName             string          `json:"segment_vip_name"`
	CustomDomain               *string         `json:"custom_domain"`
	DomainStatus               string          `json:"domain_status"`
	DomainVerifiedAt           *string         `json:"domain_verified_at"`
	// Ownership proof the seller must publish at
	// _sellon-verify.<custom_domain> before Verify will flip the domain
	// active. Empty when no domain is set. toStoreDTO is only reachable
	// from owner-authenticated endpoints, so this never leaks to a store
	// that doesn't own the domain.
	DomainVerifyTXTName  string          `json:"domain_verify_txt_name,omitempty"`
	DomainVerifyTXTValue string          `json:"domain_verify_txt_value,omitempty"`
	LayoutConfig         json.RawMessage `json:"layout_config,omitempty"`
	CheckoutConfig       json.RawMessage `json:"checkout_config,omitempty"`
	DeliverySchedule     json.RawMessage `json:"delivery_schedule,omitempty"`
	TaxEnabled           bool            `json:"tax_enabled"`
	TaxBps               int             `json:"tax_bps"`
	TaxInclusive         bool            `json:"tax_inclusive"`
	TaxLabel             string          `json:"tax_label"`
	OfflineEnabled       bool            `json:"offline_enabled"`
	CapPOS               bool            `json:"cap_pos"`
	CapReseller          bool            `json:"cap_reseller"`
	CapDigital           bool            `json:"cap_digital"`
	CapMaterials         bool            `json:"cap_materials"`
	SellerTypes          string          `json:"seller_types"`
	ProfilingCompletedAt *string         `json:"profiling_completed_at"`
}

func toStoreDTO(s *repository.Store) storeDTO {
	openHours := json.RawMessage(s.OpenHours)
	if len(openHours) == 0 {
		openHours = json.RawMessage("{}")
	}
	couriers := s.EnabledCouriers
	if couriers == nil {
		couriers = []string{}
	}
	var txtName, txtValue string
	if s.CustomDomain != nil && *s.CustomDomain != "" {
		txtName = domainVerifyPrefix + *s.CustomDomain
		txtValue = domainVerifyToken(s.ID, *s.CustomDomain)
	}
	return storeDTO{
		ID: s.ID.String(), Slug: s.Slug, Name: s.Name, Description: s.Description,
		LogoURL: s.LogoURL, BannerURL: s.BannerURL, Tagline: s.Tagline,
		Category: s.Category, City: s.City,
		WhatsAppNumber:             s.WhatsAppNumber,
		NotificationWhatsAppNumber: s.NotificationWhatsAppNumber,
		Instagram:                  s.Instagram, TikTok: s.TikTok,
		Threads: s.Threads, X: s.X,
		OpenHours: openHours, IsOpen: s.IsOpen,
		ShippingOriginCity:         s.ShippingOriginCity,
		ShippingOriginCityID:       s.ShippingOriginCityID,
		ShippingOriginCityName:     s.ShippingOriginCityName,
		EnabledCouriers:            couriers,
		FreeShippingThresholdCents: s.FreeShippingThresholdCents,
		ThemeHue:                   s.ThemeHue,
		ProductLayout:              s.ProductLayout,
		ShowHoursPublic:            s.ShowHoursPublic,
		ShowSocialPublic:           s.ShowSocialPublic,
		FooterText:                 s.FooterText,
		SegmentVipThreshold:        s.SegmentVipThreshold,
		SegmentLoyalThreshold:      s.SegmentLoyalThreshold,
		SegmentBaruName:            s.SegmentBaruName,
		SegmentRegulerName:         s.SegmentRegulerName,
		SegmentLoyalName:           s.SegmentLoyalName,
		SegmentVipName:             s.SegmentVipName,
		CustomDomain:               s.CustomDomain,
		DomainStatus:               s.DomainStatus,
		DomainVerifiedAt:           formatTimePtr(s.DomainVerifiedAt),
		DomainVerifyTXTName:        txtName,
		DomainVerifyTXTValue:       txtValue,
		LayoutConfig:               json.RawMessage(s.LayoutConfig),
		CheckoutConfig:             json.RawMessage(s.CheckoutConfig),
		DeliverySchedule:           json.RawMessage(s.DeliverySchedule),
		TaxEnabled:                 s.TaxEnabled,
		TaxBps:                     s.TaxBps,
		TaxInclusive:               s.TaxInclusive,
		TaxLabel:                   s.TaxLabel,
		OfflineEnabled:             s.OfflineEnabled,
		CapPOS:                     s.CapPOS,
		CapReseller:                s.CapReseller,
		CapDigital:                 s.CapDigital,
		CapMaterials:               s.CapMaterials,
		SellerTypes:                s.SellerTypes,
		ProfilingCompletedAt:       formatTimePtr(s.ProfilingCompletedAt),
	}
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.Format(time.RFC3339)
	return &v
}

type checkoutFieldReq struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Step        string   `json:"step"`
	Required    bool     `json:"required"`
	Placeholder string   `json:"placeholder"`
	Options     []string `json:"options"`
}

var checkoutFieldTypes = map[string]bool{
	"text": true, "textarea": true, "select": true,
	"number": true, "date": true, "checkbox": true,
}

func slugifyKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

// PUT /api/v1/store/checkout-config — set the seller's custom checkout fields.
func (h *StoreHandler) UpdateCheckoutConfig(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	store, err := h.stores.FindByOwnerID(r.Context(), uid)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	var req struct {
		EmailMode string             `json:"email_mode"`
		Fields    []checkoutFieldReq `json:"fields"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}

	emailMode := req.EmailMode
	if emailMode != "optional" && emailMode != "required" && emailMode != "hidden" {
		emailMode = "optional"
	}

	out := make([]map[string]any, 0, len(req.Fields))
	seen := map[string]bool{}
	for i, f := range req.Fields {
		label := strings.TrimSpace(f.Label)
		if label == "" {
			continue // a field without a label is meaningless
		}
		ft := strings.ToLower(strings.TrimSpace(f.Type))
		if !checkoutFieldTypes[ft] {
			ft = "text"
		}
		step := strings.ToLower(strings.TrimSpace(f.Step))
		if step != "identity" && step != "shipping" {
			step = "identity"
		}
		key := slugifyKey(f.Key)
		if key == "" {
			key = slugifyKey(label)
		}
		if key == "" {
			key = "field"
		}
		// Ensure key uniqueness.
		base := key
		for n := 2; seen[key]; n++ {
			key = fmt.Sprintf("%s_%d", base, n)
		}
		seen[key] = true

		opts := []string{}
		if ft == "select" {
			for _, o := range f.Options {
				if t := strings.TrimSpace(o); t != "" {
					opts = append(opts, t)
				}
			}
		}
		out = append(out, map[string]any{
			"key":         key,
			"label":       label,
			"type":        ft,
			"step":        step,
			"required":    f.Required,
			"placeholder": strings.TrimSpace(f.Placeholder),
			"options":     opts,
			"sort_order":  i,
		})
	}

	cfg, _ := json.Marshal(map[string]any{"email_mode": emailMode, "fields": out})
	if err := h.stores.UpdateCheckoutConfig(r.Context(), store.ID, cfg); err != nil {
		h.logger.Error("update checkout config", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	updated, _ := h.stores.FindByOwnerID(r.Context(), uid)
	response.JSON(w, http.StatusOK, map[string]any{"store": toStoreDTO(updated)})
}

// GET /api/v1/store
func (h *StoreHandler) Get(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	store, err := h.stores.FindByOwnerID(r.Context(), uid)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.JSON(w, http.StatusOK, map[string]any{"store": nil})
		return
	}
	if err != nil {
		h.logger.Error("get store", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"store": toStoreDTO(store)})
}

type createStoreReq struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Category string `json:"category"`
	City     string `json:"city"`
}

// POST /api/v1/store — first-time setup
func (h *StoreHandler) Create(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())

	if existing, err := h.stores.FindByOwnerID(r.Context(), uid); err == nil && existing != nil {
		response.Error(w, http.StatusConflict, "store already exists")
		return
	}

	var req createStoreReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Slug = sanitizeSlug(req.Slug)
	if req.Name == "" || req.Slug == "" {
		response.Error(w, http.StatusBadRequest, "nama dan slug wajib")
		return
	}

	store, err := h.stores.Create(r.Context(), repository.CreateStoreInput{
		OwnerID: uid, Slug: req.Slug, Name: req.Name,
		Category: req.Category, City: req.City,
	})
	if err != nil {
		h.logger.Error("create store", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal membuat toko (slug mungkin sudah dipakai)")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "store.created",
		EntityType: "store",
		EntityID:   store.ID.String(),
		Summary:    "Toko " + store.Name + " dibuat",
		Metadata: map[string]any{
			"name":     store.Name,
			"slug":     store.Slug,
			"category": store.Category,
			"city":     store.City,
		},
	})
	response.JSON(w, http.StatusCreated, map[string]any{"store": toStoreDTO(store)})
}

type updateStoreReq struct {
	Name                       string `json:"name"`
	Description                string `json:"description"`
	LogoURL                    string `json:"logo_url"`
	BannerURL                  string `json:"banner_url"`
	Tagline                    string `json:"tagline"`
	Category                   string `json:"category"`
	City                       string `json:"city"`
	WhatsAppNumber             string `json:"whatsapp_number"`
	NotificationWhatsAppNumber string `json:"notification_whatsapp_number"`
	Instagram                  string `json:"instagram"`
	TikTok                     string `json:"tiktok"`
	// Pointers: other screens (WhatsApp settings, onboarding) PUT this same
	// endpoint without these fields, and must not wipe them. nil = keep.
	Threads   *string         `json:"threads"`
	X         *string         `json:"x"`
	OpenHours json.RawMessage `json:"open_hours"`
	IsOpen    bool            `json:"is_open"`
}

// PUT /api/v1/store
func (h *StoreHandler) Update(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	existing, err := h.stores.FindByOwnerID(r.Context(), uid)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko belum dibuat")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	var req updateStoreReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}

	var openHours []byte
	if len(req.OpenHours) > 0 {
		openHours = []byte(req.OpenHours)
	}
	threads, x := existing.Threads, existing.X
	if req.Threads != nil {
		v, ok := normalizeSocialHandle(*req.Threads, threadsHandleRe, "threads.net/", "threads.com/")
		if !ok {
			response.Error(w, http.StatusBadRequest, "Username Threads tidak valid (huruf, angka, titik, garis bawah; maks 30)")
			return
		}
		threads = v
	}
	if req.X != nil {
		v, ok := normalizeSocialHandle(*req.X, xHandleRe, "x.com/", "twitter.com/")
		if !ok {
			response.Error(w, http.StatusBadRequest, "Username X tidak valid (huruf, angka, garis bawah; maks 15)")
			return
		}
		x = v
	}
	store, err := h.stores.Update(r.Context(), existing.ID, repository.UpdateStoreInput{
		Name: strings.TrimSpace(req.Name), Description: req.Description, LogoURL: req.LogoURL,
		BannerURL: req.BannerURL, Tagline: strings.TrimSpace(req.Tagline),
		Category: req.Category, City: req.City,
		WhatsAppNumber:             strings.TrimSpace(req.WhatsAppNumber),
		NotificationWhatsAppNumber: strings.TrimSpace(req.NotificationWhatsAppNumber),
		Instagram:                  req.Instagram,
		TikTok:                     req.TikTok,
		Threads:                    threads,
		X:                          x,
		OpenHoursJSON:              openHours,
		IsOpen:                     req.IsOpen,
	})
	if err != nil {
		h.logger.Error("update store", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal update toko")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "store.updated",
		EntityType: "store",
		EntityID:   store.ID.String(),
		Summary:    "Update profil toko",
		Metadata: map[string]any{
			"is_open":  store.IsOpen,
			"category": store.Category,
			"city":     store.City,
		},
	})
	response.JSON(w, http.StatusOK, map[string]any{"store": toStoreDTO(store)})
}

type updateStorefrontReq struct {
	LogoURL          string          `json:"logo_url"`
	BannerURL        string          `json:"banner_url"`
	Tagline          string          `json:"tagline"`
	ThemeHue         int             `json:"theme_hue"`
	ProductLayout    string          `json:"product_layout"`
	ShowHoursPublic  bool            `json:"show_hours_public"`
	ShowSocialPublic bool            `json:"show_social_public"`
	FooterText       string          `json:"footer_text"`
	LayoutConfig     json.RawMessage `json:"layout_config,omitempty"`
}

// PUT /api/v1/store/storefront — narrow updater for the Storefront page.
func (h *StoreHandler) UpdateStorefront(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	existing, err := h.stores.FindByOwnerID(r.Context(), uid)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko belum dibuat")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	var req updateStorefrontReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	// Theme color + product layout adalah Pro/Bisnis feature. Free
	// sellers keep whatever value is already on the row (don't reset
	// to default — preserves choice yang dipakai sebelum downgrade).
	// Frontend gates the picker; this is the server defense.
	themeHue := req.ThemeHue
	productLayout := req.ProductLayout
	if h.subs != nil {
		if sub, err := h.subs.GetOrCreate(r.Context(), existing.ID); err == nil &&
			sub != nil && sub.Plan != "pro" && sub.Plan != "bisnis" {
			themeHue = existing.ThemeHue
			productLayout = existing.ProductLayout
		}
	}
	store, err := h.stores.UpdateStorefront(r.Context(), existing.ID, repository.UpdateStorefrontInput{
		LogoURL:          req.LogoURL,
		BannerURL:        req.BannerURL,
		Tagline:          strings.TrimSpace(req.Tagline),
		ThemeHue:         themeHue,
		ProductLayout:    productLayout,
		ShowHoursPublic:  req.ShowHoursPublic,
		ShowSocialPublic: req.ShowSocialPublic,
		FooterText:       strings.TrimSpace(req.FooterText),
		LayoutConfigJSON: []byte(req.LayoutConfig),
	})
	if err != nil {
		h.logger.Error("update storefront", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal simpan")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "store.storefront_updated",
		EntityType: "store",
		EntityID:   store.ID.String(),
		Summary:    "Update tampilan storefront",
		Metadata: map[string]any{
			"theme_hue":   store.ThemeHue,
			"footer_text": store.FooterText,
		},
	})
	response.JSON(w, http.StatusOK, map[string]any{"store": toStoreDTO(store)})
}

type updateShippingReq struct {
	ShippingOriginCity         string   `json:"shipping_origin_city"`
	ShippingOriginCityID       string   `json:"shipping_origin_city_id"`
	ShippingOriginCityName     string   `json:"shipping_origin_city_name"`
	EnabledCouriers            []string `json:"enabled_couriers"`
	FreeShippingThresholdCents int64    `json:"free_shipping_threshold_cents"`
}

// PUT /api/v1/store/shipping — narrow updater for the Pengiriman page.
func (h *StoreHandler) UpdateShipping(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	existing, err := h.stores.FindByOwnerID(r.Context(), uid)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko belum dibuat")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	var req updateShippingReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.FreeShippingThresholdCents < 0 {
		response.Error(w, http.StatusBadRequest, "minimum belanja tidak boleh negatif")
		return
	}
	// Sanitize: drop empty / unknown courier codes. RajaOngkir starter
	// supports jne/tiki/pos; the built-in zone fallback supports six more
	// — accept the union.
	allowed := map[string]bool{
		"jne": true, "tiki": true, "pos": true,
		"jnt": true, "sicepat": true, "anteraja": true,
		"gosend": true, "grabexpress": true,
	}
	clean := make([]string, 0, len(req.EnabledCouriers))
	seen := map[string]bool{}
	for _, c := range req.EnabledCouriers {
		c = strings.ToLower(strings.TrimSpace(c))
		if !allowed[c] || seen[c] {
			continue
		}
		seen[c] = true
		clean = append(clean, c)
	}

	store, err := h.stores.UpdateShipping(r.Context(), existing.ID, repository.UpdateShippingInput{
		ShippingOriginCity:         strings.TrimSpace(req.ShippingOriginCity),
		ShippingOriginCityID:       strings.TrimSpace(req.ShippingOriginCityID),
		ShippingOriginCityName:     strings.TrimSpace(req.ShippingOriginCityName),
		EnabledCouriers:            clean,
		FreeShippingThresholdCents: req.FreeShippingThresholdCents,
	})
	if err != nil {
		h.logger.Error("update shipping", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal simpan")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "store.shipping_updated",
		EntityType: "store",
		EntityID:   store.ID.String(),
		Summary:    "Update setting pengiriman",
		Metadata: map[string]any{
			"origin_city":             store.ShippingOriginCityName,
			"enabled_couriers":        clean,
			"free_shipping_threshold": store.FreeShippingThresholdCents,
		},
	})
	response.JSON(w, http.StatusOK, map[string]any{"store": toStoreDTO(store)})
}

type updateOfflineReq struct {
	OfflineEnabled bool `json:"offline_enabled"`
}

// PUT /api/v1/store/offline — toggle offline-mode capability for the POS.
func (h *StoreHandler) UpdateOffline(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	existing, err := h.stores.FindByOwnerID(r.Context(), uid)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko belum dibuat")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	var req updateOfflineReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	store, err := h.stores.UpdateOffline(r.Context(), existing.ID, req.OfflineEnabled)
	if err != nil {
		h.logger.Error("update offline", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal simpan")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "store.offline_updated",
		EntityType: "store",
		EntityID:   store.ID.String(),
		Summary:    "Update setting mode offline",
		Metadata:   map[string]any{"offline_enabled": store.OfflineEnabled},
	})
	response.JSON(w, http.StatusOK, map[string]any{"store": toStoreDTO(store)})
}

type updateProfilingReq struct {
	CapPOS       bool   `json:"cap_pos"`
	CapReseller  bool   `json:"cap_reseller"`
	CapDigital   bool   `json:"cap_digital"`
	CapMaterials bool   `json:"cap_materials"`
	SellerTypes  string `json:"seller_types"`
}

// PUT /api/v1/store/profiling — set sidebar menu caps + seller types and mark
// profiling complete (clears the forced onboarding dialog).
func (h *StoreHandler) UpdateProfiling(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	existing, err := h.stores.FindByOwnerID(r.Context(), uid)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko belum dibuat")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	var req updateProfilingReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	store, err := h.stores.UpdateProfiling(r.Context(), existing.ID, repository.MenuCaps{
		POS: req.CapPOS, Reseller: req.CapReseller, Digital: req.CapDigital, Materials: req.CapMaterials,
	}, req.SellerTypes)
	if err != nil {
		h.logger.Error("update profiling", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal simpan")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "store.profiling_completed",
		EntityType: "store",
		EntityID:   store.ID.String(),
		Summary:    "Profiling toko selesai",
		Metadata: map[string]any{
			"cap_pos": store.CapPOS, "cap_reseller": store.CapReseller,
			"cap_digital": store.CapDigital, "cap_materials": store.CapMaterials,
			"seller_types": store.SellerTypes,
		},
	})
	response.JSON(w, http.StatusOK, map[string]any{"store": toStoreDTO(store)})
}

type updateMenuCapsReq struct {
	CapPOS       bool `json:"cap_pos"`
	CapReseller  bool `json:"cap_reseller"`
	CapDigital   bool `json:"cap_digital"`
	CapMaterials bool `json:"cap_materials"`
}

// PUT /api/v1/store/menu-caps — toggle sidebar menu visibility (settings page).
// Does NOT touch profiling_completed_at.
func (h *StoreHandler) UpdateMenuCaps(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	existing, err := h.stores.FindByOwnerID(r.Context(), uid)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko belum dibuat")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	var req updateMenuCapsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	store, err := h.stores.UpdateMenuCaps(r.Context(), existing.ID, repository.MenuCaps{
		POS: req.CapPOS, Reseller: req.CapReseller, Digital: req.CapDigital, Materials: req.CapMaterials,
	})
	if err != nil {
		h.logger.Error("update menu caps", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal simpan")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "store.menu_caps_updated",
		EntityType: "store",
		EntityID:   store.ID.String(),
		Summary:    "Update tampilan menu sidebar",
		Metadata: map[string]any{
			"cap_pos": store.CapPOS, "cap_reseller": store.CapReseller,
			"cap_digital": store.CapDigital, "cap_materials": store.CapMaterials,
		},
	})
	response.JSON(w, http.StatusOK, map[string]any{"store": toStoreDTO(store)})
}

type updateTaxReq struct {
	TaxEnabled   bool   `json:"tax_enabled"`
	TaxBps       int    `json:"tax_bps"`
	TaxInclusive bool   `json:"tax_inclusive"`
	TaxLabel     string `json:"tax_label"`
}

// PUT /api/v1/store/tax — narrow updater for the Pajak/PPN page.
func (h *StoreHandler) UpdateTax(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	existing, err := h.stores.FindByOwnerID(r.Context(), uid)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko belum dibuat")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	var req updateTaxReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	// Clamp rate to 0–100% (0–10000 bps).
	if req.TaxBps < 0 {
		req.TaxBps = 0
	}
	if req.TaxBps > 10000 {
		req.TaxBps = 10000
	}
	label := strings.TrimSpace(req.TaxLabel)
	if label == "" {
		label = "PPN"
	}
	store, err := h.stores.UpdateTax(r.Context(), existing.ID, repository.UpdateTaxInput{
		Enabled:   req.TaxEnabled,
		Bps:       req.TaxBps,
		Inclusive: req.TaxInclusive,
		Label:     label,
	})
	if err != nil {
		h.logger.Error("update tax", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal simpan")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "store.tax_updated",
		EntityType: "store",
		EntityID:   store.ID.String(),
		Summary:    "Update setting pajak/PPN",
		Metadata: map[string]any{
			"tax_enabled":   store.TaxEnabled,
			"tax_bps":       store.TaxBps,
			"tax_inclusive": store.TaxInclusive,
		},
	})
	response.JSON(w, http.StatusOK, map[string]any{"store": toStoreDTO(store)})
}

var slugRe = regexp.MustCompile(`[^a-z0-9-]+`)

func sanitizeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	s = slugRe.ReplaceAllString(s, "")
	s = strings.Trim(s, "-")
	if len(s) > 60 {
		s = s[:60]
	}
	return s
}

var (
	threadsHandleRe = regexp.MustCompile(`^[A-Za-z0-9._]{1,30}$`)
	xHandleRe       = regexp.MustCompile(`^[A-Za-z0-9_]{1,15}$`)
)

// normalizeSocialHandle turns what a seller types — "@toko", "toko", or a
// pasted profile link — into "@toko". Empty stays empty (field cleared).
// The handle ends up in a public link, so it is held to the platform's own
// username alphabet rather than passed through.
func normalizeSocialHandle(raw string, re *regexp.Regexp, hosts ...string) (string, bool) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", true
	}
	for _, pfx := range []string{"https://", "http://", "www."} {
		if strings.HasPrefix(strings.ToLower(v), pfx) {
			v = v[len(pfx):]
		}
	}
	fromHost := false
	for _, h := range hosts {
		if strings.HasPrefix(strings.ToLower(v), h) {
			v = v[len(h):]
			fromHost = true
			break
		}
	}
	// A link to some other site is not a handle on this platform.
	if !fromHost && strings.Contains(v, "/") {
		return "", false
	}
	if i := strings.IndexAny(v, "/?#"); i >= 0 {
		v = v[:i]
	}
	v = strings.TrimPrefix(v, "@")
	if !re.MatchString(v) {
		return "", false
	}
	return "@" + v, true
}
