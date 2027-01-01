package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	ID                         uuid.UUID
	OwnerID                    uuid.UUID
	Slug                       string
	Name                       string
	Description                string
	LogoURL                    string
	BannerURL                  string
	Tagline                    string
	Category                   string
	City                       string
	WhatsAppNumber             string
	NotificationWhatsAppNumber string
	Instagram                  string
	TikTok                     string
	Threads                    string // "@handle", "" when unset
	X                          string // "@handle", "" when unset
	OpenHours                  []byte // raw JSONB
	IsOpen                     bool
	ShippingOriginCity         string
	ShippingOriginCityID       string
	ShippingOriginCityName     string
	EnabledCouriers            []string
	FreeShippingThresholdCents int64
	ThemeHue                   int
	ProductLayout              string // grid|list|showcase
	ShowHoursPublic            bool
	ShowSocialPublic           bool
	FooterText                 string
	SegmentVipThreshold        int // min orders to be VIP (default 10)
	SegmentLoyalThreshold      int // min orders to be Loyal (default 3)
	SegmentBaruName            string
	SegmentRegulerName         string
	SegmentLoyalName           string
	SegmentVipName             string
	CustomDomain               *string    // nullable; set by Bisnis sellers
	DomainStatus               string     // none|pending|active|failed
	DomainVerifiedAt           *time.Time // nullable
	LayoutConfig               []byte     // raw JSONB per-layout config
	CheckoutConfig             []byte     // raw JSONB checkout fields config
	DeliverySchedule           []byte     // raw JSONB shipping calendar (handler.deliverySchedule)
	// Meta (Facebook) integration — opt-in per seller. Token stored encrypted.
	MetaEnabled        bool
	MetaPixelID        string
	MetaAccessTokenEnc []byte // AES-GCM encrypted CAPI token; nil when unset
	MetaTestEventCode  string
	MetaCatalogID      string
	// Tax / PPN config. TaxBps = basis points (1100 = 11%). TaxInclusive:
	// false = added on top (customer-borne); true = already in the price.
	TaxEnabled   bool
	TaxBps       int
	TaxInclusive bool
	TaxLabel     string
	// OfflineEnabled turns on offline-mode capability for the POS (catalog
	// cached + orders queued on the cashier device until reconnect).
	OfflineEnabled bool
	// Menu capabilities chosen during profiling — control which sidebar groups
	// SHOW (plan tier still gates ACCESS via the Bisnis-gate, orthogonally).
	CapPOS       bool
	CapReseller  bool
	CapDigital   bool
	CapMaterials bool
	// SellerTypes = comma-joined profiling answers (jenis usaha), for analytics.
	SellerTypes string
	// ProfilingCompletedAt: nil = profiling not done → forced dialog on next
	// dashboard access. Single source of truth for "needs profiling".
	ProfilingCompletedAt *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type StoreRepo struct {
	pool *pgxpool.Pool
}

func NewStoreRepo(pool *pgxpool.Pool) *StoreRepo {
	return &StoreRepo{pool: pool}
}

var (
	ErrStoreNotFound = errors.New("store not found")
	ErrDomainTaken   = errors.New("custom domain already used by another store")
)

const storeColumns = `id, owner_id, slug, name, description, logo_url, banner_url, tagline,
	category, city, whatsapp_number, notification_whatsapp_number, instagram, tiktok, threads, x_handle, open_hours, is_open,
	shipping_origin_city, shipping_origin_city_id, shipping_origin_city_name,
	enabled_couriers, free_shipping_threshold_cents,
	theme_hue, product_layout, show_hours_public, show_social_public, footer_text,
	segment_vip_threshold, segment_loyal_threshold,
	segment_baru_name, segment_reguler_name, segment_loyal_name, segment_vip_name,
	custom_domain, domain_status, domain_verified_at,
	layout_config, checkout_config, delivery_schedule,
	meta_enabled, meta_pixel_id, meta_access_token_encrypted, meta_test_event_code, meta_catalog_id,
	tax_enabled, tax_bps, tax_inclusive, tax_label,
	offline_enabled,
	cap_pos, cap_reseller, cap_digital, cap_materials, seller_types, profiling_completed_at,
	created_at, updated_at`

