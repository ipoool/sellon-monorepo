package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/sellon/sellon/api/internal/audit"
	"github.com/sellon/sellon/api/internal/auth"
	"github.com/sellon/sellon/api/internal/email"
	"github.com/sellon/sellon/api/internal/fulfillment"
	"github.com/sellon/sellon/api/internal/meta"
	"github.com/sellon/sellon/api/internal/payments"
	"github.com/sellon/sellon/api/internal/pkg/response"
	"github.com/sellon/sellon/api/internal/repository"
)

type OrderHandler struct {
	orders    *repository.OrderRepo
	stores    *repository.StoreRepo
	gateways  *repository.PaymentRepo
	encryptor *auth.AESEncryptor
	midtrans  *payments.MidtransClient
	audit     *audit.Logger
	fulfiller *fulfillment.Fulfiller
	meta      *meta.Notifier
	mailer    *email.Mailer
	shipRates *repository.ShippingRateRepo
	webOrigin string
	logger    *slog.Logger
	// salesPages is optional; set via WithSalesPages.
	salesPages *repository.SalesPageRepo
}

func NewOrderHandler(
	orders *repository.OrderRepo,
	stores *repository.StoreRepo,
	gateways *repository.PaymentRepo,
	enc *auth.AESEncryptor,
	midtrans *payments.MidtransClient,
	audit *audit.Logger,
	fulfiller *fulfillment.Fulfiller,
	metaNotifier *meta.Notifier,
	mailer *email.Mailer,
	shipRates *repository.ShippingRateRepo,
	webOrigin string,
	logger *slog.Logger,
) *OrderHandler {
	return &OrderHandler{
		orders: orders, stores: stores, gateways: gateways,
		encryptor: enc, midtrans: midtrans, audit: audit,
		fulfiller: fulfiller,
		meta:      metaNotifier,
		mailer:    mailer,
		shipRates: shipRates,
		webOrigin: webOrigin,
		logger:    logger,
	}
}

type orderListItemDTO struct {
	ID               string `json:"id"`
	OrderNumber      string `json:"order_number"`
	Status           string `json:"status"`
	PaymentStatus    string `json:"payment_status"`
	PaymentMethod    string `json:"payment_method"`
	SubtotalCents    int64  `json:"subtotal_cents"`
	ShippingCents    int64  `json:"shipping_cents"`
	TotalCents       int64  `json:"total_cents"`
	Courier          string `json:"courier"`
	CustomerName     string `json:"customer_name"`
	CustomerWhatsApp string `json:"customer_whatsapp"`
	CustomerCity     string `json:"customer_city"`
	NeedsReview      bool   `json:"needs_review"`
	ReviewReason     string `json:"review_reason,omitempty"`
	IsPreorder       bool   `json:"is_preorder"`
	ShipDate         string `json:"ship_date"` // YYYY-MM-DD, "" when unset
	ShipDateChosen   bool   `json:"ship_date_chosen"`
	CreatedAt        string `json:"created_at"`
}

type orderItemDTO struct {
	ID             string           `json:"id"`
	ProductName    string           `json:"product_name"`
	VariantName    string           `json:"variant_name"`
	UnitPriceCents int64            `json:"unit_price_cents"`
	Quantity       int              `json:"quantity"`
	SubtotalCents  int64            `json:"subtotal_cents"`
	ServingType    string           `json:"serving_type,omitempty"`
	Modifiers      []map[string]any `json:"modifiers,omitempty"`
}

type orderPaymentDTO struct {
	Method          string `json:"method"`
	AmountCents     int64  `json:"amount_cents"`
	CardBrand       string `json:"card_brand,omitempty"`
	CardLast4       string `json:"card_last4,omitempty"`
	ReferenceNumber string `json:"reference_number,omitempty"`
	ApprovalCode    string `json:"approval_code,omitempty"`
}

func orderPaymentsToDTO(ps []repository.OrderPayment) []orderPaymentDTO {
	out := make([]orderPaymentDTO, 0, len(ps))
	for _, p := range ps {
		out = append(out, orderPaymentDTO{
			Method: p.Method, AmountCents: p.AmountCents,
			CardBrand: p.CardBrand, CardLast4: p.CardLast4,
			ReferenceNumber: p.ReferenceNumber, ApprovalCode: p.ApprovalCode,
		})
	}
	return out
}

func optionSnapsToDTO(snaps []repository.OptionSnapshot) []map[string]any {
	out := make([]map[string]any, 0, len(snaps))
	for _, s := range snaps {
		out = append(out, map[string]any{
			"group_name":        s.GroupName,
			"option_name":       s.OptionName,
			"price_delta_cents": s.PriceDeltaCents,
		})
	}
	return out
}

