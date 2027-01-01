package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/sellon/sellon/api/internal/audit"
	"github.com/sellon/sellon/api/internal/auth"
	"github.com/sellon/sellon/api/internal/domain/feature"
	"github.com/sellon/sellon/api/internal/email"
	"github.com/sellon/sellon/api/internal/events"
	"github.com/sellon/sellon/api/internal/notify"
	"github.com/sellon/sellon/api/internal/payments"
	"github.com/sellon/sellon/api/internal/pkg/response"
	"github.com/sellon/sellon/api/internal/repository"
	"github.com/sellon/sellon/api/internal/shipping"
	"github.com/sellon/sellon/api/internal/shipping/rajaongkir"
	"github.com/sellon/sellon/api/internal/storage"
)

type StorefrontHandler struct {
	stores      *repository.StoreRepo
	products    *repository.ProductRepo
	variants    *repository.VariantRepo
	orders      *repository.OrderRepo
	banks       *repository.BankAccountRepo
	categories  *repository.CategoryRepo
	promos      *repository.PromoRepo
	gateways    *repository.PaymentRepo
	encryptor   *auth.AESEncryptor
	midtrans    *payments.MidtransClient
	subs        *repository.SubscriptionRepo
	plans       *repository.PlanRepo
	users       *repository.UserRepo
	waTemplates *repository.WATemplateRepo
	modifiers   *repository.ModifierRepo
	tables      *repository.TableRepo
	shipRates   *repository.ShippingRateRepo
	broker      *events.Broker
	rajaongkir  *rajaongkir.Client
	mailer      *email.Mailer
	twilio      *notify.Twilio
	storage     storage.Client
	auditLog    *audit.Logger
	webOrigin   string
	// orderExpiryHours mirrors cfg.OrderExpiryHours so the buyer order page can
	// show an accurate "bayar sebelum …" deadline. 0 = expiry disabled.
	orderExpiryHours int
	logger           *slog.Logger
	// salesPages attributes checkout orders to a Halaman Jualan; set via
	// WithSalesPages.
	salesPages *repository.SalesPageRepo
	// shippingKey signs quoted courier prices; set via WithShippingKey.
	shippingKey []byte
}

// WithShippingKey enables signed courier quotes. Without a key no courier
// price can be verified, so orders naming a courier are refused.
func (h *StorefrontHandler) WithShippingKey(secret string) { h.shippingKey = []byte(secret) }

func NewStorefrontHandler(
	s *repository.StoreRepo, p *repository.ProductRepo, v *repository.VariantRepo,
	o *repository.OrderRepo, b *repository.BankAccountRepo, c *repository.CategoryRepo,
	pr *repository.PromoRepo, gw *repository.PaymentRepo,
	enc *auth.AESEncryptor, mt *payments.MidtransClient,
	subs *repository.SubscriptionRepo,
	plans *repository.PlanRepo,
	users *repository.UserRepo,
	waTemplates *repository.WATemplateRepo,
	modifiers *repository.ModifierRepo,
	tables *repository.TableRepo,
	shipRates *repository.ShippingRateRepo,
	broker *events.Broker,
	rk *rajaongkir.Client,
	mailer *email.Mailer,
	twilio *notify.Twilio,
	storageCli storage.Client,
	auditLog *audit.Logger,
	webOrigin string,
	orderExpiryHours int,
	logger *slog.Logger,
) *StorefrontHandler {
	return &StorefrontHandler{
		stores: s, products: p, variants: v, orders: o, banks: b,
		categories: c, promos: pr, gateways: gw,
		encryptor: enc, midtrans: mt, subs: subs,
		plans:       plans,
		users:       users,
		waTemplates: waTemplates,
		modifiers:   modifiers,
		tables:      tables,
		shipRates:   shipRates,
		broker:      broker, rajaongkir: rk,
		mailer: mailer, twilio: twilio,
		storage:  storageCli,
		auditLog: auditLog, webOrigin: webOrigin,
		orderExpiryHours: orderExpiryHours,
		logger:           logger,
	}
}

// publicPaymentDTO summarizes what the buyer can pay with — used by the
// checkout form to render only the methods the seller has actually
// configured in Pengaturan → Pembayaran.
type publicPaymentDTO struct {
	HasMidtrans     bool     `json:"has_midtrans"`
	MidtransMethods []string `json:"midtrans_methods"` // qris, bank_transfer, gopay, etc.
	HasManualBank   bool     `json:"has_manual_bank"`
	HasQrisStatic   bool     `json:"has_qris_static"`
	BankCount       int      `json:"bank_count"`
}

// publicShippingDTO summarizes courier whitelist + free-ongkir threshold
// so the checkout form can hint these to the buyer.
type publicShippingDTO struct {
	EnabledCouriers            []string `json:"enabled_couriers"`
	FreeShippingThresholdCents int64    `json:"free_shipping_threshold_cents"`
}

func (h *StorefrontHandler) buildPaymentDTO(ctx context.Context, storeID uuid.UUID) publicPaymentDTO {
	out := publicPaymentDTO{}
	if gw, err := h.gateways.Get(ctx, storeID, "midtrans"); err == nil && gw != nil {
		out.HasMidtrans = len(gw.ServerKeyProdEncrypted) > 0
		out.MidtransMethods = append(out.MidtransMethods, gw.EnabledMethods...)
	}
	banks, _ := h.banks.ListByStore(ctx, storeID)
	for _, b := range banks {
		if b.AccountNo != "" || b.BankName != "" {
			out.HasManualBank = true
			out.BankCount++
		}
		if b.QRISURL != "" {
			out.HasQrisStatic = true
		}
	}
	if out.MidtransMethods == nil {
		out.MidtransMethods = []string{}
	}
	return out
}

func (h *StorefrontHandler) buildShippingDTO(s *repository.Store) publicShippingDTO {
	couriers := s.EnabledCouriers
	if couriers == nil {
		couriers = []string{}
	}
	return publicShippingDTO{
		EnabledCouriers:            couriers,
		FreeShippingThresholdCents: s.FreeShippingThresholdCents,
	}
}

type publicStoreDTO struct {
	ID               string          `json:"id"`
	Slug             string          `json:"slug"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	LogoURL          string          `json:"logo_url"`
	BannerURL        string          `json:"banner_url"`
	Tagline          string          `json:"tagline"`
	Category         string          `json:"category"`
	City             string          `json:"city"`
	WhatsAppNumber   string          `json:"whatsapp_number"`
	Instagram        string          `json:"instagram"`
	TikTok           string          `json:"tiktok"`
	Threads          string          `json:"threads"`
	X                string          `json:"x"`
	OpenHours        json.RawMessage `json:"open_hours"`
	IsOpen           bool            `json:"is_open"`
	ThemeHue         int             `json:"theme_hue"`
	ProductLayout    string          `json:"product_layout"`
	ShowHoursPublic  bool            `json:"show_hours_public"`
	ShowSocialPublic bool            `json:"show_social_public"`
	FooterText       string          `json:"footer_text"`
	// AcceptingOrders is the buyer-facing "can I order?" gate. False when
	// the seller has the store toggled closed OR has hit the monthly order
	// quota for their tier. Reason carries a stable token the UI keys on:
	// "store_closed" | "order_limit" | "" (when accepting).
	AcceptingOrders       bool            `json:"accepting_orders"`
	AcceptingOrdersReason string          `json:"accepting_orders_reason"`
	LayoutConfig          json.RawMessage `json:"layout_config,omitempty"`
	CheckoutConfig        json.RawMessage `json:"checkout_config,omitempty"`
	// DeliveryDates: days the buyer may pick for shipping (YYYY-MM-DD). Set by
	// GetStore only; empty means checkout does not ask.
	DeliveryDates []string `json:"delivery_dates,omitempty"`
	// MetaPixelID is exposed (browser-public by design) only when the seller
	// enabled Meta tracking, so the storefront can fire Pixel events.
	MetaPixelID string `json:"meta_pixel_id,omitempty"`
	// Tax config — lets the checkout preview the tax line client-side.
	TaxEnabled   bool   `json:"tax_enabled"`
	TaxBps       int    `json:"tax_bps"`
	TaxInclusive bool   `json:"tax_inclusive"`
	TaxLabel     string `json:"tax_label"`
}

type publicProductDTO struct {
	ID          string `json:"id"`
	CategoryID  string `json:"category_id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	PriceCents  int64  `json:"price_cents"`
	// CompareAtPriceCents drives the struck-through "harga coret" on the
	// storefront. 0 = none. Display only — checkout re-prices from the DB.
	CompareAtPriceCents int64    `json:"compare_at_price_cents"`
	Stock               int      `json:"stock"`
	PhotoURLs           []string `json:"photo_urls"`
	IsFeatured          bool     `json:"is_featured"`
	HasVariants         bool     `json:"has_variants"`
	ProductType         string   `json:"product_type"` // "physical" | "digital"
	// TrackStock = the product enforces a finite quantity (Stock is meaningful):
	// always true for physical; for non-physical only when the seller set a sales
	// cap (digital_stock_limit). When false, Stock is unlimited and ignored. This
	// lets the storefront's existing sold-out/badge logic work for capped digital
	// products by treating Stock as the remaining quota.
	TrackStock bool `json:"track_stock"`
	// Preorder is set while the product is sold as pre-order. Once its window
	// closes, Stock (and every variant's) is reported as 0 so no surface can
	// offer it, whatever label it shows.
	Preorder *publicPreorderDTO `json:"preorder,omitempty"`
	// Variants is populated only by the list endpoint (GetStore) for products
	// with has_variants=true, so the self-order kiosk can pick a variant inline
	// without a per-product detail fetch. Omitted for non-variant products.
	Variants []publicVariantDTO `json:"variants,omitempty"`
	// Modifiers is populated by the list endpoint (GetStore) so the kiosk fast
	// checkout can offer add-ons/toppings inline without a detail fetch.
	// Omitted for products with no modifier groups.
	Modifiers []publicModifierGroupDTO `json:"modifiers,omitempty"`
	// PDF preview of a digital product: a separate object holding only the
	// first PreviewPages pages, never the deliverable. Empty when off.
	PreviewPDFURL     string `json:"preview_pdf_url,omitempty"`
	PreviewPages      int    `json:"preview_pages,omitempty"`
	PreviewTotalPages int    `json:"preview_total_pages,omitempty"`
}

type publicModifierOptionDTO struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	PriceDeltaCents int64  `json:"price_delta_cents"`
}

type publicModifierGroupDTO struct {
	ID         string                    `json:"id"`
	Name       string                    `json:"name"`
	Selection  string                    `json:"selection"` // "single" | "multi"
	IsRequired bool                      `json:"is_required"`
	Options    []publicModifierOptionDTO `json:"options"`
}

type publicCategoryDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type publicVariantDTO struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	PriceCents int64  `json:"price_cents"`
	Stock      int    `json:"stock"`
}