// Same column list but qualified with the `s.` alias, used in joins.
const qualifiedStoreColumns = `s.id, s.owner_id, s.slug, s.name, s.description,
	s.logo_url, s.banner_url, s.tagline, s.category, s.city,
	s.whatsapp_number, s.notification_whatsapp_number, s.instagram, s.tiktok, s.threads, s.x_handle, s.open_hours, s.is_open,
	s.shipping_origin_city, s.shipping_origin_city_id, s.shipping_origin_city_name,
	s.enabled_couriers, s.free_shipping_threshold_cents,
	s.theme_hue, s.product_layout, s.show_hours_public, s.show_social_public, s.footer_text,
	s.segment_vip_threshold, s.segment_loyal_threshold,
	s.segment_baru_name, s.segment_reguler_name, s.segment_loyal_name, s.segment_vip_name,
	s.custom_domain, s.domain_status, s.domain_verified_at,
	s.layout_config, s.checkout_config, s.delivery_schedule,
	s.meta_enabled, s.meta_pixel_id, s.meta_access_token_encrypted, s.meta_test_event_code, s.meta_catalog_id,
	s.tax_enabled, s.tax_bps, s.tax_inclusive, s.tax_label,
	s.offline_enabled,
	s.cap_pos, s.cap_reseller, s.cap_digital, s.cap_materials, s.seller_types, s.profiling_completed_at,
	s.created_at, s.updated_at`

func scanStore(row pgx.Row, s *Store) error {
	return row.Scan(
		&s.ID, &s.OwnerID, &s.Slug, &s.Name, &s.Description, &s.LogoURL,
		&s.BannerURL, &s.Tagline,
		&s.Category, &s.City, &s.WhatsAppNumber, &s.NotificationWhatsAppNumber,
		&s.Instagram, &s.TikTok, &s.Threads, &s.X,
		&s.OpenHours, &s.IsOpen,
		&s.ShippingOriginCity, &s.ShippingOriginCityID, &s.ShippingOriginCityName,
		&s.EnabledCouriers, &s.FreeShippingThresholdCents,
		&s.ThemeHue, &s.ProductLayout, &s.ShowHoursPublic, &s.ShowSocialPublic, &s.FooterText,
		&s.SegmentVipThreshold, &s.SegmentLoyalThreshold,
		&s.SegmentBaruName, &s.SegmentRegulerName, &s.SegmentLoyalName, &s.SegmentVipName,
		&s.CustomDomain, &s.DomainStatus, &s.DomainVerifiedAt,
		&s.LayoutConfig, &s.CheckoutConfig, &s.DeliverySchedule,
		&s.MetaEnabled, &s.MetaPixelID, &s.MetaAccessTokenEnc, &s.MetaTestEventCode, &s.MetaCatalogID,
		&s.TaxEnabled, &s.TaxBps, &s.TaxInclusive, &s.TaxLabel,
		&s.OfflineEnabled,
		&s.CapPOS, &s.CapReseller, &s.CapDigital, &s.CapMaterials, &s.SellerTypes, &s.ProfilingCompletedAt,
		&s.CreatedAt, &s.UpdatedAt,
	)
}

// UpdateTaxInput configures per-store tax/PPN.
type UpdateTaxInput struct {
	Enabled   bool
	Bps       int
	Inclusive bool
	Label     string
}

func (r *StoreRepo) UpdateTax(ctx context.Context, storeID uuid.UUID, in UpdateTaxInput) (*Store, error) {
	q := `
		UPDATE stores
		SET tax_enabled = $2, tax_bps = $3, tax_inclusive = $4, tax_label = $5, updated_at = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, storeID, in.Enabled, in.Bps, in.Inclusive, in.Label), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// UpdateOffline toggles offline-mode capability for the store.
func (r *StoreRepo) UpdateOffline(ctx context.Context, storeID uuid.UUID, enabled bool) (*Store, error) {
	q := `
		UPDATE stores
		SET offline_enabled = $2, updated_at = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, storeID, enabled), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// MenuCaps holds the four sidebar-visibility capabilities.
type MenuCaps struct {
	POS       bool
	Reseller  bool
	Digital   bool
	Materials bool
}