type orderSalesPageDTO struct {
	ID    string `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type orderDetailDTO struct {
	ID                    string `json:"id"`
	OrderNumber           string `json:"order_number"`
	Status                string `json:"status"`
	PaymentStatus         string `json:"payment_status"`
	PaymentMethod         string `json:"payment_method"`
	Source                string `json:"source"`
	SubtotalCents         int64  `json:"subtotal_cents"`
	ShippingCents         int64  `json:"shipping_cents"`
	DiscountCents         int64  `json:"discount_cents"`
	TaxCents              int64  `json:"tax_cents"`
	TaxBps                int    `json:"tax_bps"`
	TaxInclusive          bool   `json:"tax_inclusive"`
	PromoCode             string `json:"promo_code"`
	TotalCents            int64  `json:"total_cents"`
	LoyaltyPointsRedeemed int    `json:"loyalty_points_redeemed"`
	LoyaltyDiscountCents  int64  `json:"loyalty_discount_cents"`
	// POS-only receipt fields (empty/zero for non-POS orders).
	CashierName        string            `json:"cashier_name,omitempty"`
	ChangeAmountCents  int64             `json:"change_amount_cents"`
	Payments           []orderPaymentDTO `json:"payments,omitempty"`
	Courier            string            `json:"courier"`
	CourierService     string            `json:"courier_service"`
	TrackingNumber     string            `json:"tracking_number"`
	CustomerName       string            `json:"customer_name"`
	CustomerWhatsApp   string            `json:"customer_whatsapp"`
	CustomerEmail      string            `json:"customer_email,omitempty"`
	CustomerAddress    string            `json:"customer_address"`
	CustomerCity       string            `json:"customer_city"`
	Notes              string            `json:"notes"`
	IsPreorder         bool              `json:"is_preorder"`
	ShipDate           string            `json:"ship_date"` // YYYY-MM-DD, "" when unset
	ShipDateChosen     bool              `json:"ship_date_chosen"`
	SellerNotes        string            `json:"seller_notes"`
	PaymentURL         string            `json:"payment_url"`
	PaidAt             *string           `json:"paid_at"`
	ShippedAt          *string           `json:"shipped_at"`
	CompletedAt        *string           `json:"completed_at"`
	CancelledAt        *string           `json:"cancelled_at"`
	CancellationReason string            `json:"cancellation_reason"`
	RefundAmountCents  int64             `json:"refund_amount_cents"`
	RefundReason       string            `json:"refund_reason"`
	RefundedAt         *string           `json:"refunded_at"`
	PaymentProofURL    string            `json:"payment_proof_url"`
	PaymentProofNote   string            `json:"payment_proof_note"`
	PaymentProofAt     *string           `json:"payment_proof_at"`
	CreatedAt          string            `json:"created_at"`
	UpdatedAt          string            `json:"updated_at"`
	Items              []orderItemDTO    `json:"items"`
	CustomFields       json.RawMessage   `json:"custom_fields,omitempty"`
	// SalesPage is the Halaman Jualan the order was placed from, and
	// Attribution the ad campaign behind it (utm_* only — the device
	// identifiers kept for Meta are not the seller's to read here).
	SalesPage   *orderSalesPageDTO `json:"sales_page,omitempty"`
	Attribution map[string]string  `json:"attribution,omitempty"`
}

func formatTime(t interface{ Format(string) string }) string {
	return t.Format("2006-01-02T15:04:05Z07:00")
}

// shipDayFilter turns ?ship=today|tomorrow into a WIB calendar day.
func shipDayFilter(v string, now time.Time) string {
	switch v {
	case "today":
		return now.In(wib).Format(time.DateOnly)
	case "tomorrow":
		return now.In(wib).AddDate(0, 0, 1).Format(time.DateOnly)
	}
	return ""
}

// GET /api/v1/orders?q=&status=&payment_status=
func (h *OrderHandler) List(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	store, err := h.stores.FindByOwnerID(r.Context(), uid)
	if errors.Is(err, repository.ErrStoreNotFound) {
		response.JSON(w, http.StatusOK, map[string]any{"orders": []orderListItemDTO{}})
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit == 0 {
		limit = 25
	}
	offset, _ := strconv.Atoi(q.Get("offset"))

	// `status` accepts a comma-separated list so the orders page can group
	// statuses into tabs (e.g. "pending,confirmed,processing" = Perlu Diproses).
	// A single value still works for any legacy caller.
	var statuses []string
	for _, s := range strings.Split(q.Get("status"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			statuses = append(statuses, s)
		}
	}

	rows, total, counts, err := h.orders.ListWithCounts(r.Context(), repository.ListOrdersFilter{
		StoreID:       store.ID,
		Search:        strings.TrimSpace(q.Get("q")),
		Statuses:      statuses,
		PaymentStatus: q.Get("payment_status"),
		NeedsReview:   q.Get("needs_review") == "1" || q.Get("needs_review") == "true",
		ShipDate:      shipDayFilter(q.Get("ship"), time.Now()),
		Limit:         limit,
		Offset:        offset,
	})
	if err != nil {
		h.logger.Error("list orders", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	out := make([]orderListItemDTO, 0, len(rows))
	for _, o := range rows {
		out = append(out, orderListItemDTO{
			ID: o.ID.String(), OrderNumber: o.OrderNumber,
			Status: o.Status, PaymentStatus: o.PaymentStatus, PaymentMethod: o.PaymentMethod,
			SubtotalCents: o.SubtotalCents, ShippingCents: o.ShippingCents, TotalCents: o.TotalCents,
			Courier:      o.Courier,
			CustomerName: o.CustomerName, CustomerWhatsApp: o.CustomerWhatsApp, CustomerCity: o.CustomerCity,
			NeedsReview: o.NeedsReview, ReviewReason: o.ReviewReason,
			IsPreorder: o.IsPreorder, ShipDate: dateOnly(o.ShipDate), ShipDateChosen: o.ShipDateChosen,
			CreatedAt: o.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	// `counts` (store-wide per-status badge counts) came out of the same scan
	// as `total` — no second store-wide COUNT(*) per page load.
	response.JSON(w, http.StatusOK, map[string]any{"orders": out, "total": total, "status_counts": counts})
}

// GET /api/v1/orders/export — CSV download (uses same filter params)
func (h *OrderHandler) Export(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	store, err := h.stores.FindByOwnerID(r.Context(), uid)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	q := r.URL.Query()
	// `status` is comma-separated (the Pesanan tabs send e.g.
	// "pending,confirmed,processing"). Export used to pass it as a single
	// value, which matched no row — the default tab exported a header-only CSV.
	var statuses []string
	for _, st := range strings.Split(q.Get("status"), ",") {
		if st = strings.TrimSpace(st); st != "" {
			statuses = append(statuses, st)
		}
	}
	filter := repository.ListOrdersFilter{
		StoreID:       store.ID,
		Search:        strings.TrimSpace(q.Get("q")),
		Statuses:      statuses,
		PaymentStatus: q.Get("payment_status"),
		NeedsReview:   q.Get("needs_review") == "1" || q.Get("needs_review") == "true",
		ShipDate:      shipDayFilter(q.Get("ship"), time.Now()),
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="pesanan-`+time.Now().Format("2006-01-02")+`.csv"`)
	// UTF-8 BOM: without it Excel on Windows mangles Indonesian names/cities.
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := newSafeCSV(w)
	defer cw.Flush()
	_ = cw.Write([]string{
		"No. Order", "Tanggal", "Status", "Pembayaran", "Metode",
		"Pembeli", "WhatsApp", "Kota", "Kurir",
		"Subtotal (Rp)", "Ongkir (Rp)", "Total (Rp)", "Tanggal Kirim",
	})

	// Page past the repo's 1000-row cap instead of silently truncating. Bounded
	// so one seller can't stream their entire history into a request.
	const pageSize = 1000
	const maxRows = 20000
	written := 0
	truncated := false
	for offset := 0; offset < maxRows; offset += pageSize {
		filter.Limit = pageSize
		filter.Offset = offset
		rows, _, err := h.orders.List(r.Context(), filter)
		if err != nil {
			h.logger.Error("export orders", "err", err, "offset", offset)
			// Headers are already on the wire — say so in the file itself.
			_ = cw.Write([]string{"Ekspor terhenti karena kesalahan sistem. Coba lagi."})
			return
		}
		for _, o := range rows {
			_ = cw.Write([]string{
				o.OrderNumber,
				o.CreatedAt.Format("2006-01-02 15:04"),
				o.Status, o.PaymentStatus, o.PaymentMethod,
				o.CustomerName, o.CustomerWhatsApp, o.CustomerCity, o.Courier,
				strconv.FormatInt(o.SubtotalCents/100, 10),
				strconv.FormatInt(o.ShippingCents/100, 10),
				strconv.FormatInt(o.TotalCents/100, 10),
				dateOnly(o.ShipDate),
			})
		}
		written += len(rows)
		if len(rows) < pageSize {
			break
		}
		if offset+pageSize >= maxRows {
			truncated = true
		}
	}
	if truncated {
		_ = cw.Write([]string{fmt.Sprintf(
			"Catatan: ekspor dibatasi %d baris terbaru. Persempit filter untuk data selengkapnya.", written)})
	}
}