func toPublicStore(s *repository.Store) publicStoreDTO {
	openHours := json.RawMessage(s.OpenHours)
	if len(openHours) == 0 {
		openHours = json.RawMessage("{}")
	}
	return publicStoreDTO{
		ID: s.ID.String(), Slug: s.Slug, Name: s.Name, Description: s.Description,
		LogoURL: s.LogoURL, BannerURL: s.BannerURL, Tagline: s.Tagline,
		Category: s.Category, City: s.City,
		WhatsAppNumber: s.WhatsAppNumber, Instagram: s.Instagram, TikTok: s.TikTok,
		Threads: s.Threads, X: s.X,
		OpenHours: openHours, IsOpen: s.IsOpen,
		ThemeHue:         s.ThemeHue,
		ProductLayout:    s.ProductLayout,
		ShowHoursPublic:  s.ShowHoursPublic,
		ShowSocialPublic: s.ShowSocialPublic,
		FooterText:       s.FooterText,
		// AcceptingOrders/Reason default to "open"; callers that have a
		// request context override these with the real check.
		AcceptingOrders:       s.IsOpen,
		AcceptingOrdersReason: "",
		LayoutConfig:          json.RawMessage(s.LayoutConfig),
		CheckoutConfig:        json.RawMessage(s.CheckoutConfig),
		MetaPixelID:           metaPixelIfEnabled(s),
		TaxEnabled:            s.TaxEnabled,
		TaxBps:                s.TaxBps,
		TaxInclusive:          s.TaxInclusive,
		TaxLabel:              s.TaxLabel,
	}
}

// taxBpsFor returns the store's tax rate in basis points, or 0 when tax is
// disabled — so order creation applies tax only when the seller turned it on.
func taxBpsFor(s *repository.Store) int {
	if s.TaxEnabled {
		return s.TaxBps
	}
	return 0
}

// metaPixelIfEnabled returns the store's Pixel ID only when Meta tracking is
// on, so the storefront never fires events for a disabled integration.
func metaPixelIfEnabled(s *repository.Store) string {
	if s.MetaEnabled {
		return s.MetaPixelID
	}
	return ""
}

// gateMetaPixel zeroes the Pixel ID on the DTO when the store's plan no longer
// unlocks Meta (downgraded after enabling). Fail open on a plan-lookup error so
// a paying store never loses its Pixel to a transient DB blip. Mirrors the
// seller-banner public-leak downgrade fix.
func (h *StorefrontHandler) gateMetaPixel(ctx context.Context, store *repository.Store, dto *publicStoreDTO) {
	if dto.MetaPixelID == "" {
		return
	}
	if plan, err := h.subs.GetPlan(ctx, store.ID); err == nil &&
		!feature.EntitlementsFor(plan, nil).Has(feature.MetaIntegration) {
		dto.MetaPixelID = ""
	}
}

// acceptingOrdersStatus mirrors the gate inside CreateOrder: the seller's
// manual is_open toggle, plus the monthly order quota for their tier. Reads
// fail open so a transient subscription/count error never accidentally
// blocks a buyer who could have placed an order.
func (h *StorefrontHandler) acceptingOrdersStatus(
	ctx context.Context, store *repository.Store,
) (bool, string) {
	// store.IsOpen tidak lagi memblok ordering. Banner di UI yang
	// menginformasikan ke pembeli bahwa pesanan akan diproses saat
	// toko buka kembali — backend tetap accept agar pembeli tidak
	// kehilangan momentum.
	sub, err := h.subs.GetOrCreate(ctx, store.ID)
	if err != nil {
		return true, ""
	}
	limit := orderLimitForSub(sub)
	if limit <= 0 {
		return true, ""
	}
	over, err := h.orders.HasOrdersThisMonthAtLeast(ctx, store.ID, limit)
	if err != nil {
		return true, ""
	}
	if over {
		return false, "order_limit"
	}
	return true, ""
}

// newOrderAlertTemplateKey is the slot in `whatsapp_templates` that
// holds the per-store custom body for the seller-facing new-order
// alert. Missing or empty body → defaultNewOrderAlertTemplate kicks in.
const newOrderAlertTemplateKey = "new_order_alert"

const defaultNewOrderAlertTemplate = "" +
	"🛒 *Pesanan baru!*\n" +
	"\n" +
	"No: *{{order_number}}*\n" +
	"Dari: {{customer_name}} ({{customer_whatsapp}})\n" +
	"Total: *Rp {{total}}*\n" +
	"Metode bayar: {{payment_method}}\n" +
	"\n" +
	"Lihat detail: {{order_link}}"

// sendNewOrderAlert fires off the seller-facing WA alert in a goroutine.
// Bails silently when:
//   - the platform Twilio creds aren't configured (dev / staging), or
//   - the seller is on the free tier (gated feature — see below), or
//   - the store didn't set a notification number.
//
// Free-tier gate: outbound WA notifications are a paid-tier benefit
// because Twilio bills the platform ~Rp 400/pesan. Frontend hides the
// switch for free sellers, but this server-side check is the actual
// guard — a free seller cannot bypass by editing the store row
// directly. Any failure logs at WARN — order creation always succeeds
// regardless.
func (h *StorefrontHandler) sendNewOrderAlert(ctx context.Context, store *repository.Store, order *repository.Order) {
	if h.twilio == nil || !h.twilio.Configured() {
		return
	}
	to := strings.TrimSpace(store.NotificationWhatsAppNumber)
	if to == "" {
		return
	}
	// Plan gate: only Pro and Bisnis get outbound WA alerts.
	sub, err := h.subs.GetOrCreate(ctx, store.ID)
	if err != nil || sub == nil || (sub.Plan != "pro" && sub.Plan != "bisnis") {
		return
	}

	// Pick up the seller's custom template if they've set one, else use
	// the platform default. Template lookup must not block the response
	// — we read inline because the read is cheap (single indexed row)
	// and we already have the request context.
	body := defaultNewOrderAlertTemplate
	if h.waTemplates != nil {
		if tmpls, err := h.waTemplates.ListByStore(ctx, store.ID); err == nil {
			if custom, ok := tmpls[newOrderAlertTemplateKey]; ok && strings.TrimSpace(custom) != "" {
				body = custom
			}
		}
	}

	orderLink := strings.TrimRight(h.webOrigin, "/") + "/orders/" + order.ID.String()
	rendered := renderOrderAlert(body, store, order, orderLink)

	h.twilio.FireAndForget(to, rendered)
}

// renderOrderAlert substitutes the supported template variables into
// `body`. Keeping this as a plain string-replace (not text/template)
// because the variable set is small + fixed and sellers paste these
// into a Pengaturan form — `{{` is far less likely to collide with
// Indonesian copy than Go template syntax.
func renderOrderAlert(body string, store *repository.Store, order *repository.Order, orderLink string) string {
	replacements := []string{
		"{{order_number}}", order.OrderNumber,
		"{{customer_name}}", order.CustomerName,
		"{{customer_whatsapp}}", order.CustomerWhatsApp,
		"{{customer_email}}", order.CustomerEmail,
		"{{customer_city}}", order.CustomerCity,
		"{{total}}", formatRupiahPlain(order.TotalCents),
		"{{subtotal}}", formatRupiahPlain(order.SubtotalCents),
		"{{shipping}}", formatRupiahPlain(order.ShippingCents),
		"{{payment_method}}", paymentMethodLabel(order.PaymentMethod),
		"{{store_name}}", store.Name,
		"{{order_link}}", orderLink,
	}
	return strings.NewReplacer(replacements...).Replace(body)
}

// formatRupiahPlain renders cents as "1.234.567" (no "Rp" prefix, no
// decimals). Keeps templates flexible — the template body controls
// whether "Rp " appears before the number.
func formatRupiahPlain(cents int64) string {
	rupiah := cents / 100
	if rupiah < 0 {
		return "-" + formatRupiahPlain(-cents)
	}
	s := strconv.FormatInt(rupiah, 10)
	// Insert thousands separators (Indonesian convention = dot).
	n := len(s)
	if n <= 3 {
		return s
	}
	out := make([]byte, 0, n+(n-1)/3)
	first := n % 3
	if first > 0 {
		out = append(out, s[:first]...)
		if n > first {
			out = append(out, '.')
		}
	}
	for i := first; i < n; i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < n {
			out = append(out, '.')
		}
	}
	return string(out)
}

// paymentMethodLabel maps internal codes to human Indonesian for the
// WA template. Unknown codes pass through unchanged.
func paymentMethodLabel(code string) string {
	switch code {
	case "midtrans":
		return "Midtrans"
	case "manual_transfer", "bank_transfer":
		return "Transfer manual"
	case "qris":
		return "QRIS"
	case "cashier", "on_cashier":
		return "Bayar di kasir"
	case "cod":
		return "Bayar di tempat (COD)"
	case "":
		return "Belum dipilih"
	default:
		return code
	}
}

// variantStock hides a variant's stock once the product's PO has closed.
func (d publicProductDTO) variantStock(stock int) int {
	if d.Preorder != nil && d.Preorder.Closed {
		return 0
	}
	return stock
}

func toPublicProduct(p *repository.Product) publicProductDTO {
	categoryID := ""
	if p.CategoryID != nil {
		categoryID = p.CategoryID.String()
	}
	productType := p.ProductType
	if productType == "" {
		productType = "physical"
	}
	// Non-physical products are unlimited unless the seller set a sales cap.
	// When capped, expose the remaining quota via Stock + TrackStock=true so the
	// storefront's sold-out/badge logic applies; otherwise Stock is meaningless.
	stockOut := p.Stock
	trackStock := true
	if productType != "physical" {
		if p.DigitalStockLimit != nil {
			stockOut = *p.DigitalStockLimit
		} else {
			stockOut = 0
			trackStock = false
		}
	}
	dto := publicProductDTO{
		ID: p.ID.String(), CategoryID: categoryID,
		Name: p.Name, Slug: p.Slug, Description: p.Description,
		PriceCents: p.PriceCents, CompareAtPriceCents: p.CompareAtPriceCents,
		Stock: stockOut, PhotoURLs: p.PhotoURLs,
		IsFeatured: p.IsFeatured, HasVariants: p.HasVariants,
		ProductType: productType,
		TrackStock:  trackStock,
	}
	if dto.Preorder = toPublicPreorder(p, time.Now()); dto.Preorder != nil && dto.Preorder.Closed {
		dto.Stock = 0
	}
	if productType == "digital" && p.PDFPreviewEnabled && p.PDFPreviewURL != "" {
		dto.PreviewPDFURL = p.PDFPreviewURL
		dto.PreviewPages = min(p.PDFPreviewPages, p.PDFPreviewTotalPages)
		dto.PreviewTotalPages = p.PDFPreviewTotalPages
	}
	return dto
}

