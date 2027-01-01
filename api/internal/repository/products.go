package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Product struct {
	ID          uuid.UUID
	StoreID     uuid.UUID
	CategoryID  *uuid.UUID
	Name        string
	Slug        string
	Description string
	PriceCents  int64
	// CompareAtPriceCents is the "harga coret" — the pre-discount price shown
	// struck through beside the real one. 0 = no discount shown. Display
	// only: orders are always priced from PriceCents / the variant price.
	CompareAtPriceCents int64
	Stock               int
	LowStockThreshold   int
	WeightG             int
	LengthCm            int
	WidthCm             int
	HeightCm            int
	Status              string
	PhotoURLs           []string
	HasVariants         bool
	IsFeatured          bool
	ProductType         string // "physical" | "digital"
	DigitalDeliveryURL  string
	DigitalFileURL      string
	DigitalInstructions string
	GTIN                string // Global Trade Item Number (barcode); "" when unset
	TakeawayEnabled     bool
	TakeawayChargeCents int64
	TakeawayMaterialID  *uuid.UUID // plastic/packaging consumed per take-away unit
	// Access validity (course "masa aktif"): how long buyer access stays valid
	// after purchase. Unit 'lifetime' (value 0) = no expiry; otherwise value>0
	// of week/month/year. Applied to the download token's expires_at at mint.
	AccessValidityValue int
	AccessValidityUnit  string
	// DigitalStockLimit caps sellable quantity for non-physical products
	// (digital + course). nil = unlimited; otherwise the remaining quantity,
	// decremented per order like stock. Physical products use Stock instead.
	DigitalStockLimit *int
	// Pre-order window (physical only). Dates are WIB calendar days stored at
	// UTC midnight; both are set whenever PreorderEnabled is true.
	PreorderEnabled   bool
	PreorderCloseDate *time.Time
	PreorderShipDate  *time.Time
	// PDF preview of a digital deliverable (migration 0119). PDFPreviewURL
	// is the generated pages-only object; empty until one was produced.
	PDFPreviewEnabled    bool
	PDFPreviewPages      int
	PDFPreviewURL        string
	PDFPreviewSource     string
	PDFPreviewTotalPages int
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

func (p *Product) IsDigital() bool { return p != nil && p.ProductType == "digital" }

// normalizeProductType collapses anything unrecognized to "physical" (the safe
// default). The three valid types: physical, digital, course.
func normalizeProductType(t string) string {
	switch t {
	case "digital", "course":
		return t
	default:
		return "physical"
	}
}

type ProductRepo struct {
	pool *pgxpool.Pool
}

func NewProductRepo(pool *pgxpool.Pool) *ProductRepo {
	return &ProductRepo{pool: pool}
}

var ErrProductNotFound = errors.New("product not found")

const productColumns = `id, store_id, category_id, name, slug, description, price_cents,
	compare_at_price_cents, stock,
	low_stock_threshold, weight_g, length_cm, width_cm, height_cm,
	status, photo_urls, has_variants, is_featured,
	product_type, digital_delivery_url, digital_file_url, digital_instructions, gtin,
	takeaway_enabled, takeaway_charge_cents, takeaway_material_id,
	access_validity_value, access_validity_unit,
	digital_stock_limit,
	preorder_enabled, preorder_close_date, preorder_ship_date,
	pdf_preview_enabled, pdf_preview_pages, pdf_preview_url, pdf_preview_source, pdf_preview_total_pages,
	created_at, updated_at`

func scanProduct(row pgx.Row, p *Product) error {
	return row.Scan(
		&p.ID, &p.StoreID, &p.CategoryID, &p.Name, &p.Slug, &p.Description,
		&p.PriceCents, &p.CompareAtPriceCents, &p.Stock, &p.LowStockThreshold,
		&p.WeightG, &p.LengthCm, &p.WidthCm, &p.HeightCm,
		&p.Status, &p.PhotoURLs, &p.HasVariants, &p.IsFeatured,
		&p.ProductType, &p.DigitalDeliveryURL, &p.DigitalFileURL, &p.DigitalInstructions, &p.GTIN,
		&p.TakeawayEnabled, &p.TakeawayChargeCents, &p.TakeawayMaterialID,
		&p.AccessValidityValue, &p.AccessValidityUnit,
		&p.DigitalStockLimit,
		&p.PreorderEnabled, &p.PreorderCloseDate, &p.PreorderShipDate,
		&p.PDFPreviewEnabled, &p.PDFPreviewPages, &p.PDFPreviewURL, &p.PDFPreviewSource, &p.PDFPreviewTotalPages,
		&p.CreatedAt, &p.UpdatedAt,
	)
}

// PDFPreviewState is what SetPDFPreview writes.
type PDFPreviewState struct {
	Enabled    bool
	Pages      int
	URL        string
	Source     string
	TotalPages int
}

// SetPDFPreview records a product's preview settings and the generated
// object. Store-scoped like every other product write.
func (r *ProductRepo) SetPDFPreview(ctx context.Context, storeID, productID uuid.UUID, st PDFPreviewState) error {
	ct, err := r.pool.Exec(ctx, `
		UPDATE products
		SET pdf_preview_enabled = $3, pdf_preview_pages = $4, pdf_preview_url = $5,
		    pdf_preview_source = $6, pdf_preview_total_pages = $7
		WHERE id = $1 AND store_id = $2`,
		productID, storeID, st.Enabled, st.Pages, st.URL, st.Source, st.TotalPages)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrProductNotFound
	}
	return nil
}

