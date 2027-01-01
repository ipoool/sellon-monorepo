package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/sellon/sellon/api/internal/audit"
	"github.com/sellon/sellon/api/internal/auth"
	"github.com/sellon/sellon/api/internal/events"
	"github.com/sellon/sellon/api/internal/pkg/response"
	"github.com/sellon/sellon/api/internal/repository"
	"github.com/sellon/sellon/api/internal/storage"
)

type ProductHandler struct {
	products     *repository.ProductRepo
	variants     *repository.VariantRepo
	stores       *repository.StoreRepo
	subs         *repository.SubscriptionRepo
	plans        *repository.PlanRepo
	bulkJobs     *repository.BulkJobRepo
	discounts    *repository.ProductDiscountRepo
	modifiers    *repository.ModifierRepo
	materials    *repository.MaterialRepo
	categories   *repository.CategoryRepo
	courseVideos *repository.CourseVideoRepo
	storage      storage.Client
	broker       *events.Broker
	audit        *audit.Logger
	logger       *slog.Logger
	// pool buat goroutine background — Context dari request dibuang
	// karena req sudah balas 202 sebelum job selesai. Worker punya
	// context.Background() sendiri yang independen.
	bulkPool *bulkJobRunner
}

func NewProductHandler(
	products *repository.ProductRepo,
	variants *repository.VariantRepo,
	stores *repository.StoreRepo,
	subs *repository.SubscriptionRepo,
	plans *repository.PlanRepo,
	bulkJobs *repository.BulkJobRepo,
	discounts *repository.ProductDiscountRepo,
	modifiers *repository.ModifierRepo,
	materials *repository.MaterialRepo,
	categories *repository.CategoryRepo,
	courseVideos *repository.CourseVideoRepo,
	storageCli storage.Client,
	broker *events.Broker,
	audit *audit.Logger,
	logger *slog.Logger,
) *ProductHandler {
	h := &ProductHandler{
		products: products, variants: variants, stores: stores,
		subs:         subs,
		plans:        plans,
		bulkJobs:     bulkJobs,
		discounts:    discounts,
		modifiers:    modifiers,
		materials:    materials,
		categories:   categories,
		courseVideos: courseVideos,
		storage:      storageCli,
		broker:       broker,
		audit:        audit,
		logger:       logger,
	}
	h.bulkPool = newBulkJobRunner(h)
	return h
}

// quotaCheck returns a non-nil error message string if creating `wantCount`
// new products would exceed the seller's tier limit. Caller surfaces with
// HTTP 402 Payment Required. Uses a bounded existence probe (HasAtLeast)
// so the check stays O(1) as the store grows.
func (h *ProductHandler) quotaCheck(r *http.Request, storeID uuid.UUID, wantCount int) (string, bool) {
	sub, err := h.subs.GetOrCreate(r.Context(), storeID)
	if err != nil {
		// Fail-open on subscription read errors — better to allow the create
		// than to brick the dashboard. Log handled by repo.
		return "", true
	}
	limit := productLimitForSub(sub)
	if limit < 0 {
		return "", true
	}
	// Over the cap iff existing rows >= limit - wantCount + 1.
	threshold := limit - wantCount + 1
	if threshold <= 0 {
		// wantCount alone exceeds the cap — block without even probing.
		return "Limit produk tier " + sub.Plan + " (" + strconv.Itoa(limit) +
			") tidak cukup untuk menambah " + strconv.Itoa(wantCount) +
			" produk. Upgrade ke Pro untuk produk tanpa batas.", false
	}
	over, err := h.products.HasAtLeast(r.Context(), storeID, threshold)
	if err != nil {
		return "", true
	}
	if over {
		return "Limit produk tier " + sub.Plan + " (" + strconv.Itoa(limit) +
			") sudah tercapai. Upgrade ke Pro untuk produk tanpa batas.", false
	}
	return "", true
}

type variantDTO struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	SKU        string `json:"sku"`
	PriceCents int64  `json:"price_cents"`
	Stock      int    `json:"stock"`
	SortOrder  int    `json:"sort_order"`
}

type productDTO struct {
	ID                   string       `json:"id"`
	CategoryID           string       `json:"category_id"`
	Name                 string       `json:"name"`
	Slug                 string       `json:"slug"`
	Description          string       `json:"description"`
	PriceCents           int64        `json:"price_cents"`
	CompareAtPriceCents  int64        `json:"compare_at_price_cents"`
	Stock                int          `json:"stock"`
	LowStockThreshold    int          `json:"low_stock_threshold"`
	WeightG              int          `json:"weight_g"`
	LengthCm             int          `json:"length_cm"`
	WidthCm              int          `json:"width_cm"`
	HeightCm             int          `json:"height_cm"`
	Status               string       `json:"status"`
	PhotoURLs            []string     `json:"photo_urls"`
	HasVariants          bool         `json:"has_variants"`
	IsFeatured           bool         `json:"is_featured"`
	ProductType          string       `json:"product_type"`
	DigitalDeliveryURL   string       `json:"digital_delivery_url"`
	DigitalFileURL       string       `json:"digital_file_url"`
	DigitalInstructions  string       `json:"digital_instructions"`
	PDFPreviewEnabled    bool         `json:"pdf_preview_enabled"`
	PDFPreviewPages      int          `json:"pdf_preview_pages"`
	PDFPreviewURL        string       `json:"pdf_preview_url"`
	PDFPreviewTotalPages int          `json:"pdf_preview_total_pages"`
	GTIN                 string       `json:"gtin"`
	TakeawayEnabled      bool         `json:"takeaway_enabled"`
	TakeawayChargeCents  int64        `json:"takeaway_charge_cents"`
	TakeawayMaterialID   string       `json:"takeaway_material_id"`
	TakeawayMaterialName string       `json:"takeaway_material_name"`
	AccessValidityValue  int          `json:"access_validity_value"`
	AccessValidityUnit   string       `json:"access_validity_unit"`
	DigitalStockLimit    *int         `json:"digital_stock_limit"`
	PreorderEnabled      bool         `json:"preorder_enabled"`
	PreorderCloseDate    string       `json:"preorder_close_date"` // YYYY-MM-DD, "" when off
	PreorderShipDate     string       `json:"preorder_ship_date"`
	Variants             []variantDTO `json:"variants"`
	// VariantsCount + VariantsStock are list-only aggregates so the dashboard
	// "Stok" column can show "N varian · stok M" instead of the parent's
	// stale stock cell. Zero when has_variants=false.
	VariantsCount int              `json:"variants_count"`
	VariantsStock int              `json:"variants_stock"`
	Discounts     []map[string]any `json:"discounts,omitempty"`
	BaseRecipe    []map[string]any `json:"base_recipe,omitempty"`
	Modifiers     []map[string]any `json:"modifiers,omitempty"`
	CourseVideos  []map[string]any `json:"course_videos,omitempty"`
	CreatedAt     string           `json:"created_at"`
}