// GET /api/v1/storefront/{slug}
func (h *StorefrontHandler) GetStore(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	store, err := h.stores.FindBySlug(r.Context(), slug)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko tidak ditemukan")
		return
	}
	if err != nil {
		h.logger.Error("storefront get store", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	prods, err := h.products.ListActiveByStore(r.Context(), store.ID)
	if err != nil {
		h.logger.Error("storefront list products", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	// Batch-load variants for variant products so the self-order kiosk can
	// pick a variant inline (no per-product detail fetch). One query, no N+1.
	variantIDs := make([]uuid.UUID, 0, len(prods))
	for i := range prods {
		if prods[i].HasVariants {
			variantIDs = append(variantIDs, prods[i].ID)
		}
	}
	variantsByProduct, _ := h.variants.ListByProducts(r.Context(), variantIDs)

	// Batch-load modifier groups for all products so the kiosk fast checkout
	// can offer add-ons inline. One query, no N+1.
	allProductIDs := make([]uuid.UUID, 0, len(prods))
	for i := range prods {
		allProductIDs = append(allProductIDs, prods[i].ID)
	}
	modifiersByProduct, _ := h.modifiers.GetForProducts(r.Context(), allProductIDs)

	out := make([]publicProductDTO, 0, len(prods))
	for i := range prods {
		dto := toPublicProduct(&prods[i])
		if vs := variantsByProduct[prods[i].ID]; len(vs) > 0 {
			vOut := make([]publicVariantDTO, 0, len(vs))
			for _, v := range vs {
				vOut = append(vOut, publicVariantDTO{
					ID: v.ID.String(), Name: v.Name,
					PriceCents: v.PriceCents, Stock: dto.variantStock(v.Stock),
				})
			}
			dto.Variants = vOut
		}
		if groups := modifiersByProduct[prods[i].ID]; len(groups) > 0 {
			mOut := make([]publicModifierGroupDTO, 0, len(groups))
			for _, g := range groups {
				opts := make([]publicModifierOptionDTO, 0, len(g.Options))
				for _, o := range g.Options {
					opts = append(opts, publicModifierOptionDTO{
						ID: o.ID.String(), Name: o.Name, PriceDeltaCents: o.PriceDeltaCents,
					})
				}
				mOut = append(mOut, publicModifierGroupDTO{
					ID: g.ID.String(), Name: g.Name, Selection: g.Selection,
					IsRequired: g.IsRequired, Options: opts,
				})
			}
			dto.Modifiers = mOut
		}
		out = append(out, dto)
	}

	cats, _ := h.categories.ListByStore(r.Context(), store.ID)
	catsOut := make([]publicCategoryDTO, 0, len(cats))
	for _, c := range cats {
		catsOut = append(catsOut, publicCategoryDTO{ID: c.ID.String(), Name: c.Name})
	}

	storeDTO := toPublicStore(store)
	storeDTO.DeliveryDates = h.deliveryDates(r.Context(), store)
	storeDTO.AcceptingOrders, storeDTO.AcceptingOrdersReason =
		h.acceptingOrdersStatus(r.Context(), store)
	h.gateMetaPixel(r.Context(), store, &storeDTO)

	response.JSON(w, http.StatusOK, map[string]any{
		"store":      storeDTO,
		"products":   out,
		"categories": catsOut,
		"payment":    h.buildPaymentDTO(r.Context(), store.ID),
		"shipping":   h.buildShippingDTO(store),
	})
}

// GET /api/v1/storefront/{slug}/products/{productSlug}
func (h *StorefrontHandler) GetProduct(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	productSlug := chi.URLParam(r, "productSlug")

	store, err := h.stores.FindBySlug(r.Context(), slug)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko tidak ditemukan")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	p, err := h.products.FindBySlug(r.Context(), store.ID, productSlug)
	if errors.Is(err, repository.ErrProductNotFound) {
		response.Error(w, http.StatusNotFound, "produk tidak ditemukan")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	if p.Status != "active" {
		response.Error(w, http.StatusNotFound, "produk tidak tersedia")
		return
	}

	vRows, _ := h.variants.ListByProduct(r.Context(), p.ID)
	productOut := toPublicProduct(p)
	vOut := make([]publicVariantDTO, 0, len(vRows))
	for _, v := range vRows {
		vOut = append(vOut, publicVariantDTO{
			ID: v.ID.String(), Name: v.Name,
			PriceCents: v.PriceCents, Stock: productOut.variantStock(v.Stock),
		})
	}

	// Modifier groups/options (price deltas only — recipes are seller-private).
	groups, _ := h.modifiers.GetForProduct(r.Context(), p.ID)
	modOut := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		opts := make([]map[string]any, 0, len(g.Options))
		for _, o := range g.Options {
			opts = append(opts, map[string]any{
				"id":                o.ID.String(),
				"name":              o.Name,
				"price_delta_cents": o.PriceDeltaCents,
			})
		}
		modOut = append(modOut, map[string]any{
			"id":          g.ID.String(),
			"name":        g.Name,
			"selection":   g.Selection,
			"is_required": g.IsRequired,
			"options":     opts,
		})
	}

	storeDTO := toPublicStore(store)
	storeDTO.AcceptingOrders, storeDTO.AcceptingOrdersReason =
		h.acceptingOrdersStatus(r.Context(), store)
	h.gateMetaPixel(r.Context(), store, &storeDTO)

	response.JSON(w, http.StatusOK, map[string]any{
		"store":     storeDTO,
		"product":   productOut,
		"variants":  vOut,
		"modifiers": modOut,
		"payment":   h.buildPaymentDTO(r.Context(), store.ID),
		"shipping":  h.buildShippingDTO(store),
	})
}

type orderItemReq struct {
	ProductID         string   `json:"product_id"`
	VariantID         string   `json:"variant_id"`
	Quantity          int      `json:"quantity"`
	SelectedOptionIDs []string `json:"selected_option_ids"`
}

type createOrderReq struct {
	CustomerName    string `json:"customer_name"`
	CustomerWA      string `json:"customer_whatsapp"`
	CustomerEmail   string `json:"customer_email"`
	CustomerAddress string `json:"customer_address"`
	CustomerCity    string `json:"customer_city"`
	Courier         string `json:"courier"`
	PaymentMethod   string `json:"payment_method"`
	Notes           string `json:"notes"`
	TableID         string `json:"table_id"`
	ServingType     string `json:"serving_type"`
	ShippingCents   int64  `json:"shipping_cents"`
	// ShippingCode is the option code the buyer picked, as returned by the
	// quote endpoint ("custom:<rate id>", or a courier code). Optional for
	// backwards compatibility; when it names one of the seller's OWN rates
	// the price is verified against that row rather than trusted.
	ShippingCode string `json:"shipping_code"`
	// ShippingToken is the signed courier offer from the quote endpoint. The
	// price and courier name come from it, never from the fields above.
	ShippingToken string `json:"shipping_token"`
	// ShipDate is the day the buyer picked, one of the store's delivery_dates.
	ShipDate  string `json:"ship_date"`
	PromoCode string `json:"promo_code"`
	// Source marks the order channel. "kiosk" enables the anonymous in-store
	// flow (no name/WA required, always gets a pickup number). Empty/other
	// values are treated as the normal "storefront" channel.
	Source string `json:"source"`
	// IdempotencyKey (optional, client-generated UUID) makes a retried submit
	// return the original order instead of creating a duplicate.
	IdempotencyKey string `json:"idempotency_key"`
	// TrackingConsent carries the buyer's cookie-banner answer. Absent on
	// channels that show no banner; only an explicit false suppresses the
	// server-side Meta Purchase event for this order.
	TrackingConsent *bool          `json:"tracking_consent"`
	Items           []orderItemReq `json:"items"`
	// CustomFields: seller-configured field values keyed by field key.
	CustomFields map[string]any `json:"custom_fields"`
	// SalesPageID: the Halaman Jualan this checkout ran on, if any.
	SalesPageID string `json:"sales_page_id"`
	// Attribution: utm_*, click ids and Meta browser cookies captured on the
	// landing page. Filtered by buildAttribution.
	Attribution map[string]string `json:"attribution"`
}

// checkoutConfig mirrors stores.checkout_config for server-side validation.
type checkoutCfg struct {
	EmailMode string `json:"email_mode"`
	Fields    []struct {
		Key      string `json:"key"`
		Label    string `json:"label"`
		Type     string `json:"type"`
		Step     string `json:"step"`
		Required bool   `json:"required"`
	} `json:"fields"`
}

// resolveCustomFields validates the buyer's submitted custom-field values
// against the store's checkout config and returns a snapshot array
// [{key,label,value}] ready to persist on the order. Returns a user-facing
// error string when a required field is missing.
func resolveCustomFields(raw []byte, submitted map[string]any) ([]byte, string) {
	if len(raw) == 0 {
		return []byte("[]"), ""
	}
	var cfg checkoutCfg
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return []byte("[]"), ""
	}
	snap := make([]map[string]any, 0, len(cfg.Fields))
	for _, f := range cfg.Fields {
		v, ok := submitted[f.Key]
		valStr := ""
		switch t := v.(type) {
		case string:
			valStr = strings.TrimSpace(t)
		case bool:
			if t {
				valStr = "Ya"
			}
		case float64:
			valStr = strings.TrimRight(strings.TrimRight(fmt.Sprintf("%f", t), "0"), ".")
		case nil:
			valStr = ""
		default:
			valStr = strings.TrimSpace(fmt.Sprintf("%v", t))
		}
		if f.Required && valStr == "" {
			return nil, "isian \"" + f.Label + "\" wajib diisi"
		}
		if !ok || valStr == "" {
			continue // skip empty optional fields
		}
		snap = append(snap, map[string]any{"key": f.Key, "label": f.Label, "value": valStr})
	}
	out, _ := json.Marshal(snap)
	return out, ""
}

// balanceSnapItems appends the discount / tax / rounding lines that make
// sum(price x quantity) equal gross_amount, and returns the gross to send.
//
// Midtrans rejects the whole transaction when item_details is present and its
// sum doesn't match gross_amount. The item list is built from line items plus
// shipping only, so before this every order carrying a promo discount or
// exclusive tax was refused — online payment was effectively unavailable to
// any store using either. The per-item rupiah conversion (cents/100) is also
// applied separately to the gross, so a tax-rounded total that isn't a whole
// rupiah drifts by one; the reconciliation line absorbs that.
func balanceSnapItems(items []payments.SnapItem, discountCents, taxCents int64, taxInclusive bool, totalCents int64) ([]payments.SnapItem, int64) {
	if discountCents > 0 {
		items = append(items, payments.SnapItem{
			ID: "discount", Name: "Diskon", Price: -discountCents, Quantity: 1,
		})
	}
	// Inclusive tax is already inside the line prices; only exclusive tax is
	// an extra charge on top.
	if taxCents > 0 && !taxInclusive {
		items = append(items, payments.SnapItem{
			ID: "tax", Name: "Pajak", Price: taxCents, Quantity: 1,
		})
	}
	// Midtrans works in whole rupiah, so mirror its own rounding.
	var sumRupiah int64
	for _, it := range items {
		sumRupiah += (it.Price / 100) * int64(it.Quantity)
	}
	targetRupiah := totalCents / 100
	if diff := targetRupiah - sumRupiah; diff != 0 {
		items = append(items, payments.SnapItem{
			ID: "rounding", Name: "Penyesuaian", Price: diff * 100, Quantity: 1,
		})
		sumRupiah = targetRupiah
	}
	return items, sumRupiah * 100
}

// Bounds for the anonymous checkout endpoint. Everything here is attacker
// controlled, and the columns behind them are unbounded TEXT / INT.
const (
	maxCheckoutBodyBytes = 64 << 10
	maxCheckoutLines     = 100
	maxCheckoutQty       = 999
	maxCheckoutNameLen   = 120
	maxCheckoutShortLen  = 60
	maxCheckoutTextLen   = 1000
)

// tableBelongsToStore guards against a table UUID from another tenant being
// attached to this store's order (the FK alone only proves the table exists
// somewhere). Table counts per store are small, so a list scan is fine.
func (h *StorefrontHandler) tableBelongsToStore(ctx context.Context, storeID, tableID uuid.UUID) bool {
	tables, err := h.tables.ListByStore(ctx, storeID)
	if err != nil {
		return false
	}
	for _, t := range tables {
		if t.ID == tableID {
			return true
		}
	}
	return false
}

// POST /api/v1/storefront/{slug}/orders
func (h *StorefrontHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	store, err := h.stores.FindBySlug(r.Context(), slug)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "toko tidak ditemukan")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	// Note: store.IsOpen TIDAK lagi block order creation. Pembeli tetap
	// boleh order saat toko tutup — pesanan masuk antrian dan diproses
	// seller setelah buka. UI menampilkan banner informatif sebagai
	// pengganti hard-block. Quota check di bawah tetap berlaku.

	// Tier order-quota: free=50/month, pro/bisnis=unlimited. Fail-open if
	// the subscription read errors so a transient DB hiccup doesn't block
	// buyer checkout.
	if sub, err := h.subs.GetOrCreate(r.Context(), store.ID); err == nil {
		if limit := orderLimitForSub(sub); limit > 0 {
			if over, err := h.orders.HasOrdersThisMonthAtLeast(r.Context(), store.ID, limit); err == nil && over {
				response.Error(w, http.StatusServiceUnavailable,
					"Penjual sementara tidak menerima pesanan baru. Silakan hubungi langsung admin toko untuk pemesanan.")
				return
			}
		}
	}

	// Anonymous endpoint: cap the body so a single request can't stream
	// unbounded text into the order row.
	r.Body = http.MaxBytesReader(w, r.Body, maxCheckoutBodyBytes)
	var req createOrderReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.CustomerName = truncateRunes(strings.TrimSpace(req.CustomerName), maxCheckoutNameLen)
	req.CustomerWA = truncateRunes(strings.TrimSpace(req.CustomerWA), maxCheckoutShortLen)
	req.CustomerEmail = truncateRunes(strings.TrimSpace(req.CustomerEmail), maxCheckoutShortLen)
	req.CustomerAddress = truncateRunes(strings.TrimSpace(req.CustomerAddress), maxCheckoutTextLen)
	req.CustomerCity = truncateRunes(strings.TrimSpace(req.CustomerCity), maxCheckoutNameLen)
	req.Notes = truncateRunes(strings.TrimSpace(req.Notes), maxCheckoutTextLen)
	req.Courier = truncateRunes(strings.TrimSpace(req.Courier), maxCheckoutNameLen)
	if req.CustomerEmail != "" && !validEmail(req.CustomerEmail) {
		response.Error(w, http.StatusBadRequest, "format email tidak valid")
		return
	}
	// "kiosk" waives the name/WA requirement and puts the order straight on
	// the public queue board, so it must not be assertable by any client
	// against any store — only stores actually running the kiosk layout.
	isKiosk := strings.EqualFold(strings.TrimSpace(req.Source), "kiosk") &&
		store.ProductLayout == "kiosk"
	if isKiosk {
		// Anonymous in-store kiosk order: no identity collected. Label the
		// order and drop the WA so the repo skips the customer upsert
		// (customer_id = NULL — no junk shared customer row).
		if req.CustomerName == "" {
			req.CustomerName = "Pelanggan Kiosk"
		}
		req.CustomerWA = ""
	} else if req.CustomerName == "" || req.CustomerWA == "" {
		response.Error(w, http.StatusBadRequest, "nama dan nomor WhatsApp wajib")
		return
	}
	if len(req.Items) == 0 {
		response.Error(w, http.StatusBadRequest, "tidak ada produk yang dipesan")
		return
	}
	if len(req.Items) > maxCheckoutLines {
		response.Error(w, http.StatusBadRequest, "terlalu banyak jenis produk dalam satu pesanan")
		return
	}
	// Replay of a retried submit: hand back the original order. The partial
	// unique index on (store_id, idempotency_key) is the backstop for a
	// concurrent double-tap that gets past this read.
	req.IdempotencyKey = truncateRunes(strings.TrimSpace(req.IdempotencyKey), maxCheckoutShortLen)
	if req.IdempotencyKey != "" {
		if existing, iErr := h.orders.FindByIdempotencyKey(r.Context(), store.ID, req.IdempotencyKey); iErr == nil && existing != nil {
			response.JSON(w, http.StatusOK, map[string]any{
				"order_number": existing.OrderNumber,
				"total_cents":  existing.TotalCents,
				"status":       existing.Status,
				"replay":       true,
			})
			return
		}
	}

	// Resolve products + validate stock
	items := make([]repository.OrderItemInput, 0, len(req.Items))
	physicalWeightG := 0
	for _, it := range req.Items {
		pid, err := uuid.Parse(it.ProductID)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "product_id invalid")
			return
		}
		// Upper bound too: an uncapped digital item is otherwise limited only
		// by int32, and a huge quantity inflates the order total (and the
		// customer's lifetime spend) without any stock check pushing back.
		if it.Quantity <= 0 || it.Quantity > maxCheckoutQty {
			response.Error(w, http.StatusBadRequest, "jumlah produk tidak valid")
			return
		}
		p, err := h.products.FindByID(r.Context(), store.ID, pid)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "produk tidak ditemukan")
			return
		}
		if p.Status != "active" {
			response.Error(w, http.StatusBadRequest, "produk "+p.Name+" tidak tersedia")
			return
		}
		if p.PreorderClosed(time.Now()) {
			response.Error(w, http.StatusConflict, "pre-order "+p.Name+" sudah ditutup")
			return
		}
		var preorderShip *time.Time
		if p.PreorderEnabled {
			preorderShip = p.PreorderShipDate
		}

		// If product has variants, variant_id is required and price/stock
		// come from the variant. Otherwise fall back to product fields.
		unitCents := p.PriceCents
		productName := p.Name
		variantName := ""
		var variantID *uuid.UUID
		stock := p.Stock

		if p.HasVariants {
			if it.VariantID == "" {
				response.Error(w, http.StatusBadRequest,
					"produk "+p.Name+" punya varian — pilih varian dulu")
				return
			}
			vid, err := uuid.Parse(it.VariantID)
			if err != nil {
				response.Error(w, http.StatusBadRequest, "variant_id invalid")
				return
			}
			variant, err := h.variants.FindByID(r.Context(), vid)
			if err != nil || variant.ProductID != p.ID {
				response.Error(w, http.StatusBadRequest, "varian tidak ditemukan")
				return
			}
			unitCents = variant.PriceCents
			variantName = variant.Name
			variantID = &variant.ID
			stock = variant.Stock
		}

		// Non-physical products (digital + course) have no real inventory —
		// bytes/videos don't run out. Skipping the check so a seller who
		// forgets to set stock on an ebook/voucher/course product doesn't
		// end up with a silently-broken store (BUG-020).
		if p.ProductType == "physical" && stock < it.Quantity {
			response.Error(w, http.StatusBadRequest,
				"stok "+productName+" tidak cukup")
			return
		}

		// Non-physical products may carry a seller-set limit. The BE tracks it as
		// stock, but buyers see "kuota". The atomic decrement in Create is the
		// authoritative oversell guard (this is the early, friendly check).
		if p.ProductType != "physical" && p.DigitalStockLimit != nil && *p.DigitalStockLimit < it.Quantity {
			response.Error(w, http.StatusBadRequest,
				"kuota "+productName+" habis")
			return
		}

		if p.ProductType == "physical" {
			physicalWeightG += shippingWeightG(p) * it.Quantity
		}

		// Resolve modifier options: validate against the product, recompute
		// price from DB (never trust client deltas), capture snapshots.
		var optionSnaps []repository.OptionSnapshot
		if len(it.SelectedOptionIDs) > 0 {
			optIDs := make([]uuid.UUID, 0, len(it.SelectedOptionIDs))
			for _, s := range it.SelectedOptionIDs {
				oid, perr := uuid.Parse(s)
				if perr != nil {
					response.Error(w, http.StatusBadRequest, "opsi tidak valid")
					return
				}
				optIDs = append(optIDs, oid)
			}
			delta, snaps, serr := h.modifiers.ResolveSelection(r.Context(), p.ID, optIDs)
			if serr != nil {
				response.Error(w, http.StatusBadRequest, serr.Error())
				return
			}
			unitCents += delta
			optionSnaps = snaps
		}

		items = append(items, repository.OrderItemInput{
			ProductID:         p.ID,
			VariantID:         variantID,
			ProductName:       productName,
			VariantName:       variantName,
			UnitCents:         unitCents,
			Quantity:          it.Quantity,
			ProductType:       p.ProductType,
			DigitalStockLimit: p.DigitalStockLimit,
			Modifiers:         optionSnaps,
			PreorderShipDate:  preorderShip,
		})
	}

	// Resolve promo (if any). We re-validate server-side rather than trusting
	// the client's discount calculation.
	var (
		promoID       *uuid.UUID
		promoCode     string
		discountCents int64
		shippingCents int64
	)

	// Cart-level non-physical detection (digital + course). If every item is
	// non-physical, we skip address / shipping requirements and trigger the
	// fulfillment path on payment-paid. Mixed carts (1 non-physical + 1
	// physical) are treated as physical for shipping purposes — seller still
	// ships the physical item; the non-physical one gets its own access link.
	allDigital := len(items) > 0
	for _, it := range items {
		if it.ProductType == "physical" {
			allDigital = false
			break
		}
	}

	// A table must be this store's own to count: naming any id would
	// otherwise be a way to skip ongkir.
	var orderTable *uuid.UUID
	if tid, perr := uuid.Parse(strings.TrimSpace(req.TableID)); perr == nil &&
		h.tableBelongsToStore(r.Context(), store.ID, tid) {
		orderTable = &tid
	}

	// The buyer picks an option; the server decides what it costs. The
	// amount the client sent is not used at all.
	shipDate, shipDateChosen := repository.LatestPreorderShipDate(items), false
	switch {
	case allDigital, isKiosk:
		// Nothing to ship.
	case orderTable != nil:
		// Served at the table. Drop any courier name so an order that skipped
		// ongkir can never look like one that paid for delivery.
		req.Courier = ""
	default:
		label, price, msg := h.resolveShipping(r.Context(), store, &req, physicalWeightG)
		if msg != "" {
			response.Error(w, http.StatusBadRequest, msg)
			return
		}
		req.Courier, shippingCents = label, price
		shipDate, shipDateChosen, msg = resolveShipDate(h.deliveryDates(r.Context(), store), req.ShipDate, shipDate)
		if msg != "" {
			response.Error(w, http.StatusBadRequest, msg)
			return
		}
	}

	if code := strings.TrimSpace(req.PromoCode); code != "" {
		var subtotal int64
		for _, it := range items {
			subtotal += it.UnitCents * int64(it.Quantity)
		}
		promo, err := h.promos.FindByCode(r.Context(), store.ID, code)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "kode promo tidak ditemukan")
			return
		}
		if err := promo.CheckActive(time.Now()); err != nil {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		if promo.MinPurchaseCents > 0 && subtotal < promo.MinPurchaseCents {
			response.Error(w, http.StatusBadRequest,
				"minimum belanja kode promo belum terpenuhi")
			return
		}
		d, freeShipping := promo.ComputeDiscount(subtotal, shippingCents)
		discountCents = d
		if freeShipping {
			shippingCents = 0
		}
		promoCode = promo.Code
		pid := promo.ID
		promoID = &pid
	}

	// Re-apply the seller's free-shipping threshold server-side. The quote
	// endpoint already does this for display; doing it here too means a
	// client that skipped the quote can't be charged ongkir the seller
	// promised to waive.
	if store.FreeShippingThresholdCents > 0 {
		var subtotal int64
		for _, it := range items {
			subtotal += it.UnitCents * int64(it.Quantity)
		}
		if subtotal >= store.FreeShippingThresholdCents {
			shippingCents = 0
		}
	}

	if allDigital && strings.TrimSpace(req.CustomerEmail) == "" {
		response.Error(w, http.StatusBadRequest,
			"email pembeli wajib diisi untuk produk digital/kursus — link akses dikirim ke sini")
		return
	}

	// Seller-configured checkout fields: enforce email mode + required custom
	// fields, then snapshot the submitted values onto the order.
	var checkoutCfgParsed checkoutCfg
	_ = json.Unmarshal(store.CheckoutConfig, &checkoutCfgParsed)
	if checkoutCfgParsed.EmailMode == "required" && strings.TrimSpace(req.CustomerEmail) == "" {
		response.Error(w, http.StatusBadRequest, "email wajib diisi")
		return
	}
	customFieldsJSON, cfErr := resolveCustomFields(store.CheckoutConfig, req.CustomFields)
	if cfErr != "" {
		response.Error(w, http.StatusBadRequest, cfErr)
		return
	}

	// Dine-in self-order routing: a table QR submission routes the order into
	// the kitchen ONLY when the seller runs a Kitchen Display (kds_enabled).
	// With KDS off the order is treated like any normal order — no kitchen
	// pipeline, no queue number — and surfaces on the regular Orders page.
	// Cashier mode → queued immediately; online-first → kitchen stays empty
	// until payment (handled on the payment webhook).
	var tableID *uuid.UUID
	dineKitchen := ""
	dineServing := ""
	if orderTable != nil {
		if ds, derr := h.tables.GetDineInSettings(r.Context(), store.ID); derr == nil && ds.Enabled {
			tableID = orderTable
			if req.ServingType == "dine_in" || req.ServingType == "takeaway" {
				dineServing = req.ServingType
			}
			if ds.PaymentMode == "cashier" && ds.KDSEnabled {
				dineKitchen = "queued"
			}
		}
	}

	// Kiosk orders always get a pickup number and surface on the public queue
	// board, independent of table / KDS configuration.
	orderSource := "storefront"
	if isKiosk {
		orderSource = "kiosk"
		dineKitchen = "queued"
	}

	order, err := h.orders.Create(r.Context(), repository.CreateOrderInput{
		StoreID:         store.ID,
		CustomerName:    req.CustomerName,
		CustomerWA:      req.CustomerWA,
		CustomerEmail:   strings.TrimSpace(req.CustomerEmail),
		CustomerAddress: req.CustomerAddress,
		CustomerCity:    req.CustomerCity,
		Courier:         req.Courier,
		PaymentMethod:   req.PaymentMethod,
		Notes:           req.Notes,
		ShippingCents:   shippingCents,
		DiscountCents:   discountCents,
		PromoCode:       promoCode,
		PromoID:         promoID,
		Items:           items,
		TableID:         tableID,
		ServingType:     dineServing,
		KitchenStatus:   dineKitchen,
		CustomFields:    customFieldsJSON,
		Source:          orderSource,
		TaxBps:          taxBpsFor(store),
		TaxInclusive:    store.TaxInclusive,
		IdempotencyKey:  req.IdempotencyKey,
		TrackingConsent: req.TrackingConsent,
		SalesPageID:     h.resolveSalesPage(r.Context(), store.ID, req.SalesPageID),
		Attribution:     buildAttribution(r, req.Attribution, req.TrackingConsent),
		ShipDate:        shipDate,
		ShipDateChosen:  shipDateChosen,
	})
	if err != nil {
		// Concurrency: another buyer just bought the last unit between our
		// pre-check and the decrement. Surface a friendly message so the
		// buyer knows the issue is transient.
		if errors.Is(err, repository.ErrStockInsufficient) {
			response.Error(w, http.StatusConflict,
				"stok barusan habis — silakan refresh dan coba lagi")
			return
		}
		// The promo ran out (or expired) between validation and the write.
		// Create claims the redemption atomically, so this is the only place
		// the buyer can lose that race — and the order was rolled back.
		if errors.Is(err, repository.ErrPromoExhausted) {
			response.Error(w, http.StatusConflict,
				"kuota kode promo barusan habis — hapus kodenya lalu coba lagi")
			return
		}
		// Two submits raced past the pre-read above and the unique index
		// caught the second one. The order DID get created — replay it rather
		// than telling the buyer it failed, which is what makes them press
		// "pesan" again with a fresh key and end up with two real orders.
		if errors.Is(err, repository.ErrDuplicateIdempotencyKey) {
			if existing, fErr := h.orders.FindByIdempotencyKey(r.Context(), store.ID, req.IdempotencyKey); fErr == nil && existing != nil {
				response.JSON(w, http.StatusOK, map[string]any{
					"order_number": existing.OrderNumber,
					"total_cents":  existing.TotalCents,
					"status":       existing.Status,
					"replay":       true,
				})
				return
			}
			// The winning transaction has not committed yet. 409 tells the
			// client to retry, and the retry hits the pre-read.
			response.Error(w, http.StatusConflict,
				"pesanan sedang diproses — tunggu sebentar lalu cek status pesanan kamu")
			return
		}
		h.logger.Error("storefront create order", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal membuat pesanan")
		return
	}

	// Promo usage is claimed inside OrderRepo.Create's transaction (guarded by
	// max_usage), so there is nothing to bump here.

	// Push to dashboard SSE subscribers so the seller sees the order
	// without refreshing.
	if h.broker != nil {
		h.broker.Publish(store.ID, events.Event{
			Type: "order.created",
			Payload: map[string]any{
				"order_id":      order.ID.String(),
				"order_number":  order.OrderNumber,
				"customer_name": order.CustomerName,
				"total_cents":   order.TotalCents,
				"created_at":    order.CreatedAt.Format(time.RFC3339),
			},
		})
		// Kitchen Display + queue board: notify when the order entered the
		// kitchen pipeline now (cashier-mode dine-in).
		if order.KitchenStatus != nil {
			h.broker.Publish(store.ID, events.Event{
				Type: "kds.order.created",
				Payload: map[string]any{
					"order_id":     order.ID.String(),
					"queue_number": order.QueueNumber,
				},
			})
		}
	}

	// Outbound WhatsApp alert to the seller's notification number, if
	// they've configured one + Twilio is wired on the platform. Runs in
	// a goroutine — never block the buyer's checkout on Twilio.
	h.sendNewOrderAlert(r.Context(), store, order)

	// Audit: log every buyer-side order creation. Buyer is anonymous
	// (no auth), so the audit Logger records empty actor — UI surfaces
	// it as "Pelanggan" / "Sistem".
	h.auditLog.Log(r.Context(), store.ID, audit.Event{
		Action:     "order.created",
		EntityType: "order",
		EntityID:   order.ID.String(),
		Summary:    "Pesanan baru #" + order.OrderNumber + " dari " + order.CustomerName,
		Metadata: map[string]any{
			"order_number":   order.OrderNumber,
			"customer_name":  order.CustomerName,
			"customer_wa":    order.CustomerWhatsApp,
			"total_cents":    order.TotalCents,
			"payment_method": order.PaymentMethod,
			"channel":        "storefront",
		},
	})

	// Email the seller. Best-effort — already runs in a goroutine
	// inside the mailer. Built from a fresh background context so a
	// disconnected buyer doesn't cancel the lookup.
	go h.emailNewOrderToSeller(store, order, items)

	// Email the buyer their order + a link to the payment / status page.
	// Best-effort, only when they left an email at checkout.
	go h.emailOrderCreatedToBuyer(store, order, items)

	response.JSON(w, http.StatusCreated, map[string]any{
		"order_id":     order.ID.String(),
		"order_number": order.OrderNumber,
		"total_cents":  order.TotalCents,
		"queue_number": order.QueueNumber,
		"serving_type": order.ServingType,
	})
}