type ListProductsFilter struct {
	StoreID uuid.UUID
	Search  string
	Status  string // "" for all
	Limit   int
	Offset  int
}

func (r *ProductRepo) List(ctx context.Context, f ListProductsFilter) ([]Product, int, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	whereClauses := []string{"store_id = $1"}
	args := []any{f.StoreID}
	if f.Search != "" {
		args = append(args, "%"+f.Search+"%")
		whereClauses = append(whereClauses, "name ILIKE $"+itoa(len(args)))
	}
	if f.Status != "" {
		args = append(args, f.Status)
		whereClauses = append(whereClauses, "status = $"+itoa(len(args)))
	}
	where := strings.Join(whereClauses, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM products WHERE "+where, args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.Limit, f.Offset)
	rows, err := r.pool.Query(ctx, `
		SELECT `+productColumns+`
		FROM products
		WHERE `+where+`
		ORDER BY created_at DESC
		LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)),
		args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []Product
	for rows.Next() {
		var p Product
		if err := scanProduct(rows, &p); err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// ListActiveByStore returns active products for storefront display (public).
// Featured products are surfaced first; rest fall back to recency.
//
// The LIMIT is a blunt safety cap, not pagination: Pro/Bisnis are sold as
// "produk tanpa batas", so a store past the cap would silently hide its tail
// from both the storefront catalog and the Meta feed. TODO: real pagination
// (keyset on (is_featured, created_at, id)) for both consumers.
func (r *ProductRepo) ListActiveByStore(ctx context.Context, storeID uuid.UUID) ([]Product, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+productColumns+`
		FROM products
		WHERE store_id = $1 AND status = 'active'
		ORDER BY is_featured DESC, created_at DESC
		LIMIT 1000
	`, storeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Product
	for rows.Next() {
		var p Product
		if err := scanProduct(rows, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// StillReferencedURLs returns the subset of `urls` that at least one OTHER
// product in the same store still points at (photo_urls or digital_file_url),
// ignoring the products in `excludeIDs`.
//
// Duplicate() clones a product's photo/file URLs verbatim, so two rows can
// share the same storage object. Delete paths must consult this before firing
// storage.DeleteObjects, otherwise deleting either twin wipes the other's
// images out of the bucket.
func (r *ProductRepo) StillReferencedURLs(ctx context.Context, storeID uuid.UUID, excludeIDs []uuid.UUID, urls []string) (map[string]struct{}, error) {
	out := map[string]struct{}{}
	if len(urls) == 0 {
		return out, nil
	}
	if excludeIDs == nil {
		excludeIDs = []uuid.UUID{}
	}
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT u
		FROM products p, unnest($3::text[]) AS u
		WHERE p.store_id = $1
		  AND NOT (p.id = ANY($2::uuid[]))
		  AND (u = ANY(p.photo_urls) OR u = p.digital_file_url)
	`, storeID, excludeIDs, urls)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out[u] = struct{}{}
	}
	return out, rows.Err()
}