// UpdateProfiling sets the menu capabilities + seller types and stamps
// profiling_completed_at = now(). Used by the setup wizard's final step and the
// forced existing-seller dialog.
func (r *StoreRepo) UpdateProfiling(ctx context.Context, storeID uuid.UUID, caps MenuCaps, sellerTypes string) (*Store, error) {
	q := `
		UPDATE stores
		SET cap_pos = $2, cap_reseller = $3, cap_digital = $4, cap_materials = $5,
		    seller_types = $6, profiling_completed_at = now(), updated_at = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, storeID, caps.POS, caps.Reseller, caps.Digital, caps.Materials, sellerTypes), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// UpdateMenuCaps toggles the menu capabilities only (the /settings/menu page).
// Leaves profiling_completed_at untouched — re-toggling doesn't reset it.
func (r *StoreRepo) UpdateMenuCaps(ctx context.Context, storeID uuid.UUID, caps MenuCaps) (*Store, error) {
	q := `
		UPDATE stores
		SET cap_pos = $2, cap_reseller = $3, cap_digital = $4, cap_materials = $5, updated_at = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, storeID, caps.POS, caps.Reseller, caps.Digital, caps.Materials), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// UpdateMetaInput configures the per-seller Meta integration. AccessTokenEnc
// nil means "keep existing" (so editing other fields doesn't wipe the token).
type UpdateMetaInput struct {
	Enabled        bool
	PixelID        string
	AccessTokenEnc []byte
	TestEventCode  string
	CatalogID      string
}

func (r *StoreRepo) UpdateMeta(ctx context.Context, storeID uuid.UUID, in UpdateMetaInput) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE stores SET
			meta_enabled = $2,
			meta_pixel_id = $3,
			meta_test_event_code = $4,
			meta_catalog_id = $5,
			meta_access_token_encrypted = COALESCE($6, meta_access_token_encrypted),
			updated_at = now()
		WHERE id = $1`,
		storeID, in.Enabled, in.PixelID, in.TestEventCode, in.CatalogID, in.AccessTokenEnc)
	return err
}

// UpdateCheckoutConfig replaces the store's checkout fields config (raw JSONB).
func (r *StoreRepo) UpdateCheckoutConfig(ctx context.Context, storeID uuid.UUID, cfg []byte) error {
	if len(cfg) == 0 {
		cfg = []byte(`{"email_mode":"optional","fields":[]}`)
	}
	_, err := r.pool.Exec(ctx,
		`UPDATE stores SET checkout_config = $2::jsonb, updated_at = now() WHERE id = $1`,
		storeID, string(cfg))
	return err
}

// UpdateDeliverySchedule replaces the store's shipping calendar (raw JSONB).
func (r *StoreRepo) UpdateDeliverySchedule(ctx context.Context, storeID uuid.UUID, cfg []byte) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE stores SET delivery_schedule = $2::jsonb, updated_at = now() WHERE id = $1`,
		storeID, string(cfg))
	return err
}

func (r *StoreRepo) FindBySlug(ctx context.Context, slug string) (*Store, error) {
	q := `SELECT ` + storeColumns + ` FROM stores WHERE slug = $1`
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, slug), &s); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrStoreNotFound
		}
		return nil, err
	}
	return &s, nil
}

// FindByID looks up a store by its UUID. Used by background jobs and
// webhooks where we have the store_id but not the slug.
func (r *StoreRepo) FindByID(ctx context.Context, id uuid.UUID) (*Store, error) {
	q := `SELECT ` + storeColumns + ` FROM stores WHERE id = $1`
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, id), &s); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrStoreNotFound
		}
		return nil, err
	}
	return &s, nil
}

// FindByOwnerID is misnamed for legacy reasons — it now returns the store
// the user is a member of (owner OR staff/admin). Original meaning preserved
// for the few "owner-only" actions, but those should call FindByMemberID
// followed by RoleFor() instead.
func (r *StoreRepo) FindByOwnerID(ctx context.Context, userID uuid.UUID) (*Store, error) {
	return r.FindByMemberID(ctx, userID)
}