// emailNewOrderToSeller looks up the store owner's email and dispatches
// the "new order" notification. Runs detached from the request to keep
// the buyer's checkout fast and resilient.
func (h *StorefrontHandler) emailNewOrderToSeller(
	store *repository.Store,
	order *repository.Order,
	items []repository.OrderItemInput,
) {
	if !h.mailer.Configured() || h.users == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	owner, err := h.users.FindByID(ctx, store.OwnerID)
	if err != nil || owner == nil || owner.Email == "" {
		return
	}

	dashURL := strings.TrimRight(h.webOrigin, "/") + "/dashboard/orders"

	subject, text, htmlBody := email.RenderNewOrder(email.NewOrderData{
		StoreName:         store.Name,
		OrderNumber:       order.OrderNumber,
		CustomerName:      order.CustomerName,
		CustomerWA:        order.CustomerWhatsApp,
		TotalCents:        order.TotalCents,
		ItemSummary:       orderItemLines(items) + shipDateEmailLine(order),
		PaymentMethod:     order.PaymentMethod,
		OrderDashboardURL: dashURL,
	})
	h.mailer.Send(email.Message{
		To:       owner.Email,
		ToName:   owner.Name,
		Subject:  subject,
		Text:     text,
		HTML:     htmlBody,
		Category: "order_created",
	})
}