func (r *ProductRepo) FindBySlug(ctx context.Context, storeID uuid.UUID, slug string) (*Product, error) {
	q := `SELECT ` + productColumns + ` FROM products WHERE store_id = $1 AND slug = $2`
	var p Product
	if err := scanProduct(r.pool.QueryRow(ctx, q, storeID, slug), &p); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrProductNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *ProductRepo) FindByID(ctx context.Context, storeID, id uuid.UUID) (*Product, error) {
	q := `SELECT ` + productColumns + ` FROM products WHERE id = $1 AND store_id = $2`
	var p Product
	if err := scanProduct(r.pool.QueryRow(ctx, q, id, storeID), &p); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrProductNotFound
		}
		return nil, err
	}
	return &p, nil
}

type SaveProductInput struct {
	StoreID     uuid.UUID
	CategoryID  *uuid.UUID
	Name        string
	Slug        string
	Description string
	PriceCents  int64
	// CompareAtPriceCents: "harga coret". 0 = off. Validated at the handler
	// (must exceed PriceCents), display-only everywhere downstream.
	CompareAtPriceCents int64
	Stock               int
	LowStockThreshold   int
	WeightG             int
	LengthCm            int
	WidthCm             int
	HeightCm            int
	Status              string
	PhotoURLs           []string
	IsFeatured          bool
	ProductType         string // "physical" | "digital" — defaults to physical when empty
	DigitalDeliveryURL  string
	DigitalFileURL      string
	DigitalInstructions string
	GTIN                string
	TakeawayEnabled     bool
	TakeawayChargeCents int64
	TakeawayMaterialID  *uuid.UUID
	AccessValidityValue int
	AccessValidityUnit  string
	DigitalStockLimit   *int
	PreorderEnabled     bool
	PreorderCloseDate   *time.Time
	PreorderShipDate    *time.Time
}