func courseVideosToDTO(videos []repository.CourseVideo) []map[string]any {
	out := make([]map[string]any, 0, len(videos))
	for _, v := range videos {
		out = append(out, map[string]any{
			"id":             v.ID.String(),
			"title":          v.Title,
			"youtube_url":    v.YouTubeURL,
			"youtube_id":     youtubeID(v.YouTubeURL),
			"description_md": v.DescriptionMD,
			"sort_order":     v.SortOrder,
		})
	}
	return out
}

func modifiersToDTO(groups []repository.ModifierGroup) []map[string]any {
	out := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		opts := make([]map[string]any, 0, len(g.Options))
		for _, o := range g.Options {
			recipe := make([]map[string]any, 0, len(o.Recipe))
			for _, ri := range o.Recipe {
				recipe = append(recipe, map[string]any{
					"material_id":   ri.MaterialID,
					"material_name": ri.MaterialName,
					"base_unit":     ri.BaseUnit,
					"quantity":      ri.Quantity,
				})
			}
			opts = append(opts, map[string]any{
				"id":                o.ID,
				"name":              o.Name,
				"price_delta_cents": o.PriceDeltaCents,
				"recipe":            recipe,
			})
		}
		out = append(out, map[string]any{
			"id":          g.ID,
			"name":        g.Name,
			"selection":   g.Selection,
			"is_required": g.IsRequired,
			"options":     opts,
		})
	}
	return out
}