// emailOrderCreatedToBuyer sends the buyer a confirmation right after checkout
// with a CTA to the public order page where they pay + track. Best-effort:
// skipped when the buyer left no email or the mailer is unconfigured.
func (h *StorefrontHandler) emailOrderCreatedToBuyer(
	store *repository.Store,
	order *repository.Order,
	items []repository.OrderItemInput,
) {
	if !h.mailer.Configured() || strings.TrimSpace(order.CustomerEmail) == "" {
		return
	}

	orderURL := strings.TrimRight(h.webOrigin, "/") + "/" + store.Slug + "/order/" + order.OrderNumber

	subject, text, htmlBody := email.RenderOrderCreated(email.OrderCreatedData{
		StoreName:     store.Name,
		OrderNumber:   order.OrderNumber,
		CustomerName:  order.CustomerName,
		TotalCents:    order.TotalCents,
		ItemSummary:   orderItemLines(items) + shipDateEmailLine(order),
		PaymentMethod: order.PaymentMethod,
		OrderURL:      orderURL,
	})
	h.mailer.Send(email.Message{
		To:       order.CustomerEmail,
		ToName:   order.CustomerName,
		Subject:  subject,
		Text:     text,
		HTML:     htmlBody,
		Category: "order_created_buyer",
	})
}

// orderItemLines renders the per-item block both order emails embed.
//
// The chosen modifier options go on their own indented line. They used to be
// dropped entirely: a seller selling shirts made "Ukuran" a required option,
// and every order mail still read "1x Aceh Sabit - Rp 139.000" with no size
// on it, so the one thing needed to pack the parcel was the one thing missing.
// The data was always recorded (order_item_options) — nothing on this path
// read it. Kept as a single helper because the seller and buyer mails must
// describe the same order the same way.
func orderItemLines(items []repository.OrderItemInput) string {
	var sb strings.Builder
	for _, it := range items {
		name := it.ProductName
		if it.VariantName != "" {
			name += " (" + it.VariantName + ")"
		}
		fmtLine(&sb, it.Quantity, name, it.UnitCents*int64(it.Quantity))
		for _, m := range it.Modifiers {
			// "   Ukuran: L" — indented so it reads as a detail of the line
			// above rather than a second product.
			sb.WriteString("\n   ")
			if m.GroupName != "" {
				sb.WriteString(m.GroupName)
				sb.WriteString(": ")
			}
			sb.WriteString(m.OptionName)
		}
	}
	return sb.String()
}