// FindByMemberID returns the store the user has any membership in. If
// they're a member of multiple stores (rare), the most recent one wins.
func (r *StoreRepo) FindByMemberID(ctx context.Context, userID uuid.UUID) (*Store, error) {
	q := `SELECT ` + qualifiedStoreColumns + `
	      FROM stores s
	      JOIN store_members m ON m.store_id = s.id
	      WHERE m.user_id = $1
	      ORDER BY (m.role = 'owner') DESC, m.created_at ASC
	      LIMIT 1`
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, userID), &s); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrStoreNotFound
		}
		return nil, err
	}
	return &s, nil
}

type CreateStoreInput struct {
	OwnerID  uuid.UUID
	Slug     string
	Name     string
	Category string
	City     string
}

func (r *StoreRepo) Create(ctx context.Context, in CreateStoreInput) (*Store, error) {
	// Wajib dalam satu transaksi: kalau owner-membership gagal di-insert,
	// store yang baru di-create harus ikut rollback. Tanpa membership,
	// FindByOwnerID/Member balik null → user kena loop /setup → /dashboard
	// → /setup karena dashboard layout lihat "store tidak ada".
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var s Store
	if err := scanStore(tx.QueryRow(ctx, `
		INSERT INTO stores (owner_id, slug, name, category, city)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+storeColumns,
		in.OwnerID, in.Slug, in.Name, in.Category, in.City,
	), &s); err != nil {
		return nil, err
	}

	// Insert owner membership. ON CONFLICT DO NOTHING jaga-jaga kalau
	// ada race condition (mis. paralel double-submit) — store_members
	// punya PK (store_id, user_id).
	if _, err := tx.Exec(ctx, `
		INSERT INTO store_members (store_id, user_id, role)
		VALUES ($1, $2, 'owner')
		ON CONFLICT (store_id, user_id) DO NOTHING
	`, s.ID, in.OwnerID); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &s, nil
}

type UpdateStoreInput struct {
	Name                       string
	Description                string
	LogoURL                    string
	BannerURL                  string
	Tagline                    string
	Category                   string
	City                       string
	WhatsAppNumber             string
	NotificationWhatsAppNumber string
	Instagram                  string
	TikTok                     string
	Threads                    string // "@handle", "" when unset
	X                          string // "@handle", "" when unset
	OpenHoursJSON              []byte // raw JSON; nil = don't update
	IsOpen                     bool
}

type UpdateStorefrontInput struct {
	LogoURL          string
	BannerURL        string
	Tagline          string
	ThemeHue         int
	ProductLayout    string
	ShowHoursPublic  bool
	ShowSocialPublic bool
	FooterText       string
	LayoutConfigJSON []byte // nil = don't update; non-nil = replace
}

// UpdateStorefront is a narrow updater for the Pengaturan → Storefront page
// (logo + banner + tagline + theme hue + product layout + visibility + footer).
func (r *StoreRepo) UpdateStorefront(ctx context.Context, id uuid.UUID, in UpdateStorefrontInput) (*Store, error) {
	hue := in.ThemeHue
	if hue < 0 || hue > 360 {
		hue = 145
	}
	layout := in.ProductLayout
	switch layout {
	case "grid", "list", "showcase", "compact", "magazine", "feed", "kiosk", "katalog", "poster", "landing":
		// ok
	default:
		layout = "grid"
	}
	var layoutConfigArg interface{}
	if len(in.LayoutConfigJSON) > 0 {
		layoutConfigArg = string(in.LayoutConfigJSON)
	}
	q := `
		UPDATE stores
		SET logo_url = $2, banner_url = $3, tagline = $4,
		    theme_hue = $5, product_layout = $6,
		    show_hours_public = $7, show_social_public = $8,
		    footer_text = $9,
		    layout_config = COALESCE($10::jsonb, layout_config),
		    updated_at = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, id,
		in.LogoURL, in.BannerURL, in.Tagline,
		hue, layout, in.ShowHoursPublic, in.ShowSocialPublic,
		in.FooterText, layoutConfigArg,
	), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

type UpdateShippingInput struct {
	ShippingOriginCity         string
	ShippingOriginCityID       string
	ShippingOriginCityName     string
	EnabledCouriers            []string
	FreeShippingThresholdCents int64
}

// UpdateShipping is a narrow updater for the Pengiriman settings page —
// callers shouldn't need to round-trip every store field just to flip a
// courier toggle.
func (r *StoreRepo) UpdateShipping(ctx context.Context, id uuid.UUID, in UpdateShippingInput) (*Store, error) {
	q := `
		UPDATE stores
		SET shipping_origin_city = $2,
		    shipping_origin_city_id = $3,
		    shipping_origin_city_name = $4,
		    enabled_couriers = $5,
		    free_shipping_threshold_cents = $6,
		    updated_at = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, id,
		in.ShippingOriginCity, in.ShippingOriginCityID, in.ShippingOriginCityName,
		in.EnabledCouriers, in.FreeShippingThresholdCents,
	), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// SetIsOpen flips the is_open flag without touching other fields. Dipakai
// oleh flow yang butuh force-offline toko sementara (mis. rotate webhook
// token Midtrans — seller harus paste URL baru sebelum order baru bisa
// proses pembayaran). Caller separate audit log sendiri.
func (r *StoreRepo) SetIsOpen(ctx context.Context, id uuid.UUID, open bool) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE stores SET is_open = $2, updated_at = now() WHERE id = $1
	`, id, open)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrStoreNotFound
	}
	return nil
}