func uuidPtrString(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func toProductDTO(p *repository.Product, variants []repository.Variant) productDTO {
	categoryID := ""
	if p.CategoryID != nil {
		categoryID = p.CategoryID.String()
	}
	vDTOs := make([]variantDTO, 0, len(variants))
	for _, v := range variants {
		vDTOs = append(vDTOs, variantDTO{
			ID: v.ID.String(), Name: v.Name, SKU: v.SKU,
			PriceCents: v.PriceCents, Stock: v.Stock, SortOrder: v.SortOrder,
		})
	}
	productType := p.ProductType
	if productType == "" {
		productType = "physical"
	}
	return productDTO{
		ID: p.ID.String(), CategoryID: categoryID,
		Name: p.Name, Slug: p.Slug, Description: p.Description,
		PriceCents: p.PriceCents, CompareAtPriceCents: p.CompareAtPriceCents, Stock: p.Stock,
		LowStockThreshold: p.LowStockThreshold,
		WeightG:           p.WeightG, LengthCm: p.LengthCm, WidthCm: p.WidthCm, HeightCm: p.HeightCm,
		Status: p.Status, PhotoURLs: p.PhotoURLs, HasVariants: p.HasVariants,
		IsFeatured:           p.IsFeatured,
		ProductType:          productType,
		DigitalDeliveryURL:   p.DigitalDeliveryURL,
		DigitalFileURL:       p.DigitalFileURL,
		DigitalInstructions:  p.DigitalInstructions,
		PDFPreviewEnabled:    p.PDFPreviewEnabled,
		PDFPreviewPages:      p.PDFPreviewPages,
		PDFPreviewURL:        p.PDFPreviewURL,
		PDFPreviewTotalPages: p.PDFPreviewTotalPages,
		GTIN:                 p.GTIN,
		TakeawayEnabled:      p.TakeawayEnabled,
		TakeawayChargeCents:  p.TakeawayChargeCents,
		TakeawayMaterialID:   uuidPtrString(p.TakeawayMaterialID),
		AccessValidityValue:  p.AccessValidityValue,
		AccessValidityUnit:   p.AccessValidityUnit,
		DigitalStockLimit:    p.DigitalStockLimit,
		PreorderEnabled:      p.PreorderEnabled,
		PreorderCloseDate:    dateOnly(p.PreorderCloseDate),
		PreorderShipDate:     dateOnly(p.PreorderShipDate),
		Variants:             vDTOs,
		CreatedAt:            p.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *ProductHandler) requireStore(r *http.Request) (*repository.Store, error) {
	uid, _ := auth.UserIDFromContext(r.Context())
	return h.stores.FindByOwnerID(r.Context(), uid)
}

// GET /api/v1/products
func (h *ProductHandler) List(w http.ResponseWriter, r *http.Request) {
	store, err := h.requireStore(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit == 0 {
		limit = 50
	}
	offset, _ := strconv.Atoi(q.Get("offset"))

	items, total, err := h.products.List(r.Context(), repository.ListProductsFilter{
		StoreID: store.ID,
		Search:  strings.TrimSpace(q.Get("q")),
		Status:  q.Get("status"),
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		h.logger.Error("list products", "err", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	// Roll up variant count + stock per product in one query so the list
	// "Stok" column reflects per-variant edits (BUG-002). Falls back silently
	// to zero on error — the parent stock + count of 0 still renders.
	ids := make([]uuid.UUID, 0, len(items))
	for i := range items {
		if items[i].HasVariants {
			ids = append(ids, items[i].ID)
		}
	}
	aggs, err := h.variants.AggregateByProducts(r.Context(), ids)
	if err != nil {
		h.logger.Error("aggregate variants for list", "err", err)
		aggs = map[uuid.UUID]repository.VariantAggregate{}
	}

	// POS asks for the full variant rows inline (include_variants=1) so the
	// offline catalog cache holds everything — the cashier can open the variant
	// picker with no network. One batch query, only for has_variants products.
	var variantsByProduct map[uuid.UUID][]repository.Variant
	if q.Get("include_variants") == "1" || q.Get("include_variants") == "true" {
		variantsByProduct, err = h.variants.ListByProducts(r.Context(), ids)
		if err != nil {
			h.logger.Error("list variants for products", "err", err)
			variantsByProduct = map[uuid.UUID][]repository.Variant{}
		}
	}

	// Batch-load active tier discounts in one query so POS can auto-apply
	// without N+1 round trips.
	productIDs := make([]uuid.UUID, 0, len(items))
	for i := range items {
		productIDs = append(productIDs, items[i].ID)
	}
	activeDiscounts, _ := h.discounts.ListActiveForProducts(r.Context(), productIDs)
	// Batch-load modifier groups so the POS grid can show option pickers
	// without per-product round trips.
	modsByProduct, _ := h.modifiers.GetForProducts(r.Context(), productIDs)
	// Batch-load take-away packaging material names so POS can label the
	// charge line without per-product round trips.
	matIDs := make([]uuid.UUID, 0)
	for i := range items {
		if items[i].TakeawayMaterialID != nil {
			matIDs = append(matIDs, *items[i].TakeawayMaterialID)
		}
	}
	matNames, _ := h.materials.NamesByIDs(r.Context(), store.ID, matIDs)

	out := make([]productDTO, 0, len(items))
	for i := range items {
		// List view omits variants by default (N+1 avoidance); callers needing
		// them either use GET /products/{id} or pass include_variants=1 (POS).
		var v []repository.Variant
		if variantsByProduct != nil {
			v = variantsByProduct[items[i].ID]
		}
		dto := toProductDTO(&items[i], v)
		if agg, ok := aggs[items[i].ID]; ok {
			dto.VariantsCount = agg.Count
			dto.VariantsStock = agg.StockTotal
		}
		if ds := activeDiscounts[items[i].ID]; len(ds) > 0 {
			dto.Discounts = discountsToDTO(ds)
		}
		if mg := modsByProduct[items[i].ID]; len(mg) > 0 {
			dto.Modifiers = modifiersToDTO(mg)
		}
		if items[i].TakeawayMaterialID != nil {
			dto.TakeawayMaterialName = matNames[*items[i].TakeawayMaterialID]
		}
		out = append(out, dto)
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"products": out, "total": total,
	})
}

// GET /api/v1/products/{id}
func (h *ProductHandler) Get(w http.ResponseWriter, r *http.Request) {
	store, err := h.requireStore(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	p, err := h.products.FindByID(r.Context(), store.ID, id)
	if errors.Is(err, repository.ErrProductNotFound) {
		response.Error(w, http.StatusNotFound, "produk tidak ditemukan")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	variants, _ := h.variants.ListByProduct(r.Context(), p.ID)
	discounts, _ := h.discounts.ListByProduct(r.Context(), p.ID)
	baseRecipe, _ := h.modifiers.GetBaseRecipe(r.Context(), p.ID)
	groups, _ := h.modifiers.GetForProduct(r.Context(), p.ID)
	dto := toProductDTO(p, variants)
	dto.Discounts = discountsToDTO(discounts)
	dto.BaseRecipe = baseRecipeToDTO(baseRecipe)
	dto.Modifiers = modifiersToDTO(groups)
	if p.ProductType == "course" {
		videos, _ := h.courseVideos.ListByProduct(r.Context(), p.ID)
		dto.CourseVideos = courseVideosToDTO(videos)
	}
	if p.TakeawayMaterialID != nil {
		if names, err := h.materials.NamesByIDs(r.Context(), store.ID, []uuid.UUID{*p.TakeawayMaterialID}); err == nil {
			dto.TakeawayMaterialName = names[*p.TakeawayMaterialID]
		}
	}
	response.JSON(w, http.StatusOK, map[string]any{"product": dto})
}

func baseRecipeToDTO(items []repository.RecipeItemDetail) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, map[string]any{
			"material_id":   it.MaterialID,
			"material_name": it.MaterialName,
			"base_unit":     it.BaseUnit,
			"quantity":      it.Quantity,
		})
	}
	return out
}

// SetModifiers batch-replaces a product's base recipe (Sprint 2). Modifier
// groups/options follow in a later sprint and will extend this endpoint.
func (h *ProductHandler) SetModifiers(w http.ResponseWriter, r *http.Request) {
	store, err := h.requireStore(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := h.products.FindByID(r.Context(), store.ID, id); err != nil {
		response.Error(w, http.StatusNotFound, "produk tidak ditemukan")
		return
	}
	var body struct {
		BaseRecipe []struct {
			MaterialID string `json:"material_id"`
			Quantity   int64  `json:"quantity"`
		} `json:"base_recipe"`
		Groups []struct {
			Name       string `json:"name"`
			Selection  string `json:"selection"`
			IsRequired bool   `json:"is_required"`
			Options    []struct {
				Name            string `json:"name"`
				PriceDeltaCents int64  `json:"price_delta_cents"`
				Recipe          []struct {
					MaterialID string `json:"material_id"`
					Quantity   int64  `json:"quantity"`
				} `json:"recipe"`
			} `json:"options"`
		} `json:"groups"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	items := make([]repository.RecipeItem, 0, len(body.BaseRecipe))
	for _, it := range body.BaseRecipe {
		mid, perr := uuid.Parse(it.MaterialID)
		if perr != nil || it.Quantity <= 0 {
			continue
		}
		items = append(items, repository.RecipeItem{MaterialID: mid, Quantity: it.Quantity})
	}
	if err := h.modifiers.ReplaceBaseRecipe(r.Context(), store.ID, id, items); err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	groups := make([]repository.ModifierGroupInput, 0, len(body.Groups))
	for _, g := range body.Groups {
		gi := repository.ModifierGroupInput{
			Name: g.Name, Selection: g.Selection, IsRequired: g.IsRequired,
		}
		for _, o := range g.Options {
			oi := repository.ModifierOptionInput{
				Name: o.Name, PriceDeltaCents: o.PriceDeltaCents,
			}
			for _, ri := range o.Recipe {
				mid, perr := uuid.Parse(ri.MaterialID)
				if perr != nil || ri.Quantity <= 0 {
					continue
				}
				oi.Recipe = append(oi.Recipe, repository.RecipeItem{MaterialID: mid, Quantity: ri.Quantity})
			}
			gi.Options = append(gi.Options, oi)
		}
		groups = append(groups, gi)
	}
	if err := h.modifiers.ReplaceModifierGroups(r.Context(), store.ID, id, groups); err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action: "product.modifiers_updated", EntityType: "product", EntityID: id.String(),
		Summary: "Update resep & opsi produk",
	})
	response.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func discountsToDTO(discounts []repository.ProductDiscount) []map[string]any {
	out := make([]map[string]any, 0, len(discounts))
	for _, d := range discounts {
		out = append(out, map[string]any{
			"id":             d.ID,
			"min_quantity":   d.MinQuantity,
			"discount_type":  d.DiscountType,
			"discount_value": d.DiscountValue,
			"starts_at":      d.StartsAt,
			"ends_at":        d.EndsAt,
			"is_active":      d.IsActive,
		})
	}
	return out
}

// SetDiscounts batch-replaces tier discounts for a product.
func (h *ProductHandler) SetDiscounts(w http.ResponseWriter, r *http.Request) {
	store, err := h.requireStore(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	// Verify product belongs to this store.
	if _, err := h.products.FindByID(r.Context(), store.ID, id); err != nil {
		response.Error(w, http.StatusNotFound, "produk tidak ditemukan")
		return
	}
	var body struct {
		Discounts []struct {
			MinQuantity   int     `json:"min_quantity"`
			DiscountType  string  `json:"discount_type"`
			DiscountValue int64   `json:"discount_value"`
			StartsAt      *string `json:"starts_at"`
			EndsAt        *string `json:"ends_at"`
			IsActive      bool    `json:"is_active"`
		} `json:"discounts"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	inputs := make([]repository.ProductDiscountInput, 0, len(body.Discounts))
	for _, d := range body.Discounts {
		in := repository.ProductDiscountInput{
			MinQuantity:   d.MinQuantity,
			DiscountType:  d.DiscountType,
			DiscountValue: d.DiscountValue,
			IsActive:      d.IsActive,
		}
		if d.StartsAt != nil && *d.StartsAt != "" {
			if t, err := time.Parse(time.RFC3339, *d.StartsAt); err == nil {
				in.StartsAt = &t
			}
		}
		if d.EndsAt != nil && *d.EndsAt != "" {
			if t, err := time.Parse(time.RFC3339, *d.EndsAt); err == nil {
				in.EndsAt = &t
			}
		}
		inputs = append(inputs, in)
	}
	if err := h.discounts.Replace(r.Context(), id, inputs); err != nil {
		response.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action: "product.discounts_updated", EntityType: "product", EntityID: id.String(),
		Summary: "Update tier diskon produk",
	})
	response.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

type variantInput struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	SKU        string `json:"sku"`
	PriceCents int64  `json:"price_cents"`
	Stock      int    `json:"stock"`
}

type productInput struct {
	CategoryID          string   `json:"category_id"`
	Name                string   `json:"name"`
	Slug                string   `json:"slug"`
	Description         string   `json:"description"`
	PriceCents          int64    `json:"price_cents"`
	CompareAtPriceCents int64    `json:"compare_at_price_cents"`
	Stock               int      `json:"stock"`
	LowStockThreshold   int      `json:"low_stock_threshold"`
	WeightG             int      `json:"weight_g"`
	LengthCm            int      `json:"length_cm"`
	WidthCm             int      `json:"width_cm"`
	HeightCm            int      `json:"height_cm"`
	Status              string   `json:"status"`
	PhotoURLs           []string `json:"photo_urls"`
	IsFeatured          bool     `json:"is_featured"`
	ProductType         string   `json:"product_type"` // "physical" | "digital"
	DigitalDeliveryURL  string   `json:"digital_delivery_url"`
	DigitalFileURL      string   `json:"digital_file_url"`
	DigitalInstructions string   `json:"digital_instructions"`
	GTIN                string   `json:"gtin"`
	TakeawayEnabled     bool     `json:"takeaway_enabled"`
	TakeawayChargeCents int64    `json:"takeaway_charge_cents"`
	TakeawayMaterialID  string   `json:"takeaway_material_id"`
	AccessValidityValue int      `json:"access_validity_value"`
	AccessValidityUnit  string   `json:"access_validity_unit"`
	DigitalStockLimit   *int     `json:"digital_stock_limit"`
	// Pre-order (physical only): WIB calendar days as YYYY-MM-DD.
	PreorderEnabled   bool   `json:"preorder_enabled"`
	PreorderCloseDate string `json:"preorder_close_date"`
	PreorderShipDate  string `json:"preorder_ship_date"`
	// PDF preview of the uploaded deliverable (digital only). Pages is how
	// many leading pages a buyer may read before paying.
	PDFPreviewEnabled bool               `json:"pdf_preview_enabled"`
	PDFPreviewPages   int                `json:"pdf_preview_pages"`
	Variants          []variantInput     `json:"variants"`
	CourseVideos      []courseVideoInput `json:"course_videos"`
}

type courseVideoInput struct {
	Title         string `json:"title"`
	YouTubeURL    string `json:"youtube_url"`
	DescriptionMD string `json:"description_md"`
}

// youtubeID extracts the 11-char video id from the common YouTube URL forms
// (youtu.be/, watch?v=, embed/, shorts/, live/) or a bare pasted id. Returns ""
// when the input isn't a recognizable YouTube reference.
var (
	ytIDRe   = regexp.MustCompile(`(?:youtu\.be/|youtube\.com/(?:watch\?(?:.*&)?v=|embed/|shorts/|live/))([A-Za-z0-9_-]{11})`)
	ytBareRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
)

func youtubeID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if ytBareRe.MatchString(raw) {
		return raw
	}
	if m := ytIDRe.FindStringSubmatch(raw); len(m) == 2 {
		return m[1]
	}
	return ""
}

// cleanCourseVideos normalizes the submitted course videos: it skips rows
// without a valid YouTube reference and rewrites youtube_url to the canonical
// watch URL (so the buyer viewer can reliably extract the id to embed). Pure —
// safe to call from both sanitize() (count check) and the create/update path.
func (in productInput) cleanCourseVideos() []repository.CourseVideoInput {
	out := make([]repository.CourseVideoInput, 0, len(in.CourseVideos))
	for _, v := range in.CourseVideos {
		id := youtubeID(v.YouTubeURL)
		if id == "" {
			continue
		}
		out = append(out, repository.CourseVideoInput{
			Title:         strings.TrimSpace(v.Title),
			YouTubeURL:    "https://www.youtube.com/watch?v=" + id,
			DescriptionMD: strings.TrimSpace(v.DescriptionMD),
		})
	}
	return out
}

// randomSlugSuffix returns a short random hex string used to build a fallback
// slug when the product name normalizes to nothing.
func randomSlugSuffix() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failing is effectively fatal, but a timestamp-derived
		// suffix still keeps the slug unique enough to insert.
		return strconv.FormatInt(time.Now().UnixNano()%100000000, 16)
	}
	return hex.EncodeToString(b[:])
}

func (in productInput) sanitize() (repository.SaveProductInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return repository.SaveProductInput{}, errors.New("nama wajib")
	}
	if in.Slug == "" {
		in.Slug = sanitizeSlug(in.Name)
	} else {
		in.Slug = sanitizeSlug(in.Slug)
	}
	if in.Slug == "" {
		// A name with no [a-z0-9] runes (CJK, emoji, punctuation-only)
		// normalizes to "". An empty slug yields an unreachable storefront URL
		// and the SECOND such product 500s on the unique (store_id, slug)
		// index — so fall back to a random but valid slug. The bulk importer
		// already rejects this case outright.
		in.Slug = "produk-" + randomSlugSuffix()
	}
	if in.PriceCents < 0 || in.Stock < 0 {
		return repository.SaveProductInput{}, errors.New("harga dan stok tidak boleh negatif")
	}
	// Harga coret. 0 turns it off; anything else has to be an actual
	// discount. Storing a value at or below the real price would render a
	// struck-through number that is not a saving — misleading to the buyer
	// and confusing to the seller, who would see their input silently
	// ignored by the display rule.
	if in.CompareAtPriceCents < 0 {
		return repository.SaveProductInput{}, errors.New("harga sebelum diskon tidak boleh negatif")
	}
	if in.CompareAtPriceCents > 0 && in.CompareAtPriceCents <= in.PriceCents {
		return repository.SaveProductInput{},
			errors.New("harga sebelum diskon harus lebih besar dari harga jual")
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "inactive" && in.Status != "sold_out" {
		return repository.SaveProductInput{}, errors.New("status invalid")
	}
	if len(in.PhotoURLs) > 5 {
		in.PhotoURLs = in.PhotoURLs[:5]
	}
	if in.PhotoURLs == nil {
		in.PhotoURLs = []string{}
	}

	var categoryID *uuid.UUID
	if strings.TrimSpace(in.CategoryID) != "" {
		parsed, err := uuid.Parse(in.CategoryID)
		if err != nil {
			return repository.SaveProductInput{}, errors.New("category_id invalid")
		}
		categoryID = &parsed
	}

	if in.LowStockThreshold < 0 {
		in.LowStockThreshold = 0
	}

	// GTIN (barcode): optional. Sellers often paste with spaces/dashes, so we
	// strip those, then require 8–14 digits (covers GTIN-8/12/13/14).
	gtin := strings.TrimSpace(in.GTIN)
	if gtin != "" {
		var b strings.Builder
		for _, ch := range gtin {
			if ch == ' ' || ch == '-' {
				continue
			}
			if ch < '0' || ch > '9' {
				return repository.SaveProductInput{}, errors.New("GTIN hanya boleh berisi angka")
			}
			b.WriteRune(ch)
		}
		gtin = b.String()
		if l := len(gtin); l < 8 || l > 14 {
			return repository.SaveProductInput{}, errors.New("GTIN harus 8–14 digit (mis. EAN-13 atau UPC)")
		}
	}

	// Take-away packaging config. Charge can't be negative; material is
	// optional (only consumed when set). Cross-tenant safety is enforced at
	// order time (consume scoped by store_id).
	var takeawayMaterialID *uuid.UUID
	if strings.TrimSpace(in.TakeawayMaterialID) != "" {
		parsed, err := uuid.Parse(in.TakeawayMaterialID)
		if err != nil {
			return repository.SaveProductInput{}, errors.New("takeaway_material_id invalid")
		}
		takeawayMaterialID = &parsed
	}
	if in.TakeawayChargeCents < 0 {
		in.TakeawayChargeCents = 0
	}

	productType := strings.ToLower(strings.TrimSpace(in.ProductType))
	switch productType {
	case "digital", "course":
		// valid non-physical types
	default:
		productType = "physical"
	}

	if productType == "digital" {
		// At least one delivery channel required (URL, file, or
		// instructions) — otherwise the buyer's download page would
		// show nothing useful.
		hasURL := strings.TrimSpace(in.DigitalDeliveryURL) != ""
		hasFile := strings.TrimSpace(in.DigitalFileURL) != ""
		hasInstr := strings.TrimSpace(in.DigitalInstructions) != ""
		if !hasURL && !hasFile && !hasInstr {
			return repository.SaveProductInput{}, errors.New(
				"produk digital butuh minimal salah satu dari: link, file upload, atau instruksi pengiriman")
		}
	}

	if productType == "course" {
		// A course needs at least one valid video; digital_* channels are
		// unused (content comes from course_videos + the OTP-gated viewer).
		if len(in.cleanCourseVideos()) == 0 {
			return repository.SaveProductInput{}, errors.New(
				"produk kursus butuh minimal satu video dengan link YouTube yang valid")
		}
		in.DigitalDeliveryURL = ""
		in.DigitalFileURL = ""
		in.DigitalInstructions = ""
	}

	if productType == "digital" || productType == "course" {
		// Stock + physical dimensions are meaningless for non-physical
		// products; zero them so the stock-decrement / shipping paths
		// (short-circuited by product_type) keep sane DB values.
		in.Stock = 0
		in.WeightG = 0
		in.LengthCm = 0
		in.WidthCm = 0
		in.HeightCm = 0
	}

	// Access validity ("masa aktif"): only courses expose a control today.
	// Default is lifetime (no expiry); a week/month/year unit caps access to a
	// positive range. Anything unrecognized collapses to lifetime so we never
	// store a half-set validity.
	validityValue := 0
	validityUnit := "lifetime"
	if productType == "course" {
		switch strings.ToLower(strings.TrimSpace(in.AccessValidityUnit)) {
		case "week", "month", "year":
			v := in.AccessValidityValue
			if v < 1 {
				v = 1
			}
			if v > 999 {
				v = 999
			}
			validityValue = v
			validityUnit = strings.ToLower(strings.TrimSpace(in.AccessValidityUnit))
		}
	}

	// Non-physical sales cap ("limit"/kuota): nil = unlimited. Only digital +
	// course use it (physical products cap via real stock). A provided value is
	// clamped to a sane non-negative range; 0 means currently sold out.
	var stockLimit *int
	if productType == "digital" || productType == "course" {
		if in.DigitalStockLimit != nil {
			v := *in.DigitalStockLimit
			if v < 0 {
				v = 0
			}
			if v > 1_000_000 {
				v = 1_000_000
			}
			stockLimit = &v
		}
	}

	// Pre-order is about a parcel leaving on a date, so only physical products
	// can carry it. Switched off means both dates are cleared.
	preorder := in.PreorderEnabled && productType == "physical"
	var preorderClose, preorderShip *time.Time
	if preorder {
		var err error
		preorderClose, preorderShip, err = parsePreorderDates(in.PreorderCloseDate, in.PreorderShipDate)
		if err != nil {
			return repository.SaveProductInput{}, err
		}
	}

	return repository.SaveProductInput{
		CategoryID: categoryID,
		Name:       in.Name, Slug: in.Slug, Description: in.Description,
		PriceCents: in.PriceCents, CompareAtPriceCents: in.CompareAtPriceCents, Stock: in.Stock,
		LowStockThreshold: in.LowStockThreshold,
		WeightG:           in.WeightG, LengthCm: in.LengthCm, WidthCm: in.WidthCm, HeightCm: in.HeightCm,
		Status: in.Status, PhotoURLs: in.PhotoURLs,
		IsFeatured:          in.IsFeatured,
		ProductType:         productType,
		DigitalDeliveryURL:  strings.TrimSpace(in.DigitalDeliveryURL),
		DigitalFileURL:      strings.TrimSpace(in.DigitalFileURL),
		DigitalInstructions: strings.TrimSpace(in.DigitalInstructions),
		GTIN:                gtin,
		TakeawayEnabled:     in.TakeawayEnabled,
		TakeawayChargeCents: in.TakeawayChargeCents,
		TakeawayMaterialID:  takeawayMaterialID,
		AccessValidityValue: validityValue,
		AccessValidityUnit:  validityUnit,
		DigitalStockLimit:   stockLimit,
		PreorderEnabled:     preorder,
		PreorderCloseDate:   preorderClose,
		PreorderShipDate:    preorderShip,
	}, nil
}

// POST /api/v1/products
func (h *ProductHandler) Create(w http.ResponseWriter, r *http.Request) {
	store, err := h.requireStore(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	var in productInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	saveIn, err := in.sanitize()
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	saveIn.StoreID = store.ID

	if msg, ok := h.quotaCheck(r, store.ID, 1); !ok {
		response.Error(w, http.StatusPaymentRequired, msg)
		return
	}

	// Documented invariant: non-physical products have no variants. sanitize()
	// already zeroes stock/dimensions; variants live outside SaveProductInput,
	// so drop them here (the form hides the control — the API must too).
	if saveIn.ProductType != "physical" {
		in.Variants = nil
	}

	p, err := h.products.Create(r.Context(), saveIn)
	if err != nil {
		h.logger.Error("create product", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal simpan (slug mungkin duplikat)")
		return
	}
	if err := h.syncVariants(r, p, in.Variants); err != nil {
		h.logger.Error("sync variants on create", "err", err)
	}
	if p.ProductType == "course" {
		if err := h.courseVideos.ReplaceForProduct(r.Context(), p.ID, in.cleanCourseVideos()); err != nil {
			h.logger.Error("sync course videos on create", "err", err)
		}
	}
	previewWarning := h.syncPDFPreview(r.Context(), store.ID, p, in.PDFPreviewEnabled, in.PDFPreviewPages)
	variants, _ := h.variants.ListByProduct(r.Context(), p.ID)
	// Re-fetch product to pick up has_variants flag mutation
	p2, _ := h.products.FindByID(r.Context(), store.ID, p.ID)
	if p2 != nil {
		p = p2
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "product.created",
		EntityType: "product",
		EntityID:   p.ID.String(),
		Summary:    "Tambah produk " + p.Name,
		Metadata: map[string]any{
			"product_name": p.Name,
			"slug":         p.Slug,
			"price_cents":  p.PriceCents,
			"stock":        p.Stock,
			"status":       p.Status,
		},
	})
	response.JSON(w, http.StatusCreated, map[string]any{
		"product":             toProductDTO(p, variants),
		"pdf_preview_warning": previewWarning,
	})
}

// PUT /api/v1/products/{id}
func (h *ProductHandler) Update(w http.ResponseWriter, r *http.Request) {
	store, err := h.requireStore(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in productInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	saveIn, err := in.sanitize()
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	saveIn.StoreID = store.ID

	// Product type is immutable after create. Switching a course to another
	// type would wipe its course_videos (ReplaceForProduct(nil)) while buyers
	// still hold valid access tokens — an unrecoverable data loss triggerable
	// from the API even though the FE locks the control.
	existing, err := h.products.FindByID(r.Context(), store.ID, id)
	if errors.Is(err, repository.ErrProductNotFound) {
		response.Error(w, http.StatusNotFound, "produk tidak ditemukan")
		return
	}
	if err != nil {
		h.logger.Error("update product: load existing", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal update")
		return
	}
	if existing.ProductType != saveIn.ProductType {
		response.Error(w, http.StatusConflict, "tipe produk tidak bisa diubah setelah dibuat")
		return
	}
	if saveIn.ProductType != "physical" {
		in.Variants = nil
	}

	p, err := h.products.Update(r.Context(), id, saveIn)
	if errors.Is(err, repository.ErrProductNotFound) {
		response.Error(w, http.StatusNotFound, "produk tidak ditemukan")
		return
	}
	if err != nil {
		h.logger.Error("update product", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal update")
		return
	}
	if err := h.syncVariants(r, p, in.Variants); err != nil {
		h.logger.Error("sync variants on update", "err", err)
	}
	// Replace course videos when course. The else-branch is now only a
	// no-op cleanup for legacy/stray rows — the type can't change anymore
	// (409 above), so it can no longer destroy a live course's content.
	if p.ProductType == "course" {
		if err := h.courseVideos.ReplaceForProduct(r.Context(), p.ID, in.cleanCourseVideos()); err != nil {
			h.logger.Error("sync course videos on update", "err", err)
		}
	} else {
		_ = h.courseVideos.ReplaceForProduct(r.Context(), p.ID, nil)
	}
	previewWarning := h.syncPDFPreview(r.Context(), store.ID, p, in.PDFPreviewEnabled, in.PDFPreviewPages)
	variants, _ := h.variants.ListByProduct(r.Context(), p.ID)
	p2, _ := h.products.FindByID(r.Context(), store.ID, p.ID)
	if p2 != nil {
		p = p2
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "product.updated",
		EntityType: "product",
		EntityID:   p.ID.String(),
		Summary:    "Update produk " + p.Name,
		Metadata: map[string]any{
			"product_name": p.Name,
			"price_cents":  p.PriceCents,
			"stock":        p.Stock,
			"status":       p.Status,
		},
	})
	response.JSON(w, http.StatusOK, map[string]any{
		"product":             toProductDTO(p, variants),
		"pdf_preview_warning": previewWarning,
	})
}

// syncVariants runs ReplaceForProduct with sanitized inputs. nil/empty
// variants array clears any existing variants and sets has_variants=false.
func (h *ProductHandler) syncVariants(r *http.Request, p *repository.Product, inputs []variantInput) error {
	clean := make([]repository.VariantInput, 0, len(inputs))
	for i, in := range inputs {
		name := strings.TrimSpace(in.Name)
		if name == "" {
			continue
		}
		clean = append(clean, repository.VariantInput{
			ID: in.ID, Name: name, SKU: strings.TrimSpace(in.SKU),
			PriceCents: in.PriceCents, Stock: in.Stock, SortOrder: i,
		})
	}
	return h.variants.ReplaceForProduct(r.Context(), p.ID, clean)
}

// storagePathsToPurge maps snapshotted product asset URLs (photos +
// digital file) to bucket object paths, dropping every URL that ANOTHER
// product in the store still references.
//
// Duplicate() clones photo_urls / digital_file_url verbatim, so two rows can
// point at the same storage object. Without this filter, deleting either twin
// would strip the survivor's images out of the bucket.
func (h *ProductHandler) storagePathsToPurge(ctx context.Context, storeID uuid.UUID, deletedIDs []uuid.UUID, urls []string) []string {
	if len(urls) == 0 || h.storage == nil || !h.storage.IsConfigured() {
		return nil
	}
	seen := map[string]struct{}{}
	uniq := make([]string, 0, len(urls))
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		uniq = append(uniq, u)
	}
	if len(uniq) == 0 {
		return nil
	}
	stillUsed, err := h.products.StillReferencedURLs(ctx, storeID, deletedIDs, uniq)
	if err != nil {
		// Fail CLOSED: if we can't prove an object is unreferenced, keep it.
		// An orphan file is cheap; nuking a live product's photos is not.
		h.logger.Warn("storage purge probe failed — skipping cleanup",
			"err", err, "store", storeID.String())
		return nil
	}
	paths := make([]string, 0, len(uniq))
	for _, u := range uniq {
		if _, used := stillUsed[u]; used {
			continue
		}
		if objPath := h.storage.PathFromPublicURL(u); objPath != "" {
			paths = append(paths, objPath)
		}
	}
	return paths
}

// POST /api/v1/products/bulk-delete
//
// Body: {"ids": ["uuid1", "uuid2", ...]}. Deletes all products yang
// match `ids` dan milik toko si seller. FE wajib show ConfirmDialog
// dengan typed phrase "DELETE ALL" — backend hanya guard sederhana
// (validasi UUID + ownership). Mengembalikan {deleted: N, failed: N}.
func (h *ProductHandler) BulkDelete(w http.ResponseWriter, r *http.Request) {
	store, err := h.requireStore(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	if len(body.IDs) == 0 {
		response.Error(w, http.StatusBadRequest, "tidak ada produk dipilih")
		return
	}
	if len(body.IDs) > 200 {
		response.Error(w, http.StatusBadRequest, "maksimal 200 produk per bulk delete")
		return
	}
	deleted := 0
	failed := 0
	names := make([]string, 0, len(body.IDs))
	// Kumpulkan semua object path Supabase dari produk yang berhasil
	// dihapus. Storage cleanup dijalankan setelah DB delete selesai
	// agar kalau cleanup gagal (mis. Supabase 5xx) DB tetap konsisten.
	assetURLs := make([]string, 0)
	deletedIDs := make([]uuid.UUID, 0, len(body.IDs))
	for _, raw := range body.IDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			failed++
			continue
		}
		// Capture name + asset URLs before delete (cascade akan hapus
		// rows; URL-nya bukan FK ke storage jadi harus di-snapshot dulu).
		preName := ""
		var preURLs []string
		if existing, _ := h.products.FindByID(r.Context(), store.ID, id); existing != nil {
			preName = existing.Name
			preURLs = append(append([]string{}, existing.PhotoURLs...), existing.DigitalFileURL, existing.PDFPreviewURL)
		}
		if err := h.products.Delete(r.Context(), store.ID, id); err != nil {
			failed++
			continue
		}
		deleted++
		deletedIDs = append(deletedIDs, id)
		if preName != "" {
			names = append(names, preName)
		}
		assetURLs = append(assetURLs, preURLs...)
	}

	// Async storage cleanup — DB sudah committed, gambar yang gagal
	// dihapus jadi orphan tapi tidak break UX. Pakai context.Background
	// karena request ctx bisa cancel saat respons keburu balik. Objects a
	// surviving duplicate still points at are kept (storagePathsToPurge).
	if photoPaths := h.storagePathsToPurge(r.Context(), store.ID, deletedIDs, assetURLs); len(photoPaths) > 0 {
		paths := photoPaths
		go func() {
			if err := h.storage.DeleteObjects(context.Background(), paths); err != nil {
				h.logger.Warn("supabase delete objects (bulk)", "err", err, "count", len(paths))
			}
		}()
	}
	if deleted > 0 {
		h.audit.Log(r.Context(), store.ID, audit.Event{
			Action:     "product.bulk_deleted",
			EntityType: "product",
			Summary:    "Bulk delete produk: " + strconv.Itoa(deleted) + " dihapus",
			Metadata: map[string]any{
				"deleted":       deleted,
				"failed":        failed,
				"product_names": names,
			},
		})
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"deleted": deleted,
		"failed":  failed,
	})
}

// DELETE /api/v1/products/{id}
func (h *ProductHandler) Delete(w http.ResponseWriter, r *http.Request) {
	store, err := h.requireStore(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	// Capture name + photo URLs before delete (cascade akan hapus rows;
	// gambar di Supabase Storage harus di-cleanup manual).
	preName := ""
	var preURLs []string
	if existing, _ := h.products.FindByID(r.Context(), store.ID, id); existing != nil {
		preName = existing.Name
		// digital_file_url is an uploaded object too — it was never cleaned up
		// before, leaking a file per deleted digital product.
		preURLs = append(append([]string{}, existing.PhotoURLs...), existing.DigitalFileURL, existing.PDFPreviewURL)
	}
	if err := h.products.Delete(r.Context(), store.ID, id); err != nil {
		if errors.Is(err, repository.ErrProductNotFound) {
			response.Error(w, http.StatusNotFound, "produk tidak ditemukan")
			return
		}
		response.Error(w, http.StatusInternalServerError, "gagal hapus")
		return
	}
	// Async storage cleanup — gambar yang gagal dihapus jadi orphan
	// tapi tidak block UX. Pakai context.Background karena request ctx
	// bisa cancel saat respons sudah balik. Objects still referenced by a
	// duplicated product are skipped (storagePathsToPurge).
	if paths := h.storagePathsToPurge(r.Context(), store.ID, []uuid.UUID{id}, preURLs); len(paths) > 0 {
		go func() {
			if err := h.storage.DeleteObjects(context.Background(), paths); err != nil {
				h.logger.Warn("supabase delete objects", "err", err, "count", len(paths))
			}
		}()
	}
	summary := "Hapus produk"
	if preName != "" {
		summary = "Hapus produk " + preName
	}
	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "product.deleted",
		EntityType: "product",
		EntityID:   id.String(),
		Summary:    summary,
		Metadata:   map[string]any{"product_name": preName},
	})
	response.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/v1/products/{id}/duplicate — clone a product (incl. variants).
// Name suffix: " (Salinan)"; slug suffix: -salinan / -salinan-2 / -salinan-3
// to avoid the unique (store_id, slug) constraint. Bahasa per project
// convention (BUG-033).
func (h *ProductHandler) Duplicate(w http.ResponseWriter, r *http.Request) {
	store, err := h.requireStore(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	if msg, ok := h.quotaCheck(r, store.ID, 1); !ok {
		response.Error(w, http.StatusPaymentRequired, msg)
		return
	}
	src, err := h.products.FindByID(r.Context(), store.ID, id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "produk sumber tidak ditemukan")
		return
	}

	// Optional body: { "name": "..." } — if provided, use as the copy name.
	var body struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	copyName := strings.TrimSpace(body.Name)
	if copyName == "" {
		copyName = src.Name + " (Salinan)"
	}

	// Find a free slug. Try "{slug}-salinan", then "-salinan-2", "-salinan-3", …
	newSlug := src.Slug + "-salinan"
	for n := 2; ; n++ {
		_, err := h.products.FindBySlug(r.Context(), store.ID, newSlug)
		if errors.Is(err, repository.ErrProductNotFound) {
			break
		}
		if err != nil {
			h.logger.Error("duplicate: slug probe", "err", err)
			response.Error(w, http.StatusInternalServerError, "internal error")
			return
		}
		newSlug = src.Slug + "-salinan-" + strconv.Itoa(n)
		if n > 50 {
			response.Error(w, http.StatusConflict, "tidak bisa generate slug unik untuk salinan")
			return
		}
	}

	// Make a copy as a draft (status = inactive) so the seller can review
	// before publishing. Stock is preserved; the seller usually wants the
	// same baseline.
	copyIn := repository.SaveProductInput{
		StoreID:             store.ID,
		CategoryID:          src.CategoryID,
		Name:                copyName,
		Slug:                newSlug,
		Description:         src.Description,
		PriceCents:          src.PriceCents,
		CompareAtPriceCents: src.CompareAtPriceCents,
		Stock:               src.Stock,
		LowStockThreshold:   src.LowStockThreshold,
		WeightG:             src.WeightG,
		LengthCm:            src.LengthCm,
		WidthCm:             src.WidthCm,
		HeightCm:            src.HeightCm,
		Status:              "inactive",
		// Force a non-nil slice so the NOT NULL photo_urls column accepts
		// the INSERT even when the source had no photos.
		PhotoURLs:           append([]string{}, src.PhotoURLs...),
		IsFeatured:          false,
		ProductType:         src.ProductType,
		DigitalDeliveryURL:  src.DigitalDeliveryURL,
		DigitalFileURL:      src.DigitalFileURL,
		DigitalInstructions: src.DigitalInstructions,
		// Take-away packaging + access validity + non-physical quota were
		// silently dropped before, so duplicating a "1 bulan, 20 kursi" course
		// produced a lifetime, unlimited one.
		TakeawayEnabled:     src.TakeawayEnabled,
		TakeawayChargeCents: src.TakeawayChargeCents,
		TakeawayMaterialID:  src.TakeawayMaterialID,
		AccessValidityValue: src.AccessValidityValue,
		AccessValidityUnit:  src.AccessValidityUnit,
		PreorderEnabled:     src.PreorderEnabled,
		PreorderCloseDate:   src.PreorderCloseDate,
		PreorderShipDate:    src.PreorderShipDate,
		// GTIN is deliberately NOT copied — a barcode must identify exactly one
		// product or the POS scanner becomes ambiguous.
	}
	if src.DigitalStockLimit != nil {
		limit := *src.DigitalStockLimit
		copyIn.DigitalStockLimit = &limit
	}
	created, err := h.products.Create(r.Context(), copyIn)
	if err != nil {
		h.logger.Error("duplicate product", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal duplikat")
		return
	}

	// Clone variants if any.
	if src.HasVariants {
		srcVars, err := h.variants.ListByProduct(r.Context(), src.ID)
		if err == nil && len(srcVars) > 0 {
			inputs := make([]repository.VariantInput, 0, len(srcVars))
			for _, v := range srcVars {
				inputs = append(inputs, repository.VariantInput{
					Name:       v.Name,
					SKU:        v.SKU, // SKU may need uniqueness handling in future
					PriceCents: v.PriceCents,
					Stock:      v.Stock,
					SortOrder:  v.SortOrder,
				})
			}
			if err := h.variants.ReplaceForProduct(r.Context(), created.ID, inputs); err != nil {
				h.logger.Error("duplicate: clone variants", "err", err)
				// Parent saved already — return success but log; seller can fix
				// via the edit page.
			}
		}
	}

	// Clone course videos if any (otherwise a duplicated course loses content).
	if src.ProductType == "course" {
		if vids, err := h.courseVideos.ListByProduct(r.Context(), src.ID); err == nil && len(vids) > 0 {
			inputs := make([]repository.CourseVideoInput, 0, len(vids))
			for _, v := range vids {
				inputs = append(inputs, repository.CourseVideoInput{
					Title:         v.Title,
					YouTubeURL:    v.YouTubeURL,
					DescriptionMD: v.DescriptionMD,
				})
			}
			if err := h.courseVideos.ReplaceForProduct(r.Context(), created.ID, inputs); err != nil {
				h.logger.Error("duplicate: clone course videos", "err", err)
			}
		}
	}

	// Clone volume-discount tiers (previously dropped, so the copy silently
	// sold at full price).
	if tiers, err := h.discounts.ListByProduct(r.Context(), src.ID); err == nil && len(tiers) > 0 {
		inputs := make([]repository.ProductDiscountInput, 0, len(tiers))
		for _, d := range tiers {
			inputs = append(inputs, repository.ProductDiscountInput{
				MinQuantity:   d.MinQuantity,
				DiscountType:  d.DiscountType,
				DiscountValue: d.DiscountValue,
				StartsAt:      d.StartsAt,
				EndsAt:        d.EndsAt,
				IsActive:      d.IsActive,
			})
		}
		if err := h.discounts.Replace(r.Context(), created.ID, inputs); err != nil {
			h.logger.Error("duplicate: clone discounts", "err", err)
		}
	}

	// Clone the base recipe (material consumption) so COGS/stock deduction
	// behave the same on the copy.
	if recipe, err := h.modifiers.GetBaseRecipe(r.Context(), src.ID); err == nil && len(recipe) > 0 {
		items := make([]repository.RecipeItem, 0, len(recipe))
		for _, it := range recipe {
			items = append(items, repository.RecipeItem{MaterialID: it.MaterialID, Quantity: it.Quantity})
		}
		if err := h.modifiers.ReplaceBaseRecipe(r.Context(), store.ID, created.ID, items); err != nil {
			h.logger.Error("duplicate: clone base recipe", "err", err)
		}
	}

	// Clone modifier groups + options (with their per-option recipes).
	if groups, err := h.modifiers.GetForProduct(r.Context(), src.ID); err == nil && len(groups) > 0 {
		inputs := make([]repository.ModifierGroupInput, 0, len(groups))
		for _, g := range groups {
			opts := make([]repository.ModifierOptionInput, 0, len(g.Options))
			for _, o := range g.Options {
				items := make([]repository.RecipeItem, 0, len(o.Recipe))
				for _, it := range o.Recipe {
					items = append(items, repository.RecipeItem{MaterialID: it.MaterialID, Quantity: it.Quantity})
				}
				opts = append(opts, repository.ModifierOptionInput{
					Name:            o.Name,
					PriceDeltaCents: o.PriceDeltaCents,
					SortOrder:       o.SortOrder,
					Recipe:          items,
				})
			}
			inputs = append(inputs, repository.ModifierGroupInput{
				Name:       g.Name,
				Selection:  g.Selection,
				IsRequired: g.IsRequired,
				SortOrder:  g.SortOrder,
				Options:    opts,
			})
		}
		if err := h.modifiers.ReplaceModifierGroups(r.Context(), store.ID, created.ID, inputs); err != nil {
			h.logger.Error("duplicate: clone modifier groups", "err", err)
		}
	}

	h.audit.Log(r.Context(), store.ID, audit.Event{
		Action:     "product.duplicated",
		EntityType: "product",
		EntityID:   created.ID.String(),
		Summary:    "Duplikat produk " + src.Name,
		Metadata: map[string]any{
			"source_product_id": src.ID.String(),
			"source_name":       src.Name,
			"new_name":          created.Name,
			"new_slug":          created.Slug,
		},
	})
	response.JSON(w, http.StatusCreated, map[string]any{
		"product": toProductDTO(created, nil),
	})
}