func fmtLine(sb *strings.Builder, qty int, name string, total int64) {
	// Compact: "2× Kaos M — Rp 200.000\n"
	rupiahStr := email.RenderRupiah(total)
	if sb.Len() > 0 {
		sb.WriteByte('\n')
	}
	if qty <= 0 {
		qty = 1
	}
	sb.WriteString(itoa(qty))
	sb.WriteString("× ")
	sb.WriteString(name)
	sb.WriteString(" — ")
	sb.WriteString(rupiahStr)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// POST /api/v1/storefront/{slug}/promos/validate — buyer-entered code check.
type validatePromoReq struct {
	Code          string `json:"code"`
	SubtotalCents int64  `json:"subtotal_cents"`
	ShippingCents int64  `json:"shipping_cents"`
}

func (h *StorefrontHandler) ValidatePromo(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	store, err := h.stores.FindBySlug(r.Context(), slug)
	if err != nil {
		response.Error(w, http.StatusNotFound, "toko tidak ditemukan")
		return
	}
	var req validatePromoReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		response.Error(w, http.StatusBadRequest, "kode wajib diisi")
		return
	}
	promo, err := h.promos.FindByCode(r.Context(), store.ID, code)
	if err != nil {
		response.Error(w, http.StatusNotFound, "kode promo tidak ditemukan")
		return
	}
	if err := promo.CheckActive(time.Now()); err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if promo.MinPurchaseCents > 0 && req.SubtotalCents < promo.MinPurchaseCents {
		response.Error(w, http.StatusBadRequest,
			"minimum belanja belum terpenuhi untuk pakai kode ini")
		return
	}
	discount, freeShipping := promo.ComputeDiscount(req.SubtotalCents, req.ShippingCents)
	response.JSON(w, http.StatusOK, map[string]any{
		"code":               promo.Code,
		"type":               string(promo.Type),
		"discount_cents":     discount,
		"free_shipping":      freeShipping,
		"min_purchase_cents": promo.MinPurchaseCents,
	})
}

type publicBankDTO struct {
	BankName   string `json:"bank_name"`
	HolderName string `json:"holder_name"`
	AccountNo  string `json:"account_no"`
	IsPrimary  bool   `json:"is_primary"`
	QRISURL    string `json:"qris_url"`
}

// GET /api/v1/storefront/{slug}/orders/{number} — public buyer view
func (h *StorefrontHandler) GetOrder(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	orderNum := chi.URLParam(r, "number")

	store, err := h.stores.FindBySlug(r.Context(), slug)
	if err != nil {
		response.Error(w, http.StatusNotFound, "toko tidak ditemukan")
		return
	}
	order, err := h.orders.FindByOrderNumber(r.Context(), store.ID, orderNum)
	if err != nil {
		response.Error(w, http.StatusNotFound, "pesanan tidak ditemukan")
		return
	}

	// Lazy expiry: if this order has blown past its payment deadline, cancel it
	// now (releasing stock + kuota + promo) so the buyer sees the final status
	// immediately on load instead of waiting for the periodic worker tick.
	if h.orderExpiryHours > 0 &&
		order.Status == "pending" &&
		order.PaymentStatus == "unpaid" &&
		strings.TrimSpace(order.PaymentProofURL) == "" &&
		time.Now().After(order.CreatedAt.Add(time.Duration(h.orderExpiryHours)*time.Hour)) {
		// CancelIfUnpaid re-checks payment_status inside its own UPDATE. The
		// Go-level check above is only a cheap short-circuit: this is a public
		// GET, so a payment webhook can settle the order between the read and
		// the write, and the plain Cancel would then leave it
		// cancelled-but-paid with its stock and kuota already released.
		cErr := h.orders.CancelIfUnpaid(r.Context(), store.ID, order.ID, "Kadaluwarsa — tidak dibayar")
		if cErr != nil && !errors.Is(cErr, repository.ErrInvalidTransition) {
			h.logger.Warn("lazy expire order", "err", cErr, "order", order.OrderNumber)
		}
		// Re-read either way: on a lost race the order is now paid, and the
		// buyer should see that rather than a stale "unpaid" page.
		if updated, fErr := h.orders.FindByOrderNumber(r.Context(), store.ID, orderNum); fErr == nil && updated != nil {
			order = updated
		}
	}

	items, err := h.orders.ListItems(r.Context(), order.ID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	// Chosen modifier options per line. Without these the buyer sees a bare
	// "Kopi Susu — 1 x Rp 25.000" for a line whose price includes a topping,
	// and two lines of the same product with different options are
	// indistinguishable.
	modsByItem, mErr := h.orders.ListModifiersByOrder(r.Context(), order.ID)
	if mErr != nil {
		h.logger.Warn("load order modifiers", "err", mErr, "order", order.ID)
	}
	itemsOut := make([]map[string]any, 0, len(items))
	for _, it := range items {
		pid := ""
		if it.ProductID != nil {
			pid = it.ProductID.String()
		}
		opts := make([]map[string]any, 0, len(modsByItem[it.ID]))
		for _, m := range modsByItem[it.ID] {
			opts = append(opts, map[string]any{
				"group_name":        m.GroupName,
				"option_name":       m.OptionName,
				"price_delta_cents": m.PriceDeltaCents,
			})
		}
		itemsOut = append(itemsOut, map[string]any{
			"product_id":       pid,
			"product_name":     it.ProductName,
			"variant_name":     it.VariantName,
			"unit_price_cents": it.UnitPriceCents,
			"quantity":         it.Quantity,
			"subtotal_cents":   it.SubtotalCents,
			// Lets the buyer page tell a digital order from a physical one
			// exactly, instead of inferring it from a missing address.
			"product_type": it.ProductType,
			"options":      opts,
		})
	}

	banks, _ := h.banks.ListByStore(r.Context(), store.ID)
	banksOut := make([]publicBankDTO, 0, len(banks))
	for _, b := range banks {
		banksOut = append(banksOut, publicBankDTO{
			BankName: b.BankName, HolderName: b.HolderName, AccountNo: b.AccountNo,
			IsPrimary: b.IsPrimary, QRISURL: b.QRISURL,
		})
	}

	// payment_expires_at: the deadline the auto-expiry worker uses, surfaced so
	// the buyer page can show an accurate countdown. Empty unless the order is
	// still genuinely expirable (pending + unpaid + no proof, worker enabled).
	paymentExpiresAt := ""
	if h.orderExpiryHours > 0 &&
		order.Status == "pending" &&
		order.PaymentStatus == "unpaid" &&
		strings.TrimSpace(order.PaymentProofURL) == "" {
		paymentExpiresAt = order.CreatedAt.
			Add(time.Duration(h.orderExpiryHours) * time.Hour).
			Format("2006-01-02T15:04:05Z07:00")
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"store": map[string]any{
			"slug": store.Slug, "name": store.Name,
			"whatsapp_number": store.WhatsAppNumber,
		},
		// The Halaman Jualan's own trackers, so the order page can report
		// the purchase to the same TikTok / GA4 / GTM the page loaded.
		"sales_page_trackers": h.orderPageTrackers(r.Context(), store, order.ID),
		"order": map[string]any{
			"id":                 order.ID.String(),
			"order_number":       order.OrderNumber,
			"status":             order.Status,
			"payment_status":     order.PaymentStatus,
			"payment_method":     order.PaymentMethod,
			"subtotal_cents":     order.SubtotalCents,
			"shipping_cents":     order.ShippingCents,
			"discount_cents":     order.DiscountCents,
			"tax_cents":          order.TaxCents,
			"tax_bps":            order.TaxBps,
			"tax_inclusive":      order.TaxInclusive,
			"promo_code":         order.PromoCode,
			"total_cents":        order.TotalCents,
			"courier":            order.Courier,
			"tracking_number":    order.TrackingNumber,
			"customer_name":      order.CustomerName,
			"customer_whatsapp":  order.CustomerWhatsApp,
			"customer_address":   order.CustomerAddress,
			"customer_city":      order.CustomerCity,
			"payment_url":        order.PaymentURL,
			"payment_proof_url":  order.PaymentProofURL,
			"payment_proof_note": order.PaymentProofNote,
			"created_at":         order.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			"payment_expires_at": paymentExpiresAt,
			"is_preorder":        order.IsPreorder,
			"ship_date":          dateOnly(order.ShipDate),
			"ship_date_chosen":   order.ShipDateChosen,
			"items":              itemsOut,
		},
		"bank_accounts": banksOut,
	})
}

type shippingQuoteItem struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
	// Variant and options set the price, which decides free ongkir.
	VariantID         string   `json:"variant_id"`
	SelectedOptionIDs []string `json:"selected_option_ids"`
}

// shippingWeightG is what one unit weighs for ongkir. Quote and order must
// agree on it, or a genuine offer would be refused at checkout.
func shippingWeightG(p *repository.Product) int {
	if p.WeightG <= 0 {
		return 250
	}
	return p.WeightG
}

type shippingQuoteReq struct {
	City   string              `json:"city"`
	CityID string              `json:"city_id"` // RajaOngkir destination city_id
	Items  []shippingQuoteItem `json:"items"`
}

// POST /api/v1/storefront/{slug}/shipping/quote
//
// Public — buyer hits this on the product detail page once they fill in
// their city. Returns a list of available courier options + prices.
func (h *StorefrontHandler) ShippingQuote(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	store, err := h.stores.FindBySlug(r.Context(), slug)
	if err != nil {
		response.Error(w, http.StatusNotFound, "toko tidak ditemukan")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxCheckoutBodyBytes)
	var req shippingQuoteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if len(req.Items) > maxCheckoutLines {
		response.Error(w, http.StatusBadRequest, "terlalu banyak jenis produk dalam satu pesanan")
		return
	}
	// Same normalisation as CreateOrder: the signed price is bound to it.
	req.City = truncateRunes(strings.TrimSpace(req.City), maxCheckoutNameLen)

	// Sum weights + subtotal from line items (missing weight defaults to 250g).
	totalWeightG := 0
	var subtotalCents int64
	for _, it := range req.Items {
		pid, err := uuid.Parse(it.ProductID)
		if err != nil {
			continue
		}
		p, err := h.products.FindByID(r.Context(), store.ID, pid)
		if err != nil {
			continue
		}
		qty := min(max(it.Quantity, 1), maxCheckoutQty)
		totalWeightG += shippingWeightG(p) * qty
		subtotalCents += h.quoteUnitCents(r.Context(), p, it) * int64(qty)
	}
	if totalWeightG == 0 {
		totalWeightG = 250
	}

	originCity := store.ShippingOriginCity
	if originCity == "" {
		originCity = store.City
	}

	// Seller-defined rates come first and, when any are live, they are the
	// WHOLE answer: a seller who delivers by motorbike within Bandung does
	// not want JNE quoted beside it, and an order placed against a courier
	// they do not use is one they cannot fulfil at the price shown.
	if custom, served := h.customShippingFor(r.Context(), store, req.City); served {
		h.respondShippingQuote(w, custom, totalWeightG, req.City, originCity,
			subtotalCents, store)
		return
	}

	var options []shipping.Option

	// Try RajaOngkir first when:
	//  * client is configured (api key present)
	//  * seller has set their origin city_id in Pengaturan Pengiriman
	//  * buyer's request has city_id (not just free-text city)
	if h.rajaongkir != nil && h.rajaongkir.IsConfigured() &&
		store.ShippingOriginCityID != "" && req.CityID != "" {
		// Allowed couriers: intersection of seller whitelist and what
		// RajaOngkir starter supports (jne/tiki/pos). When the seller has
		// no whitelist, query all three.
		want := []string{"jne", "tiki", "pos"}
		if len(store.EnabledCouriers) > 0 {
			allowed := map[string]bool{}
			for _, c := range store.EnabledCouriers {
				allowed[strings.ToLower(c)] = true
			}
			filtered := want[:0]
			for _, c := range want {
				if allowed[c] {
					filtered = append(filtered, c)
				}
			}
			want = filtered
		}
		for _, code := range want {
			res, err := h.rajaongkir.Cost(r.Context(), rajaongkir.CostRequest{
				Origin:      store.ShippingOriginCityID,
				Destination: req.CityID,
				WeightG:     totalWeightG,
				Courier:     code,
			})
			if err != nil {
				h.logger.Warn("rajaongkir cost", "err", err, "courier", code)
				continue
			}
			for _, opt := range res {
				eta := opt.ETA
				if eta != "" {
					eta += " hari"
				}
				options = append(options, shipping.Option{
					Courier:   opt.CourierName,
					Code:      opt.CourierCode,
					Service:   opt.Service,
					PriceRpah: opt.PriceRpah,
					ETA:       eta,
					Zone:      "rajaongkir",
				})
			}
		}
	}

	// Fallback to the built-in zone-based table if RajaOngkir didn't return
	// usable rows (no API key, no city IDs, or upstream error).
	if len(options) == 0 {
		options = shipping.QuoteOptions(req.City, originCity, totalWeightG)
	}

	options = enabledOnly(options, store)

	h.respondShippingQuote(w, options, totalWeightG, req.City, originCity,
		subtotalCents, store)
}