// FindByDomain looks up a store by its verified custom domain.
func (r *StoreRepo) FindByDomain(ctx context.Context, domain string) (*Store, error) {
	q := `SELECT ` + storeColumns + ` FROM stores WHERE custom_domain = $1`
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, domain), &s); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrStoreNotFound
		}
		return nil, err
	}
	return &s, nil
}

// SetCustomDomain saves a new custom domain and resets verification to pending.
// Returns ErrDomainTaken if another store already owns that domain.
func (r *StoreRepo) SetCustomDomain(ctx context.Context, storeID uuid.UUID, domain string) (*Store, error) {
	q := `
		UPDATE stores
		SET custom_domain     = $2,
		    domain_status     = 'pending',
		    domain_verified_at = NULL,
		    updated_at        = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, storeID, domain), &s); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrDomainTaken
		}
		return nil, err
	}
	return &s, nil
}

// SetDomainStatus updates the verification status. When status is "active",
// domain_verified_at is set to now(); otherwise it is cleared.
func (r *StoreRepo) SetDomainStatus(ctx context.Context, storeID uuid.UUID, status string) (*Store, error) {
	var verifiedAt interface{}
	if status == "active" {
		verifiedAt = time.Now()
	}
	q := `
		UPDATE stores
		SET domain_status     = $2,
		    domain_verified_at = $3,
		    updated_at        = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, storeID, status, verifiedAt), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// suspendCustomDomainSQL demotes an ACTIVE custom domain back to 'pending'.
// Shared by StoreRepo.SuspendCustomDomain and the subscription lazy-expiry
// path (same package, same pool) so both revoke the domain identically.
const suspendCustomDomainSQL = `
	UPDATE stores
	SET domain_status      = 'pending',
	    domain_verified_at = NULL,
	    updated_at         = now()
	WHERE id = $1 AND domain_status = 'active'`