// GET /api/v1/orders/{id}
func (h *OrderHandler) Get(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	o, err := h.orders.FindByID(r.Context(), store.ID, id)
	if errors.Is(err, repository.ErrOrderNotFound) {
		response.Error(w, http.StatusNotFound, "pesanan tidak ditemukan")
		return
	}
	if err != nil {
		h.logger.Error("get order", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	items, err := h.orders.ListItems(r.Context(), o.ID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	modsByItem, _ := h.orders.ListModifiersByOrder(r.Context(), o.ID)
	itemsDTO := make([]orderItemDTO, 0, len(items))
	for _, it := range items {
		dto := orderItemDTO{
			ID: it.ID.String(), ProductName: it.ProductName, VariantName: it.VariantName,
			UnitPriceCents: it.UnitPriceCents, Quantity: it.Quantity, SubtotalCents: it.SubtotalCents,
			ServingType: it.ServingType,
		}
		if m := modsByItem[it.ID]; len(m) > 0 {
			dto.Modifiers = optionSnapsToDTO(m)
		}
		itemsDTO = append(itemsDTO, dto)
	}
	orderDTO := orderDetailToDTO(o, itemsDTO)
	if cf, cfErr := h.orders.GetCustomFields(r.Context(), o.ID); cfErr == nil && len(cf) > 2 {
		orderDTO.CustomFields = cf
	}
	// POS orders carry per-method tender lines (split / EDC / QRIS) — surface
	// them for a faithful receipt reprint. Storefront orders have none.
	if o.Source == "pos" {
		if pays, perr := h.orders.ListOrderPayments(r.Context(), o.ID); perr == nil && len(pays) > 0 {
			orderDTO.Payments = orderPaymentsToDTO(pays)
		}
	}
	h.attachSalesPage(r, store.ID, o.ID, &orderDTO)
	response.JSON(w, http.StatusOK, map[string]any{"order": orderDTO})
}

// WithSalesPages lets the order detail show the Halaman Jualan an order came
// from.
func (h *OrderHandler) WithSalesPages(pages *repository.SalesPageRepo) *OrderHandler {
	h.salesPages = pages
	return h
}

func (h *OrderHandler) attachSalesPage(r *http.Request, storeID, orderID uuid.UUID, dto *orderDetailDTO) {
	if h.salesPages == nil {
		return
	}
	sp, err := h.salesPages.ForOrder(r.Context(), storeID, orderID)
	if err != nil {
		return
	}
	if sp.PageID != nil && sp.PageSlug != "" {
		dto.SalesPage = &orderSalesPageDTO{ID: sp.PageID.String(), Slug: sp.PageSlug, Title: sp.PageTitle}
	}
	shown := map[string]string{}
	for _, k := range append(append([]string{}, attrCampaignKeys...), "landing_url") {
		if v := sp.Attribution[k]; v != "" {
			shown[k] = v
		}
	}
	if len(shown) > 0 {
		dto.Attribution = shown
	}
}

func orderDetailToDTO(o *repository.Order, items []orderItemDTO) orderDetailDTO {
	var paid, shipped, completed, cancelled, refunded *string
	if o.PaidAt != nil {
		s := formatTime(o.PaidAt)
		paid = &s
	}
	if o.ShippedAt != nil {
		s := formatTime(o.ShippedAt)
		shipped = &s
	}
	if o.CompletedAt != nil {
		s := formatTime(o.CompletedAt)
		completed = &s
	}
	if o.CancelledAt != nil {
		s := formatTime(o.CancelledAt)
		cancelled = &s
	}
	if o.RefundedAt != nil {
		s := formatTime(o.RefundedAt)
		refunded = &s
	}
	var proofAt *string
	if o.PaymentProofAt != nil {
		s := formatTime(o.PaymentProofAt)
		proofAt = &s
	}
	return orderDetailDTO{
		ID: o.ID.String(), OrderNumber: o.OrderNumber,
		Status: o.Status, PaymentStatus: o.PaymentStatus, PaymentMethod: o.PaymentMethod,
		Source:        o.Source,
		SubtotalCents: o.SubtotalCents, ShippingCents: o.ShippingCents,
		DiscountCents: o.DiscountCents, PromoCode: o.PromoCode,
		TaxCents: o.TaxCents, TaxBps: o.TaxBps, TaxInclusive: o.TaxInclusive,
		TotalCents:            o.TotalCents,
		LoyaltyPointsRedeemed: o.LoyaltyPointsRedeemed,
		LoyaltyDiscountCents:  o.LoyaltyDiscountCents,
		CashierName:           o.CashierName,
		ChangeAmountCents:     o.ChangeAmountCents,
		Courier:               o.Courier, CourierService: o.CourierService, TrackingNumber: o.TrackingNumber,
		CustomerName: o.CustomerName, CustomerWhatsApp: o.CustomerWhatsApp,
		CustomerEmail:   o.CustomerEmail,
		CustomerAddress: o.CustomerAddress, CustomerCity: o.CustomerCity,
		Notes: o.Notes, SellerNotes: o.SellerNotes, PaymentURL: o.PaymentURL,
		IsPreorder: o.IsPreorder, ShipDate: dateOnly(o.ShipDate), ShipDateChosen: o.ShipDateChosen,
		PaidAt: paid, ShippedAt: shipped, CompletedAt: completed, CancelledAt: cancelled,
		CancellationReason: o.CancellationReason,
		RefundAmountCents:  o.RefundAmountCents,
		RefundReason:       o.RefundReason,
		RefundedAt:         refunded,
		PaymentProofURL:    o.PaymentProofURL,
		PaymentProofNote:   o.PaymentProofNote,
		PaymentProofAt:     proofAt,
		CreatedAt:          o.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:          o.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		Items:              items,
	}
}

type statusActionReq struct {
	Action             string `json:"action"`
	TrackingNumber     string `json:"tracking_number"`
	Courier            string `json:"courier"`
	CourierService     string `json:"courier_service"`
	CancellationReason string `json:"cancellation_reason"`
	// Refund-only:
	RefundAmountCents int64  `json:"refund_amount_cents"`
	RefundReason      string `json:"refund_reason"`
}

// PATCH /api/v1/orders/{id}/status
func (h *OrderHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req statusActionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}

	var actionErr error
	switch req.Action {
	case "confirm":
		actionErr = h.orders.Confirm(r.Context(), store.ID, id)
	case "process":
		actionErr = h.orders.Process(r.Context(), store.ID, id)
	case "ship":
		// A resi is required for a real courier, because it is the only
		// thing the buyer can track. A seller delivering with their own
		// vehicle has no such number to type, and demanding one left them
		// inventing a JNE resi for a parcel JNE never touched — so the
		// requirement is lifted exactly when the courier IS one of the
		// store's own shipping rates.
		if strings.TrimSpace(req.TrackingNumber) == "" &&
			!h.isOwnCourier(r.Context(), store.ID, req.Courier) {
			response.Error(w, http.StatusBadRequest, "nomor resi wajib diisi")
			return
		}
		actionErr = h.orders.Ship(r.Context(), store.ID, id, req.Courier, req.CourierService, req.TrackingNumber)
	case "complete":
		actionErr = h.orders.Complete(r.Context(), store.ID, id)
	case "cancel":
		actionErr = h.orders.Cancel(r.Context(), store.ID, id, req.CancellationReason)
	case "mark_paid":
		actionErr = h.orders.MarkPaid(r.Context(), store.ID, id)
	case "refund":
		// Staff process orders; sending money back is the owner's or admin's
		// call (same rule as POS returns).
		if role := repository.Role(auth.StoreRoleFromContext(r.Context())); role != repository.RoleOwner && role != repository.RoleAdmin {
			response.Error(w, http.StatusForbidden, "Hanya pemilik atau admin toko yang bisa melakukan refund")
			return
		}
		if strings.TrimSpace(req.RefundReason) == "" {
			response.Error(w, http.StatusBadRequest, "alasan refund wajib diisi")
			return
		}
		if req.RefundAmountCents <= 0 {
			response.Error(w, http.StatusBadRequest, "nominal refund harus > 0")
			return
		}
		// Claim the refund in the DB BEFORE any money moves. Every guard
		// (paid, not already refunded, no refund in flight, amount <= total)
		// used to live in OrderRepo.Refund, which ran AFTER the Midtrans call —
		// so a double-submit could move money twice with no DB record at all.
		claim, cErr := h.orders.ClaimRefund(r.Context(), store.ID, id, req.RefundAmountCents)
		if errors.Is(cErr, repository.ErrRefundNotAllowed) {
			response.Error(w, http.StatusConflict,
				"pesanan tidak bisa direfund — pastikan pembayaran sudah lunas, belum pernah direfund, dan nominal tidak melebihi total")
			return
		}
		if cErr != nil {
			h.logger.Error("refund: claim", "err", cErr)
			response.Error(w, http.StatusInternalServerError, "internal error")
			return
		}

		// For Midtrans-processed methods, call the direct-refund API while
		// holding the claim; the claim is released on every failure path so
		// the seller can retry. Non-Midtrans methods (manual transfer / QRIS
		// statis / WA confirm) go straight to the DB write — the seller moves
		// the money themselves.
		if payments.IsMidtransPaymentMethod(claim.PaymentMethod) {
			gateway, gErr := h.gateways.Get(r.Context(), store.ID, "midtrans")
			if errors.Is(gErr, repository.ErrGatewayNotFound) {
				h.releaseRefundClaim(r.Context(), store.ID, id)
				response.Error(w, http.StatusBadRequest,
					"konfigurasi Midtrans tidak ditemukan - tidak bisa proses refund otomatis")
				return
			}
			if gErr != nil {
				h.releaseRefundClaim(r.Context(), store.ID, id)
				h.logger.Error("refund: load gateway", "err", gErr)
				response.Error(w, http.StatusInternalServerError, "internal error")
				return
			}
			encryptedKey := gateway.ServerKeyProdEncrypted
			if len(encryptedKey) == 0 {
				h.releaseRefundClaim(r.Context(), store.ID, id)
				response.Error(w, http.StatusBadRequest,
					"Server Key Midtrans belum diisi - tidak bisa proses refund otomatis")
				return
			}
			keyBytes, dErr := h.encryptor.Decrypt(encryptedKey)
			if dErr != nil {
				h.releaseRefundClaim(r.Context(), store.ID, id)
				h.logger.Error("refund: decrypt server key", "err", dErr)
				response.Error(w, http.StatusInternalServerError, "internal error")
				return
			}
			// Deterministic key: a retry of the SAME refund is the same refund
			// to Midtrans and is deduplicated on their side. The old
			// timestamp-based key made every retry a fresh disbursement.
			refundKey := fmt.Sprintf("rfd-%s-%d", claim.OrderNumber, req.RefundAmountCents)
			if _, mErr := h.midtrans.Refund(payments.RefundInput{
				OrderNumber: claim.OrderNumber,
				AmountCents: req.RefundAmountCents,
				Reason:      req.RefundReason,
				RefundKey:   refundKey,
				ServerKey:   string(keyBytes),
			}); mErr != nil {
				h.releaseRefundClaim(r.Context(), store.ID, id)
				h.logger.Warn("midtrans refund failed",
					"err", mErr, "order", claim.OrderNumber)
				response.Error(w, http.StatusBadGateway,
					"Midtrans menolak refund: "+mErr.Error())
				return
			}
		}
		actionErr = h.orders.Refund(r.Context(), store.ID, id, req.RefundAmountCents, req.RefundReason)
		if actionErr != nil {
			h.releaseRefundClaim(r.Context(), store.ID, id)
		}
	default:
		response.Error(w, http.StatusBadRequest, "action tidak dikenal")
		return
	}

	if errors.Is(actionErr, repository.ErrInvalidTransition) {
		response.Error(w, http.StatusBadRequest, "transisi status tidak valid untuk pesanan ini")
		return
	}
	if errors.Is(actionErr, repository.ErrMarkPaidNotAllowed) {
		response.Error(w, http.StatusConflict,
			"pesanan ini tidak bisa ditandai lunas — pesanan sudah dibatalkan atau sudah direfund. Buat pesanan baru kalau pembeli benar-benar membayar.")
		return
	}
	if errors.Is(actionErr, repository.ErrRefundNotAllowed) {
		response.Error(w, http.StatusConflict, "pesanan tidak bisa direfund (cek status pembayaran & nominal)")
		return
	}
	if actionErr != nil {
		h.logger.Error("order status action", "action", req.Action, "err", actionErr)
		response.Error(w, http.StatusInternalServerError, "gagal update status")
		return
	}

	// Return updated order
	o, err := h.orders.FindByID(r.Context(), store.ID, id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	items, _ := h.orders.ListItems(r.Context(), o.ID)
	itemsDTO := make([]orderItemDTO, 0, len(items))
	for _, it := range items {
		itemsDTO = append(itemsDTO, orderItemDTO{
			ID: it.ID.String(), ProductName: it.ProductName, VariantName: it.VariantName,
			UnitPriceCents: it.UnitPriceCents, Quantity: it.Quantity, SubtotalCents: it.SubtotalCents,
			ServingType: it.ServingType,
		})
	}

	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "order." + req.Action,
		EntityType: "order",
		EntityID:   o.ID.String(),
		Summary:    "Pesanan #" + o.OrderNumber + " " + statusVerbBahasa(req.Action),
		Metadata: map[string]any{
			"order_number":        o.OrderNumber,
			"new_status":          o.Status,
			"new_payment":         o.PaymentStatus,
			"tracking_number":     req.TrackingNumber,
			"reason":              req.CancellationReason,
			"refund_amount_cents": req.RefundAmountCents,
			"refund_reason":       req.RefundReason,
		},
	})

	// Notify buyer via email kalau mereka isi email saat checkout.
	// Mailer non-block (goroutine internal); transitional state diturunkan
	// dari `req.Action` agar wording sesuai.
	h.sendBuyerStatusEmail(store, o, req.Action, req.CancellationReason, req.RefundReason)

	// Manual mark-paid: trigger digital fulfillment if applicable.
	// Async — buyer/seller doesn't wait for tokens + email.
	if req.Action == "mark_paid" && o.PaymentStatus == "paid" {
		go h.fulfiller.OnPaymentPaid(context.Background(), store.ID, o.ID)
		// Meta Conversions API Purchase (no-op when Meta not enabled).
		if h.meta != nil {
			go h.meta.OnPaymentPaid(context.Background(), store.ID, o.ID)
		}
	}

	orderDTO := orderDetailToDTO(o, itemsDTO)
	if cf, cfErr := h.orders.GetCustomFields(r.Context(), o.ID); cfErr == nil && len(cf) > 2 {
		orderDTO.CustomFields = cf
	}
	response.JSON(w, http.StatusOK, map[string]any{"order": orderDTO})
}

// releaseRefundClaim undoes ClaimRefund so the seller can retry after the
// gateway (or the DB write) rejected the refund. Best-effort: a stuck claim
// only blocks further refunds on that one order, which is the safe direction.
func (h *OrderHandler) releaseRefundClaim(ctx context.Context, storeID, orderID uuid.UUID) {
	if err := h.orders.ReleaseRefundClaim(ctx, storeID, orderID); err != nil {
		h.logger.Error("refund: release claim", "err", err, "order_id", orderID)
	}
}

// statusVerbBahasa maps the wire action verb to a human Bahasa phrase
// for audit log summaries. Used only for display.
func statusVerbBahasa(action string) string {
	switch action {
	case "confirm":
		return "dikonfirmasi"
	case "process":
		return "diproses"
	case "ship":
		return "dikirim"
	case "complete":
		return "diselesaikan"
	case "cancel":
		return "dibatalkan"
	case "mark_paid":
		return "ditandai lunas"
	case "refund":
		return "direfund"
	default:
		return "diubah"
	}
}

// buyerStatusEmailCopy returns subject + plain-body untuk notifikasi
// status pesanan ke pembeli. Wording sengaja singkat dan ramah agar
// gak terasa spam.
func buyerStatusEmailCopy(action, storeName, orderNumber, cancelReason, refundReason string) (subject, intro string) {
	switch action {
	case "confirm":
		return "Pesanan #" + orderNumber + " dikonfirmasi",
			"Kabar baik! Pesanan kamu sudah dikonfirmasi oleh " + storeName +
				". Penjual akan segera memproses pesananmu."
	case "process":
		return "Pesanan #" + orderNumber + " sedang disiapkan",
			"Pesanan kamu di " + storeName + " sedang disiapkan untuk dikirim."
	case "ship":
		return "Pesanan #" + orderNumber + " sudah dikirim",
			"Pesanan kamu sudah dikirim oleh " + storeName +
				". Cek detail kurir dan nomor resi di halaman pesananmu."
	case "complete":
		return "Pesanan #" + orderNumber + " selesai",
			"Pesanan kamu di " + storeName + " sudah selesai. Terima kasih sudah belanja!"
	case "cancel":
		base := "Pesanan kamu di " + storeName + " dibatalkan."
		if r := strings.TrimSpace(cancelReason); r != "" {
			base += " Alasan: " + r
		}
		return "Pesanan #" + orderNumber + " dibatalkan", base
	case "mark_paid":
		return "Pembayaran pesanan #" + orderNumber + " diterima",
			"Pembayaran kamu untuk pesanan di " + storeName +
				" sudah dikonfirmasi. Penjual akan segera memproses pesananmu."
	case "refund":
		base := "Pesanan kamu di " + storeName + " di-refund."
		if r := strings.TrimSpace(refundReason); r != "" {
			base += " Alasan: " + r
		}
		return "Refund pesanan #" + orderNumber, base
	default:
		return "", ""
	}
}

// sendBuyerStatusEmail mengirim notifikasi status pesanan ke email
// pembeli kalau mereka isi saat checkout. No-op kalau email kosong /
// mailer tidak dikonfigurasi / action di luar daftar copy yang
// didukung. Mailer.Send sendiri async — pemanggil tidak terblok.
func (h *OrderHandler) sendBuyerStatusEmail(
	store *repository.Store,
	order *repository.Order,
	action, cancelReason, refundReason string,
) {
	if h.mailer == nil || !h.mailer.Configured() {
		return
	}
	to := strings.TrimSpace(order.CustomerEmail)
	if to == "" {
		return
	}
	subject, intro := buyerStatusEmailCopy(action, store.Name, order.OrderNumber, cancelReason, refundReason)
	if subject == "" {
		return
	}
	orderURL := strings.TrimRight(h.webOrigin, "/") +
		"/" + store.Slug + "/order/" + order.OrderNumber
	greeting := "Halo " + order.CustomerName + "!"
	if strings.TrimSpace(order.CustomerName) == "" {
		greeting = "Halo!"
	}

	text := greeting + "\n\n" + intro +
		"\n\nLihat status & detail pesanan: " + orderURL +
		"\n\n— Tim " + store.Name
	html := buildBuyerStatusHTML(greeting, intro, orderURL, store.Name)

	h.mailer.Send(email.Message{
		To:       to,
		ToName:   order.CustomerName,
		Subject:  subject,
		Text:     text,
		HTML:     html,
		Category: "order_status",
	})
}

// buildBuyerStatusHTML — pakai chrome SellOn (email.WrapHTML) supaya
// style konsisten dengan email transaksional lain (login, order
// notifications, dll): outer table abu-abu, card putih shadow, "SellOn"
// wordmark di header, footer kecil. Tombol CTA pakai warna brand
// #10b981 yang sama dengan email lain.
func buildBuyerStatusHTML(greeting, intro, orderURL, _ string) string {
	g := html.EscapeString(greeting)
	i := html.EscapeString(intro)
	u := html.EscapeString(orderURL)
	body := `
<h1 style="margin:0 0 12px;font-size:18px;font-weight:600;color:#0f172a;">` + g + `</h1>
<p style="margin:0 0 24px;font-size:15px;line-height:1.6;color:#334155;">` + i + `</p>
<p style="margin:0 0 8px;">
  <a href="` + u + `" style="display:inline-block;background:#10b981;color:#fff;padding:12px 22px;border-radius:8px;text-decoration:none;font-weight:600;">Lihat Status Pesanan</a>
</p>
<p style="margin:16px 0 0;font-size:12px;color:#64748b;">Atau buka link ini di browser:<br>
  <a href="` + u + `" style="color:#10b981;text-decoration:none;word-break:break-all;">` + u + `</a>
</p>`
	return email.WrapHTML(body)
}

type notesReq struct {
	SellerNotes string `json:"seller_notes"`
}

// PATCH /api/v1/orders/{id}/notes
func (h *OrderHandler) UpdateNotes(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req notesReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if err := h.orders.SetSellerNotes(r.Context(), store.ID, id, req.SellerNotes); err != nil {
		h.logger.Error("update notes", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal simpan catatan")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "order.notes_updated",
		EntityType: "order",
		EntityID:   id.String(),
		Summary:    "Update catatan internal pesanan",
		Metadata:   map[string]any{"has_notes": req.SellerNotes != ""},
	})
	response.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *OrderHandler) storeFor(r *http.Request) (*repository.Store, error) {
	uid, _ := auth.UserIDFromContext(r.Context())
	return h.stores.FindByOwnerID(r.Context(), uid)
}

type waLogReq struct {
	// Template key yang dipilih seller di UI: "order_confirmation",
	// "payment_link", atau "shipping_update". Determines audit action +
	// summary verb.
	Template string `json:"template"`
	// Pesan WA hasil fill template di FE — disimpan ke metadata supaya
	// admin/seller bisa lihat persis apa yang dikirim ke pembeli.
	Message string `json:"message"`
	// Tujuan nomor WA (display-only di metadata).
	Recipient string `json:"recipient"`
}

// POST /api/v1/orders/{id}/wa-log
//
// Catat pengiriman WhatsApp manual (tombol "Konfirmasi Pesanan" / "Kirim
// Link Pembayaran" / "Kirim Update Resi" di halaman detail order). Tidak
// benar-benar mengirim pesan — WA dibuka via `wa.me` link di browser
// pembeli; endpoint ini hanya record audit log supaya seller / admin
// bisa lihat di tab Aktivitas apa yang sudah dikirim.
func (h *OrderHandler) LogWASend(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req waLogReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Template = strings.TrimSpace(req.Template)
	req.Message = strings.TrimSpace(req.Message)

	templateLabel, ok := waTemplateLabel(req.Template)
	if !ok {
		response.Error(w, http.StatusBadRequest, "template tidak dikenal")
		return
	}
	if req.Message == "" {
		response.Error(w, http.StatusBadRequest, "message wajib diisi")
		return
	}

	// Verify order exists and belongs to this store before logging.
	order, err := h.orders.FindByID(r.Context(), store.ID, id)
	if err != nil {
		if errors.Is(err, repository.ErrOrderNotFound) {
			response.Error(w, http.StatusNotFound, "pesanan tidak ditemukan")
			return
		}
		h.logger.Error("wa log find order", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "order.wa_sent." + req.Template,
		EntityType: "order",
		EntityID:   order.ID.String(),
		Summary:    "Kirim WA " + templateLabel + " untuk pesanan #" + order.OrderNumber,
		Metadata: map[string]any{
			"order_number": order.OrderNumber,
			"template":     req.Template,
			"recipient":    req.Recipient,
			"message":      req.Message,
		},
	})

	response.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func waTemplateLabel(key string) (string, bool) {
	switch key {
	case "order_confirmation":
		return "Konfirmasi Pesanan", true
	case "payment_link":
		return "Link Pembayaran", true
	case "shipping_update":
		return "Update Resi", true
	default:
		return "", false
	}
}

// POST /api/v1/orders/{id}/payment-link
//
// Calls Midtrans Snap with the seller's decrypted server key (active env)
// and stores the redirect_url on the order. Idempotent if a URL is already
// stored — returns the cached one (Snap allows reuse for the same order_id
// until expiry).
func (h *OrderHandler) GeneratePaymentLink(w http.ResponseWriter, r *http.Request) {
	store, err := h.storeFor(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}

	order, err := h.orders.FindByID(r.Context(), store.ID, id)
	if errors.Is(err, repository.ErrOrderNotFound) {
		response.Error(w, http.StatusNotFound, "pesanan tidak ditemukan")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	if order.Status == "cancelled" {
		response.Error(w, http.StatusBadRequest, "pesanan dibatalkan, tidak bisa generate link")
		return
	}
	if order.PaymentStatus == "paid" {
		response.Error(w, http.StatusBadRequest, "pesanan sudah lunas")
		return
	}

	// Snap rejects a re-used order_id with HTTP 400, which surfaced as a
	// misleading "Midtrans menolak request" 502 to the seller. The doc comment
	// always promised the cached URL — now it actually returns it.
	if strings.TrimSpace(order.PaymentURL) != "" {
		response.JSON(w, http.StatusOK, map[string]any{
			"payment_url": order.PaymentURL,
			"cached":      true,
		})
		return
	}

	gateway, err := h.gateways.Get(r.Context(), store.ID, "midtrans")
	if errors.Is(err, repository.ErrGatewayNotFound) {
		response.Error(w, http.StatusBadRequest, "konfigurasi Midtrans belum diisi — Pengaturan → Pembayaran")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	encryptedKey := gateway.ServerKeyProdEncrypted
	if len(encryptedKey) == 0 {
		response.Error(w, http.StatusBadRequest,
			"Server Key Midtrans belum diisi")
		return
	}
	keyBytes, err := h.encryptor.Decrypt(encryptedKey)
	if err != nil {
		h.logger.Error("decrypt server key", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal decrypt key")
		return
	}

	items, err := h.orders.ListItems(r.Context(), order.ID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	snapItems := make([]payments.SnapItem, 0, len(items))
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

	snap, err := h.midtrans.CreateSnapTransaction(payments.SnapTransactionInput{
		OrderID:       order.OrderNumber,
		GrossAmount:   order.TotalCents,
		CustomerName:  order.CustomerName,
		CustomerPhone: order.CustomerWhatsApp,
		Items:         snapItems,
		ServerKey:     string(keyBytes),
	})
	if err != nil {
		h.logger.Warn("midtrans snap failed", "err", err, "order", order.OrderNumber)
		response.Error(w, http.StatusBadGateway, "Midtrans menolak request: "+err.Error())
		return
	}

	if err := h.orders.SetPaymentURL(r.Context(), store.ID, order.ID, snap.RedirectURL); err != nil {
		h.logger.Error("save payment url", "err", err)
	}

	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "order.payment_link_generated",
		EntityType: "order",
		EntityID:   order.ID.String(),
		Summary:    "Buat link pembayaran Midtrans untuk #" + order.OrderNumber,
		Metadata: map[string]any{
			"order_number": order.OrderNumber,
		},
	})

	response.JSON(w, http.StatusOK, map[string]any{
		"payment_url": snap.RedirectURL,
		"token":       snap.Token,
	})
}

// isOwnCourier reports whether `courier` names one of the store's own
// shipping rates rather than a national carrier.
//
// Returns false on any lookup failure, which keeps the resi requirement in
// place — the safe direction, since the cost of a wrong "false" is one
// extra field and the cost of a wrong "true" is a buyer with no tracking.
func (h *OrderHandler) isOwnCourier(
	ctx context.Context, storeID uuid.UUID, courier string,
) bool {
	name := strings.ToLower(strings.TrimSpace(courier))
	if name == "" || h.shipRates == nil {
		return false
	}
	rows, err := h.shipRates.ListForStore(ctx, storeID)
	if err != nil {
		h.logger.Error("ship: own-courier lookup", "err", err, "store", storeID)
		return false
	}
	for _, r := range rows {
		if strings.ToLower(strings.TrimSpace(r.Name)) == name {
			return true
		}
	}
	return false
}