// respondShippingQuote applies the free-ongkir threshold and writes the
// response. Shared by the custom-rate and courier paths so a seller's
// "gratis ongkir di atas Rp X" works the same either way — it used to live
// inline, which is how one of two exits forgets it.
func (h *StorefrontHandler) respondShippingQuote(
	w http.ResponseWriter,
	options []shipping.Option,
	totalWeightG int,
	buyerCity, sellerCity string,
	subtotalCents int64,
	store *repository.Store,
) {
	// Sign the real price, before free ongkir zeroes the displayed one: the
	// order re-applies the threshold to its own subtotal. Seller-defined
	// rates need no signature, the order reads their row.
	scope := shippingScope{StoreID: store.ID, City: buyerCity, WeightG: totalWeightG}
	expires := time.Now().Add(shippingTokenTTL).Unix()
	for i, o := range options {
		if shipping.CustomRateID(o.Code) == "" {
			options[i].Token = signShippingOffer(h.shippingKey, scope, shippingOffer{
				Label: optionLabel(o), PriceCents: o.PriceRpah * 100, ExpiresAt: expires,
			})
		}
	}

	freeShipping := store.FreeShippingThresholdCents > 0 &&
		subtotalCents >= store.FreeShippingThresholdCents
	if freeShipping {
		for i := range options {
			options[i].PriceRpah = 0
		}
	}
	if options == nil {
		options = []shipping.Option{}
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"options":                       options,
		"total_weight_g":                totalWeightG,
		"buyer_city":                    buyerCity,
		"seller_city":                   sellerCity,
		"free_shipping":                 freeShipping,
		"free_shipping_threshold_cents": store.FreeShippingThresholdCents,
	})
}

// customShippingFor returns the seller's own ongkir options for this buyer,
// and whether seller-defined rates are in force at all.
//
// `served` is true whenever the store has at least one ACTIVE rate — even
// if none of them covers this particular city. That is deliberate: a seller
// who lists only Bandung has said they do not deliver elsewhere, and
// quoting JNE to a Makassar buyer would invent a service they never
// offered. The buyer sees an empty courier list, which is the truth.
func (h *StorefrontHandler) customShippingFor(
	ctx context.Context, store *repository.Store, buyerCity string,
) (opts []shipping.Option, served bool) {
	if h.shipRates == nil {
		return nil, false
	}
	rows, err := h.shipRates.ListActive(ctx, store.ID)
	if err != nil {
		h.logger.Error("custom shipping: list", "err", err, "store", store.ID)
		return nil, false
	}
	if len(rows) == 0 {
		return nil, false
	}

	// Custom ongkir is a Pro feature, so a store that lapsed back to Free
	// must stop serving its rates. Fails OPEN on a lookup error: these rows
	// were written by a Pro store, and showing them during a DB blip beats
	// quoting couriers the seller does not use.
	if plan, perr := h.subs.GetPlan(ctx, store.ID); perr == nil &&
		!feature.EntitlementsFor(plan, nil).Has(feature.CustomShipping) {
		return nil, false
	}

	matched := shipping.MatchCustomRates(toCustomRates(rows), buyerCity)
	out := make([]shipping.Option, 0, len(matched))
	for _, m := range matched {
		out = append(out, shipping.Option{
			Courier:   m.Name,
			Code:      shipping.CustomCode(m.ID),
			Service:   "",
			PriceRpah: m.PriceCents / 100,
			ETA:       m.ETA,
			Zone:      "custom",
		})
	}
	return out, true
}

func toCustomRates(rows []repository.ShippingRate) []shipping.CustomRate {
	out := make([]shipping.CustomRate, 0, len(rows))
	for _, r := range rows {
		out = append(out, shipping.CustomRate{
			ID:         r.ID.String(),
			Name:       r.Name,
			PriceCents: r.PriceCents,
			ETA:        r.ETA,
			Areas:      r.Areas,
			IsFallback: r.IsFallback,
		})
	}
	return out
}