// SuspendCustomDomain revokes a store's ACTIVE custom domain, dropping it
// back to 'pending'. Custom domains are a Bisnis-only feature, so this is
// called whenever a store loses that plan (lazy expiry, admin grant to
// free) — otherwise the domain keeps serving the storefront (with auto-TLS)
// forever. The domain itself is kept so a re-upgrade only needs a re-verify.
//
// Returns true when a domain was actually revoked.
func (r *StoreRepo) SuspendCustomDomain(ctx context.Context, storeID uuid.UUID) (bool, error) {
	tag, err := r.pool.Exec(ctx, suspendCustomDomainSQL, storeID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// DomainActiveElsewhere reports whether a DIFFERENT store already holds
// this domain in the 'active' state. Since migration 0099 the uniqueness
// constraint only covers active domains — a domain merely reserved by
// another store (pending/failed) must not block its rightful owner.
func (r *StoreRepo) DomainActiveElsewhere(ctx context.Context, storeID uuid.UUID, domain string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM stores
			WHERE custom_domain = $2 AND domain_status = 'active' AND id <> $1
		)`, storeID, domain).Scan(&exists)
	return exists, err
}

// ClearCustomDomain removes the custom domain and resets status to none.
func (r *StoreRepo) ClearCustomDomain(ctx context.Context, storeID uuid.UUID) (*Store, error) {
	q := `
		UPDATE stores
		SET custom_domain     = NULL,
		    domain_status     = 'none',
		    domain_verified_at = NULL,
		    updated_at        = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, storeID), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *StoreRepo) Update(ctx context.Context, id uuid.UUID, in UpdateStoreInput) (*Store, error) {
	q := `
		UPDATE stores
		SET name = $2, description = $3, logo_url = $4,
		    banner_url = $5, tagline = $6,
		    category = $7, city = $8,
		    whatsapp_number = $9,
		    notification_whatsapp_number = $10,
		    instagram = $11, tiktok = $12,
		    open_hours = COALESCE($13::jsonb, open_hours),
		    is_open = $14,
		    threads = $15, x_handle = $16,
		    updated_at = now()
		WHERE id = $1
		RETURNING ` + storeColumns
	var s Store
	if err := scanStore(r.pool.QueryRow(ctx, q, id,
		in.Name, in.Description, in.LogoURL,
		in.BannerURL, in.Tagline,
		in.Category, in.City,
		in.WhatsAppNumber, in.NotificationWhatsAppNumber,
		in.Instagram, in.TikTok,
		in.OpenHoursJSON, in.IsOpen,
		in.Threads, in.X,
	), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// ShowcaseStore is the marketing-safe public view of a store for the home
// page's "toko yang sudah jalan" section.
//
// Public storefront facts only. A seller's order count, revenue and customer
// data are theirs and never appear here — the proof this section offers is
// that the shop exists and can be visited, not how much it earns.
type ShowcaseStore struct {
	Slug         string
	Name         string
	LogoURL      string
	BannerURL    string
	Category     string
	City         string
	ThemeHue     int
	ProductCount int
}

// ListShowcaseStores returns stores with at least one active product, for
// the landing page's "toko yang sudah jalan" section.
//
// A live catalogue is the bar (decision 2026-12-18): an order is not
// required, so a new seller who has stocked their shop appears too. Stores
// with a logo fill the slots first (a card with only a placeholder icon
// reads as an empty shop), and only leftover slots go to logo-less ones.
// Within each group, stores that have sold come first — ordered by paid revenue, which keeps the list
// stable and leads with sellers for whom the product demonstrably works —
// then fuller catalogues, then the oldest.
//
// The revenue total never leaves this function: it only orders the rows and
// is not selected, because a seller's turnover is theirs and not marketing
// copy. Stores whose owner is banned, or who opted out, are excluded.
func (r *StoreRepo) ListShowcaseStores(ctx context.Context, limit int) ([]ShowcaseStore, error) {
	if limit <= 0 || limit > 24 {
		limit = 12
	}
	rows, err := r.pool.Query(ctx, `
		SELECT s.slug, s.name, s.logo_url, s.banner_url, s.category, s.city, s.theme_hue,
		       (SELECT COUNT(*) FROM products p
		         WHERE p.store_id = s.id AND p.status = 'active')::int AS product_count
		FROM stores s
		JOIN users u ON u.id = s.owner_id
		WHERE s.showcase_opted_out = false
		  AND u.banned_at IS NULL
		  AND EXISTS (
		        SELECT 1 FROM products p
		        WHERE p.store_id = s.id AND p.status = 'active'
		      )
		ORDER BY (s.logo_url <> '') DESC,
		    (
		    SELECT COALESCE(SUM(o.total_cents), 0) FROM orders o
		    WHERE o.store_id = s.id
		      AND o.payment_status = 'paid'
		      AND o.status <> 'cancelled'
		) DESC,
		    product_count DESC,
		    s.created_at ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ShowcaseStore, 0, limit)
	for rows.Next() {
		var s ShowcaseStore
		if err := rows.Scan(&s.Slug, &s.Name, &s.LogoURL, &s.BannerURL,
			&s.Category, &s.City, &s.ThemeHue, &s.ProductCount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