func (r *ProductRepo) Create(ctx context.Context, in SaveProductInput) (*Product, error) {
	in.ProductType = normalizeProductType(in.ProductType)
	q := `
		INSERT INTO products (store_id, category_id, name, slug, description, price_cents, stock,
		                     low_stock_threshold,
		                     weight_g, length_cm, width_cm, height_cm, status, photo_urls, is_featured,
		                     product_type, digital_delivery_url, digital_file_url, digital_instructions, gtin,
		                     takeaway_enabled, takeaway_charge_cents, takeaway_material_id,
		                     access_validity_value, access_validity_unit, digital_stock_limit,
		                     compare_at_price_cents,
		                     preorder_enabled, preorder_close_date, preorder_ship_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15,
		        $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30)
		RETURNING ` + productColumns
	var p Product
	if err := scanProduct(r.pool.QueryRow(ctx, q,
		in.StoreID, in.CategoryID, in.Name, in.Slug, in.Description, in.PriceCents, in.Stock,
		in.LowStockThreshold,
		in.WeightG, in.LengthCm, in.WidthCm, in.HeightCm, in.Status, in.PhotoURLs, in.IsFeatured,
		in.ProductType, in.DigitalDeliveryURL, in.DigitalFileURL, in.DigitalInstructions, in.GTIN,
		in.TakeawayEnabled, in.TakeawayChargeCents, in.TakeawayMaterialID,
		in.AccessValidityValue, in.AccessValidityUnit,
		in.DigitalStockLimit,
		in.CompareAtPriceCents,
		in.PreorderEnabled, in.PreorderCloseDate, in.PreorderShipDate,
	), &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *ProductRepo) Update(ctx context.Context, id uuid.UUID, in SaveProductInput) (*Product, error) {
	in.ProductType = normalizeProductType(in.ProductType)
	q := `
		UPDATE products
		SET category_id = $3,
		    name = $4, slug = $5, description = $6, price_cents = $7, stock = $8,
		    low_stock_threshold = $9,
		    weight_g = $10, length_cm = $11, width_cm = $12, height_cm = $13,
		    status = $14, photo_urls = $15, is_featured = $16,
		    product_type = $17,
		    digital_delivery_url = $18,
		    digital_file_url = $19,
		    digital_instructions = $20,
		    gtin = $21,
		    takeaway_enabled = $22,
		    takeaway_charge_cents = $23,
		    takeaway_material_id = $24,
		    access_validity_value = $25,
		    access_validity_unit = $26,
		    digital_stock_limit = $27,
		    compare_at_price_cents = $28,
		    preorder_enabled = $29, preorder_close_date = $30, preorder_ship_date = $31,
		    updated_at = now()
		WHERE id = $1 AND store_id = $2
		RETURNING ` + productColumns
	var p Product
	if err := scanProduct(r.pool.QueryRow(ctx, q,
		id, in.StoreID, in.CategoryID, in.Name, in.Slug, in.Description, in.PriceCents, in.Stock,
		in.LowStockThreshold,
		in.WeightG, in.LengthCm, in.WidthCm, in.HeightCm, in.Status, in.PhotoURLs, in.IsFeatured,
		in.ProductType, in.DigitalDeliveryURL, in.DigitalFileURL, in.DigitalInstructions, in.GTIN,
		in.TakeawayEnabled, in.TakeawayChargeCents, in.TakeawayMaterialID,
		in.AccessValidityValue, in.AccessValidityUnit,
		in.DigitalStockLimit,
		in.CompareAtPriceCents,
		in.PreorderEnabled, in.PreorderCloseDate, in.PreorderShipDate,
	), &p); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrProductNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *ProductRepo) Delete(ctx context.Context, storeID, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, "DELETE FROM products WHERE id = $1 AND store_id = $2", id, storeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrProductNotFound
	}
	return nil
}

// CountAll returns the total product count for a store (active + inactive +
// sold_out). Used by the seller dashboard to show "X / Y produk" usage.
// For tier-quota enforcement on the create path use HasAtLeast — that's
// a bounded probe that doesn't scale with store size.
func (r *ProductRepo) CountAll(ctx context.Context, storeID uuid.UUID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM products WHERE store_id = $1", storeID,
	).Scan(&n)
	return n, err
}

// HasAtLeast returns true if the store has at least n products. Bounded
// probe — Postgres stops scanning at row n+1 so the cost is constant
// (≈ index seek + n+1 fetches) regardless of how many products the
// store actually owns.
func (r *ProductRepo) HasAtLeast(ctx context.Context, storeID uuid.UUID, n int) (bool, error) {
	if n <= 0 {
		return true, nil
	}
	var x int
	err := r.pool.QueryRow(ctx,
		`SELECT 1 FROM products WHERE store_id = $1 OFFSET $2 LIMIT 1`,
		storeID, n-1,
	).Scan(&x)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// CountByStatus returns map of status → count for a store. Used on dasbor home.
func (r *ProductRepo) CountByStatus(ctx context.Context, storeID uuid.UUID) (map[string]int, error) {
	rows, err := r.pool.Query(ctx,
		"SELECT status, COUNT(*) FROM products WHERE store_id = $1 GROUP BY status",
		storeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		out[status] = count
	}
	return out, rows.Err()
}

// CountLowStock returns the number of active products whose stock has dropped
// to or below their per-product threshold (0 = alert disabled).
func (r *ProductRepo) CountLowStock(ctx context.Context, storeID uuid.UUID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM products
		WHERE store_id = $1
		  AND status = 'active'
		  AND low_stock_threshold > 0
		  AND stock <= low_stock_threshold
	`, storeID).Scan(&n)
	return n, err
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := [20]byte{}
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