// POST /api/v1/storefront/{slug}/orders/{number}/payment-proof
//
// Buyer upload bukti transfer (image) + catatan opsional. Endpoint
// public — auth via {slug}+{number}. Setelah upload, payment_status
// otomatis move ke "pending" supaya seller dapat sinyal verifikasi
// di dashboard.
//
// Multipart: field "file" (image jpg/png/webp) + "note" (text opsional).
// File disimpan di Supabase: stores/{store_id}/payment_proofs/{stamp}.ext
func (h *StorefrontHandler) UploadPaymentProof(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	orderNum := chi.URLParam(r, "number")

	store, err := h.stores.FindBySlug(r.Context(), slug)
	if err != nil {
		response.Error(w, http.StatusNotFound, "toko tidak ditemukan")
		return
	}
	order, err := h.orders.FindByOrderNumber(r.Context(), store.ID, orderNum)
	if err != nil {
		response.Error(w, http.StatusNotFound, "pesanan tidak ditemukan")
		return
	}
	if order.PaymentStatus == "paid" {
		response.Error(w, http.StatusBadRequest, "pesanan sudah lunas — tidak perlu kirim bukti lagi")
		return
	}
	// A cancelled/expired order has already released its stock, and a
	// refunded one is closed. Accepting a proof for either would show the
	// seller a "verify me" signal for goods that may have been re-sold.
	if order.Status == "cancelled" {
		response.Error(w, http.StatusConflict,
			"pesanan ini sudah dibatalkan. Hubungi penjual lewat WhatsApp kalau kamu sudah terlanjur transfer.")
		return
	}
	if order.PaymentStatus == "refunded" {
		response.Error(w, http.StatusConflict, "pesanan ini sudah direfund.")
		return
	}
	// One-shot guard: kalau bukti sudah pernah di-upload sebelumnya,
	// tolak upload baru. Mencegah pihak jahil yang tahu URL endpoint
	// (slug + order_number publik) spam-overwrite bukti yang sah.
	// Kalau ternyata pembeli mau ganti bukti (mis. salah upload),
	// minta lewat WhatsApp ke penjual — penjual bisa reset proof
	// dari dashboard di future iteration.
	if order.PaymentProofURL != "" {
		response.Error(w, http.StatusConflict,
			"Bukti transfer sudah pernah dikirim untuk pesanan ini. Kalau ada masalah, hubungi penjual lewat WhatsApp.")
		return
	}
	if h.storage == nil || !h.storage.IsConfigured() {
		response.Error(w, http.StatusServiceUnavailable, "upload belum dikonfigurasi di server")
		return
	}

	// 10 MB cap — cukup untuk screenshot transfer dari HP modern.
	r.Body = http.MaxBytesReader(w, r.Body, 10*1024*1024)
	if err := r.ParseMultipartForm(10 * 1024 * 1024); err != nil {
		response.Error(w, http.StatusBadRequest, "file terlalu besar (maks 10 MB)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "field 'file' wajib")
		return
	}
	defer file.Close()

	body, err := io.ReadAll(file)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "gagal baca file")
		return
	}
	// Sniff the bytes rather than trusting the multipart part's Content-Type,
	// which the client sets freely.
	contentType := http.DetectContentType(body)
	ext := ""
	switch contentType {
	case "image/jpeg":
		ext = "jpg"
	case "image/png":
		ext = "png"
	case "image/webp":
		ext = "webp"
	default:
		response.Error(w, http.StatusBadRequest, "format harus JPG / PNG / WebP")
		return
	}
	_ = header
	key, err := storage.RandomKey(store.ID.String()+"/payment_proofs/"+order.ID.String(), ext)
	if err != nil {
		h.logger.Error("random key", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	res, err := h.storage.Upload(r.Context(), key, contentType, body)
	if err != nil {
		h.logger.Error("supabase upload payment proof", "err", err, "order", order.ID)
		response.Error(w, http.StatusBadGateway, "gagal upload bukti")
		return
	}

	note := strings.TrimSpace(r.FormValue("note"))
	if err := h.orders.SetPaymentProof(r.Context(), order.ID, res.PublicURL, note); err != nil {
		h.logger.Error("set payment proof", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Auto-mark sebagai pending kalau masih unpaid agar seller punya
	// trigger di dashboard untuk verifikasi.
	if order.PaymentStatus == "unpaid" {
		_ = h.orders.SetPaymentStatus(r.Context(), store.ID, order.ID, "pending", order.PaymentMethod)
	}

	// Audit + notify seller via broker (SSE) supaya badge order baru
	// nyala kalau seller lagi buka dashboard.
	h.auditLog.Log(r.Context(), store.ID, audit.Event{
		Action:     "order.payment_proof_uploaded",
		EntityType: "order",
		EntityID:   order.ID.String(),
		Summary:    "Pembeli kirim bukti transfer untuk #" + order.OrderNumber,
		Metadata: map[string]any{
			"order_number": order.OrderNumber,
			"proof_url":    res.PublicURL,
			"has_note":     note != "",
		},
	})

	response.JSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"proof_url":  res.PublicURL,
		"proof_note": note,
	})
}

// POST /api/v1/storefront/{slug}/orders/{number}/payment-link
// PUBLIC, slug-scoped. Generates (or reuses) a Midtrans Snap redirect URL for
// a storefront order so the buyer can pay online — used by the kiosk flow to
// show a Snap QR on-screen. Mirrors OrderHandler.GeneratePaymentLink but is
// unauthenticated: the amount is server-computed from the order and Snap reuse
// is idempotent per order_id, so there's no buyer-tamperable input.
func (h *StorefrontHandler) GeneratePaymentLink(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	orderNum := chi.URLParam(r, "number")

	store, err := h.stores.FindBySlug(r.Context(), slug)
	if err != nil {
		response.Error(w, http.StatusNotFound, "toko tidak ditemukan")
		return
	}
	order, err := h.orders.FindByOrderNumber(r.Context(), store.ID, orderNum)
	if err != nil {
		response.Error(w, http.StatusNotFound, "pesanan tidak ditemukan")
		return
	}
	if order.Status == "cancelled" {
		response.Error(w, http.StatusBadRequest, "pesanan dibatalkan")
		return
	}
	if order.PaymentStatus == "paid" {
		response.Error(w, http.StatusBadRequest, "pesanan sudah lunas")
		return
	}

	gateway, err := h.gateways.Get(r.Context(), store.ID, "midtrans")
	if errors.Is(err, repository.ErrGatewayNotFound) {
		response.Error(w, http.StatusBadRequest, "pembayaran online belum tersedia")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	encryptedKey := gateway.ServerKeyProdEncrypted
	if len(encryptedKey) == 0 || h.encryptor == nil || h.midtrans == nil {
		response.Error(w, http.StatusBadRequest, "pembayaran online belum tersedia")
		return
	}
	keyBytes, err := h.encryptor.Decrypt(encryptedKey)
	if err != nil {
		h.logger.Error("storefront decrypt server key", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal menyiapkan pembayaran")
		return
	}

	items, err := h.orders.ListItems(r.Context(), order.ID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	snapItems := make([]payments.SnapItem, 0, len(items)+4)
	for _, it := range items {
		snapItems = append(snapItems, payments.SnapItem{
			ID: it.ID.String(), Name: it.ProductName,
			Price: it.UnitPriceCents, Quantity: it.Quantity,
		})
	}
	if order.ShippingCents > 0 {
		snapItems = append(snapItems, payments.SnapItem{
			ID: "shipping", Name: "Ongkos Kirim",
			Price: order.ShippingCents, Quantity: 1,
		})
	}
	snapItems, grossCents := balanceSnapItems(snapItems, order.DiscountCents, order.TaxCents,
		order.TaxInclusive, order.TotalCents)

	snap, err := h.midtrans.CreateSnapTransaction(payments.SnapTransactionInput{
		OrderID:       order.OrderNumber,
		GrossAmount:   grossCents,
		CustomerName:  order.CustomerName,
		CustomerPhone: order.CustomerWhatsApp,
		Items:         snapItems,
		ServerKey:     string(keyBytes),
	})
	if err != nil {
		h.logger.Warn("storefront midtrans snap failed", "err", err, "order", order.OrderNumber)
		response.Error(w, http.StatusBadGateway, "gagal menyiapkan pembayaran")
		return
	}
	if err := h.orders.SetPaymentURL(r.Context(), store.ID, order.ID, snap.RedirectURL); err != nil {
		h.logger.Error("storefront save payment url", "err", err)
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"payment_url": snap.RedirectURL,
		"token":       snap.Token,
	})
}

// POST /api/v1/storefront/{slug}/orders/{number}/mark-paid
// Buyer-triggered: signals that they've paid via manual transfer.
// We move payment_status to 'pending' (under verification by seller).
func (h *StorefrontHandler) MarkPaymentPending(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	orderNum := chi.URLParam(r, "number")

	store, err := h.stores.FindBySlug(r.Context(), slug)
	if err != nil {
		response.Error(w, http.StatusNotFound, "toko tidak ditemukan")
		return
	}
	order, err := h.orders.FindByOrderNumber(r.Context(), store.ID, orderNum)
	if err != nil {
		response.Error(w, http.StatusNotFound, "pesanan tidak ditemukan")
		return
	}
	// Only allow if currently unpaid; idempotent for already-pending.
	if order.PaymentStatus == "paid" {
		response.Error(w, http.StatusBadRequest, "pesanan sudah lunas")
		return
	}
	// Without these, a cancelled order could be pushed back into the seller's
	// "verify payment" queue after its stock was released, and a refunded one
	// could be walked back to 'pending', hiding the refund.
	if order.Status == "cancelled" {
		response.Error(w, http.StatusConflict,
			"pesanan ini sudah dibatalkan. Hubungi penjual lewat WhatsApp.")
		return
	}
	if order.PaymentStatus == "refunded" {
		response.Error(w, http.StatusConflict, "pesanan ini sudah direfund.")
		return
	}
	if err := h.orders.SetPaymentStatus(r.Context(), store.ID, order.ID, "pending", order.PaymentMethod); err != nil {
		h.logger.Error("buyer mark paid", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/v1/storefront/domain-lookup?host=toko.brand.com
// Public — called by Next.js middleware to resolve a custom domain to a store slug.
// Returns 404 for unknown or unverified domains to avoid leaking store info.
func (h *StorefrontHandler) DomainLookup(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("host")))
	if host == "" {
		response.Error(w, http.StatusBadRequest, "host required")
		return
	}
	// Strip port if present (e.g., "toko.brand.com:443" → "toko.brand.com").
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}

	store, err := h.stores.FindByDomain(r.Context(), host)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.Error(w, http.StatusNotFound, "domain tidak ditemukan")
		return
	}
	if err != nil {
		h.logger.Error("domain lookup", "err", err, "host", host)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	// Only active domains serve traffic; pending/failed return 404.
	if store.DomainStatus != "active" {
		response.Error(w, http.StatusNotFound, "domain belum aktif")
		return
	}
	if !h.customDomainEntitled(r.Context(), store) {
		response.Error(w, http.StatusNotFound, "domain belum aktif")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"slug": store.Slug})
}

// customDomainEntitled reports whether the store's plan still includes custom
// domains (Bisnis). Setting and verifying a domain are plan-gated, but an
// already-active one used to keep serving — with auto-TLS — forever after the
// subscription lapsed. The expiry/downgrade paths suspend the domain; this is
// the read-side backstop for a store whose plan changed without passing
// through one of them. Fails OPEN on a lookup error so a transient DB hiccup
// can't take a paying seller's storefront offline.
func (h *StorefrontHandler) customDomainEntitled(ctx context.Context, store *repository.Store) bool {
	if h.subs == nil {
		return true
	}
	plan, err := h.subs.GetPlan(ctx, store.ID)
	if err != nil {
		return true
	}
	if plan == "bisnis" {
		return true
	}
	// Stop advertising it, and stop issuing certs for it, from now on.
	if _, sErr := h.stores.SuspendCustomDomain(ctx, store.ID); sErr != nil {
		h.logger.Warn("suspend custom domain", "err", sErr, "store", store.ID)
	}
	return false
}

// GET /api/v1/internal/tls-check?domain=toko.brand.com
// Public — Caddy's on_demand_tls "ask" endpoint. Returns 200 ONLY for a domain
// SellOn may obtain a TLS cert for (an active custom domain). Any other host
// returns 403 so Caddy refuses the cert request — this is what stops an
// attacker pointing arbitrary domains at the server IP from exhausting the
// Let's Encrypt rate limit. The platform domain is served by an explicit Caddy
// site block (cert obtained at startup), so it never reaches this endpoint.
func (h *StorefrontHandler) TLSCheck(w http.ResponseWriter, r *http.Request) {
	domain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	if domain == "" {
		http.Error(w, "domain required", http.StatusBadRequest)
		return
	}
	if i := strings.LastIndex(domain, ":"); i > 0 {
		domain = domain[:i]
	}
	store, err := h.stores.FindByDomain(r.Context(), domain)
	if err == nil && store != nil && store.DomainStatus == "active" &&
		h.customDomainEntitled(r.Context(), store) {
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Error(w, "not allowed", http.StatusForbidden)
}

// showcaseStoreDTO is the public shape of a featured store. Deliberately
// narrow: everything here is already visible on the seller's own storefront.
type showcaseStoreDTO struct {
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	LogoURL      string `json:"logo_url"`
	BannerURL    string `json:"banner_url"`
	Category     string `json:"category"`
	City         string `json:"city"`
	ThemeHue     int    `json:"theme_hue"`
	ProductCount int    `json:"product_count"`
}

// GET /api/v1/storefront/showcase?limit=12
//
// Public. Real stores that have completed at least one paid order, for the
// home page's proof section — a visitor can click straight through to the
// seller's live storefront and check for themselves. No claim, no statistic,
// nothing the founder has to vouch for.
func (h *StorefrontHandler) Showcase(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	stores, err := h.stores.ListShowcaseStores(r.Context(), limit)
	if err != nil {
		h.logger.Error("showcase stores", "err", err)
		// The home page renders without this section rather than failing:
		// marketing proof is never worth a 500 on the landing page.
		response.JSON(w, http.StatusOK, map[string]any{"stores": []showcaseStoreDTO{}})
		return
	}
	out := make([]showcaseStoreDTO, 0, len(stores))
	for _, s := range stores {
		out = append(out, showcaseStoreDTO{
			Slug: s.Slug, Name: s.Name, LogoURL: s.LogoURL, BannerURL: s.BannerURL,
			Category: s.Category, City: s.City, ThemeHue: s.ThemeHue,
			ProductCount: s.ProductCount,
		})
	}
	response.JSON(w, http.StatusOK, map[string]any{"stores": out})
}

// optionLabel is the courier name recorded on the order ("JNE REG"; a
// seller's own rate has no service tier).
func optionLabel(o shipping.Option) string {
	return strings.TrimSpace(o.Courier + " " + o.Service)
}

// noCourier marks an order placed where nothing was on offer, so the seller
// sees that ongkir still has to be agreed.
const noCourier = "—"

// resolveShipping turns the option the buyer picked into the courier name and
// price the order must carry. A non-empty msg refuses the order.
//
// The figures come from the seller's own rate row or from the offer the quote
// endpoint signed. An order naming no option passes at ongkir 0 only when
// there was nothing to pick, and is then labelled as such. The free-shipping
// threshold and promos are applied afterwards by CreateOrder.
func (h *StorefrontHandler) resolveShipping(
	ctx context.Context, store *repository.Store, req *createOrderReq, weightG int,
) (label string, priceCents int64, msg string) {
	const pick = "pilih opsi pengiriman dulu. Kalau sudah dipilih, muat ulang halaman lalu pilih lagi"

	if custom, served := h.customShippingFor(ctx, store, req.CustomerCity); served {
		if len(custom) == 0 {
			return noCourier, 0, ""
		}
		code := strings.TrimSpace(req.ShippingCode)
		for _, o := range custom {
			if o.Code == code {
				return optionLabel(o), o.PriceRpah * 100, ""
			}
		}
		return "", 0, pick
	}

	if req.ShippingToken != "" {
		scope := shippingScope{StoreID: store.ID, City: req.CustomerCity, WeightG: weightG}
		o, ok := openShippingOffer(h.shippingKey, scope, req.ShippingToken, time.Now())
		if !ok {
			return "", 0, pick
		}
		return o.Label, o.PriceCents, ""
	}

	originCity := store.ShippingOriginCity
	if originCity == "" {
		originCity = store.City
	}
	if len(enabledOnly(shipping.QuoteOptions(req.CustomerCity, originCity, weightG), store)) > 0 {
		return "", 0, pick
	}
	return noCourier, 0, ""
}

// enabledOnly keeps the couriers the seller uses (empty whitelist = all).
func enabledOnly(options []shipping.Option, store *repository.Store) []shipping.Option {
	if len(store.EnabledCouriers) == 0 {
		return options
	}
	filtered := make([]shipping.Option, 0, len(options))
	for _, o := range options {
		if slices.Contains(store.EnabledCouriers, o.Code) {
			filtered = append(filtered, o)
		}
	}
	return filtered
}

// quoteUnitCents prices a quote line the way CreateOrder will, falling back
// to the base price for anything it cannot resolve. Display only: the order
// recomputes its own subtotal.
func (h *StorefrontHandler) quoteUnitCents(ctx context.Context, p *repository.Product, it shippingQuoteItem) int64 {
	unit := p.PriceCents
	if vid, err := uuid.Parse(it.VariantID); err == nil && p.HasVariants {
		if v, err := h.variants.FindByID(ctx, vid); err == nil && v.ProductID == p.ID {
			unit = v.PriceCents
		}
	}
	ids := make([]uuid.UUID, 0, len(it.SelectedOptionIDs))
	for _, raw := range it.SelectedOptionIDs {
		if id, err := uuid.Parse(raw); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		if delta, _, err := h.modifiers.ResolveSelection(ctx, p.ID, ids); err == nil {
			unit += delta
		}
	}
	return unit
}
