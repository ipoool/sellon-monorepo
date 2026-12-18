package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrSalesPageNotFound  = errors.New("sales page not found")
	ErrSalesPageSlugTaken = errors.New("sales page slug taken")
)

// SalesPage is a seller's one-page sales site ("Halaman Jualan"). Content is
// the section list + page settings as raw JSON: the frontend owns that schema
// and normalises it on read (web/src/lib/sales-page.ts). The handler only
// bounds its size and refuses unsafe URLs inside it.
type SalesPage struct {
	ID               uuid.UUID
	StoreID          uuid.UUID
	Slug             string
	Title            string
	Status           string // "draft" | "published"
	Content          json.RawMessage
	SEOTitle         string
	SEODescription   string
	OGImageURL       string
	TikTokPixelID    string
	GA4MeasurementID string
	GTMContainerID   string
	PublishedAt      *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// SalesPageSummary is a list row: the page without its content, plus the
// numbers a seller scans the list for.
type SalesPageSummary struct {
	SalesPage
	Views30d     int
	Orders       int
	PaidOrders   int
	RevenueCents int64
}

type SalesPageRepo struct {
	pool *pgxpool.Pool
}

func NewSalesPageRepo(pool *pgxpool.Pool) *SalesPageRepo {
	return &SalesPageRepo{pool: pool}
}

const salesPageCols = `id, store_id, slug, title, status, content,
	seo_title, seo_description, og_image_url,
	tiktok_pixel_id, ga4_measurement_id, gtm_container_id,
	published_at, created_at, updated_at`

func scanSalesPage(row pgx.Row) (*SalesPage, error) {
	var p SalesPage
	var content []byte
	if err := row.Scan(
		&p.ID, &p.StoreID, &p.Slug, &p.Title, &p.Status, &content,
		&p.SEOTitle, &p.SEODescription, &p.OGImageURL,
		&p.TikTokPixelID, &p.GA4MeasurementID, &p.GTMContainerID,
		&p.PublishedAt, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return nil, err
	}
	p.Content = content
	return &p, nil
}

func notFoundOr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSalesPageNotFound
	}
	return err
}

func slugTakenOr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrSalesPageSlugTaken
	}
	return err
}

// ListByStore returns every page of a store, newest edit first, each with its
// 30-day views and all-time order numbers. One statement: the stats come from
// two LATERAL aggregates rather than a query per row.
func (r *SalesPageRepo) ListByStore(ctx context.Context, storeID uuid.UUID) ([]SalesPageSummary, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, p.store_id, p.slug, p.title, p.status, '{}'::jsonb,
		       p.seo_title, p.seo_description, p.og_image_url,
		       p.tiktok_pixel_id, p.ga4_measurement_id, p.gtm_container_id,
		       p.published_at, p.created_at, p.updated_at,
		       COALESCE(v.views, 0),
		       COALESCE(o.orders, 0), COALESCE(o.paid, 0), COALESCE(o.revenue, 0)
		FROM sales_pages p
		LEFT JOIN LATERAL (
		    SELECT SUM(s.views)::int AS views
		    FROM sales_page_daily_stats s
		    WHERE s.page_id = p.id
		      AND s.day > (now() AT TIME ZONE 'Asia/Jakarta')::date - 30
		) v ON true
		LEFT JOIN LATERAL (
		    SELECT COUNT(*)::int AS orders,
		           COUNT(*) FILTER (WHERE `+revenueFilter+`)::int AS paid,
		           COALESCE(SUM(o.total_cents) FILTER (WHERE `+revenueFilter+`), 0)::bigint AS revenue
		    FROM orders o
		    WHERE o.sales_page_id = p.id AND o.store_id = p.store_id
		) o ON true
		WHERE p.store_id = $1
		ORDER BY p.updated_at DESC`, storeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SalesPageSummary{}
	for rows.Next() {
		var s SalesPageSummary
		var content []byte
		if err := rows.Scan(
			&s.ID, &s.StoreID, &s.Slug, &s.Title, &s.Status, &content,
			&s.SEOTitle, &s.SEODescription, &s.OGImageURL,
			&s.TikTokPixelID, &s.GA4MeasurementID, &s.GTMContainerID,
			&s.PublishedAt, &s.CreatedAt, &s.UpdatedAt,
			&s.Views30d, &s.Orders, &s.PaidOrders, &s.RevenueCents,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// HasAtLeast reports whether the store already holds n or more pages. A
// bounded probe rather than COUNT(*), like every other quota check. n <= 0
// means the quota allows none, so it is always "reached".
func (r *SalesPageRepo) HasAtLeast(ctx context.Context, storeID uuid.UUID, n int) (bool, error) {
	if n <= 0 {
		return true, nil
	}
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM sales_pages WHERE store_id = $1
		    ORDER BY id OFFSET $2 LIMIT 1
		)`, storeID, n-1).Scan(&exists)
	return exists, err
}

// WithinOldest reports whether pageID is among the store's n oldest pages
// (by creation) — the ones a quota of n covers. Bounded by LIMIT n, so it
// costs the same however many pages a store holds. n <= 0 covers none.
func (r *SalesPageRepo) WithinOldest(ctx context.Context, storeID, pageID uuid.UUID, n int) (bool, error) {
	if n <= 0 {
		return false, nil
	}
	var ok bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM (
		        SELECT id FROM sales_pages WHERE store_id = $1
		        ORDER BY created_at ASC, id ASC LIMIT $3
		    ) oldest WHERE oldest.id = $2
		)`, storeID, pageID, n).Scan(&ok)
	return ok, err
}

// SalesPageInput is every seller-editable field. Status is changed only
// through SetStatus so publishing stays an explicit act.
type SalesPageInput struct {
	Slug             string
	Title            string
	Content          json.RawMessage
	SEOTitle         string
	SEODescription   string
	OGImageURL       string
	TikTokPixelID    string
	GA4MeasurementID string
	GTMContainerID   string
}

func (r *SalesPageRepo) Create(ctx context.Context, storeID uuid.UUID, in SalesPageInput) (*SalesPage, error) {
	row := r.pool.QueryRow(ctx, `
		INSERT INTO sales_pages (store_id, slug, title, content,
		    seo_title, seo_description, og_image_url,
		    tiktok_pixel_id, ga4_measurement_id, gtm_container_id)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10)
		RETURNING `+salesPageCols,
		storeID, in.Slug, in.Title, string(in.Content),
		in.SEOTitle, in.SEODescription, in.OGImageURL,
		in.TikTokPixelID, in.GA4MeasurementID, in.GTMContainerID)
	p, err := scanSalesPage(row)
	if err != nil {
		return nil, slugTakenOr(err)
	}
	return p, nil
}

// Get is store-scoped: an id from another tenant reads as not found.
func (r *SalesPageRepo) Get(ctx context.Context, id, storeID uuid.UUID) (*SalesPage, error) {
	p, err := scanSalesPage(r.pool.QueryRow(ctx,
		`SELECT `+salesPageCols+` FROM sales_pages WHERE id = $1 AND store_id = $2`,
		id, storeID))
	return p, notFoundOr(err)
}

// FindPublished is the public read. Drafts are never served by slug — the
// seller previews a draft inside the editor, which renders it client-side.
func (r *SalesPageRepo) FindPublished(ctx context.Context, storeID uuid.UUID, slug string) (*SalesPage, error) {
	p, err := scanSalesPage(r.pool.QueryRow(ctx,
		`SELECT `+salesPageCols+` FROM sales_pages
		 WHERE store_id = $1 AND slug = $2 AND status = 'published'`,
		storeID, slug))
	return p, notFoundOr(err)
}

// FindPublishedByID backs order attribution: an order may only claim a page
// that belongs to the same store and is live.
func (r *SalesPageRepo) FindPublishedByID(ctx context.Context, storeID, id uuid.UUID) (*SalesPage, error) {
	p, err := scanSalesPage(r.pool.QueryRow(ctx,
		`SELECT `+salesPageCols+` FROM sales_pages
		 WHERE id = $1 AND store_id = $2 AND status = 'published'`,
		id, storeID))
	return p, notFoundOr(err)
}

func (r *SalesPageRepo) Update(ctx context.Context, id, storeID uuid.UUID, in SalesPageInput) (*SalesPage, error) {
	row := r.pool.QueryRow(ctx, `
		UPDATE sales_pages
		SET slug = $3, title = $4, content = $5::jsonb,
		    seo_title = $6, seo_description = $7, og_image_url = $8,
		    tiktok_pixel_id = $9, ga4_measurement_id = $10, gtm_container_id = $11,
		    updated_at = now()
		WHERE id = $1 AND store_id = $2
		RETURNING `+salesPageCols,
		id, storeID, in.Slug, in.Title, string(in.Content),
		in.SEOTitle, in.SEODescription, in.OGImageURL,
		in.TikTokPixelID, in.GA4MeasurementID, in.GTMContainerID)
	p, err := scanSalesPage(row)
	if err != nil {
		return nil, slugTakenOr(notFoundOr(err))
	}
	return p, nil
}

// SetStatus publishes or unpublishes. published_at records the FIRST
// publish and is kept across later unpublish/republish cycles.
func (r *SalesPageRepo) SetStatus(ctx context.Context, id, storeID uuid.UUID, status string) (*SalesPage, error) {
	p, err := scanSalesPage(r.pool.QueryRow(ctx, `
		UPDATE sales_pages
		SET status = $3,
		    published_at = CASE WHEN $3 = 'published' THEN COALESCE(published_at, now())
		                        ELSE published_at END,
		    updated_at = now()
		WHERE id = $1 AND store_id = $2
		RETURNING `+salesPageCols, id, storeID, status))
	return p, notFoundOr(err)
}

// Delete removes a page. Images referenced by its content are deliberately
// NOT deleted from storage: a duplicated page shares the same objects, and
// sellers reuse product photos in their pages, so the URLs are not owned by
// this row alone. Orders keep their history (sales_page_id SET NULL).
func (r *SalesPageRepo) Delete(ctx context.Context, id, storeID uuid.UUID) error {
	ct, err := r.pool.Exec(ctx,
		`DELETE FROM sales_pages WHERE id = $1 AND store_id = $2`, id, storeID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrSalesPageNotFound
	}
	return nil
}

// SalesPageEvent is a funnel counter the public page may bump.
type SalesPageEvent string

const (
	SalesPageEventView          SalesPageEvent = "view"
	SalesPageEventCTAClick      SalesPageEvent = "cta_click"
	SalesPageEventCheckoutStart SalesPageEvent = "checkout_start"
)

// RecordEvent bumps one counter for today's WIB bucket. The column name is
// chosen from a closed switch, never from the request.
func (r *SalesPageRepo) RecordEvent(ctx context.Context, pageID uuid.UUID, ev SalesPageEvent) error {
	var col string
	switch ev {
	case SalesPageEventView:
		col = "views"
	case SalesPageEventCTAClick:
		col = "cta_clicks"
	case SalesPageEventCheckoutStart:
		col = "checkout_starts"
	default:
		return errors.New("unknown sales page event")
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO sales_page_daily_stats (page_id, day, `+col+`)
		VALUES ($1, (now() AT TIME ZONE 'Asia/Jakarta')::date, 1)
		ON CONFLICT (page_id, day) DO UPDATE
		SET `+col+` = sales_page_daily_stats.`+col+` + 1`, pageID)
	return err
}

// SalesPageDay is one WIB day of a page's funnel.
type SalesPageDay struct {
	Day            time.Time
	Views          int
	CTAClicks      int
	CheckoutStarts int
	Orders         int
	PaidOrders     int
	RevenueCents   int64
}

// SalesPageSource is orders grouped by the ad parameters they arrived with.
type SalesPageSource struct {
	Source       string
	Campaign     string
	Orders       int
	PaidOrders   int
	RevenueCents int64
}

// Stats returns the daily funnel for the last `days` WIB days (zero-filled,
// oldest first) and the top order sources over the same window. The page must
// belong to storeID; the caller has already checked that via Get.
func (r *SalesPageRepo) Stats(ctx context.Context, pageID, storeID uuid.UUID, days int) ([]SalesPageDay, []SalesPageSource, error) {
	rows, err := r.pool.Query(ctx, `
		WITH bounds AS (
		    SELECT (now() AT TIME ZONE 'Asia/Jakarta')::date AS today
		),
		series AS (
		    SELECT generate_series(b.today - ($3::int - 1), b.today, interval '1 day')::date AS day
		    FROM bounds b
		),
		ord AS (
		    SELECT (o.created_at AT TIME ZONE 'Asia/Jakarta')::date AS day,
		           COUNT(*)::int AS orders,
		           COUNT(*) FILTER (WHERE `+revenueFilter+`)::int AS paid,
		           COALESCE(SUM(o.total_cents) FILTER (WHERE `+revenueFilter+`), 0)::bigint AS revenue
		    FROM orders o
		    WHERE o.sales_page_id = $1 AND o.store_id = $2
		      AND o.created_at >= ((SELECT today FROM bounds) - ($3::int - 1))::timestamp
		                          AT TIME ZONE 'Asia/Jakarta'
		    GROUP BY 1
		)
		SELECT s.day,
		       COALESCE(st.views, 0), COALESCE(st.cta_clicks, 0), COALESCE(st.checkout_starts, 0),
		       COALESCE(ord.orders, 0), COALESCE(ord.paid, 0), COALESCE(ord.revenue, 0)
		FROM series s
		LEFT JOIN sales_page_daily_stats st ON st.page_id = $1 AND st.day = s.day
		LEFT JOIN ord ON ord.day = s.day
		ORDER BY s.day ASC`, pageID, storeID, days)
	if err != nil {
		return nil, nil, err
	}
	series := []SalesPageDay{}
	for rows.Next() {
		var d SalesPageDay
		if err := rows.Scan(&d.Day, &d.Views, &d.CTAClicks, &d.CheckoutStarts,
			&d.Orders, &d.PaidOrders, &d.RevenueCents); err != nil {
			rows.Close()
			return nil, nil, err
		}
		series = append(series, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	srcRows, err := r.pool.Query(ctx, `
		SELECT COALESCE(NULLIF(o.attribution->>'utm_source', ''),
		                CASE WHEN COALESCE(o.attribution->>'fbclid', '') <> '' THEN 'facebook'
		                     WHEN COALESCE(o.attribution->>'ttclid', '') <> '' THEN 'tiktok'
		                     WHEN COALESCE(o.attribution->>'gclid', '')  <> '' THEN 'google'
		                     ELSE '' END) AS source,
		       COALESCE(o.attribution->>'utm_campaign', '') AS campaign,
		       COUNT(*)::int,
		       COUNT(*) FILTER (WHERE `+revenueFilter+`)::int,
		       COALESCE(SUM(o.total_cents) FILTER (WHERE `+revenueFilter+`), 0)::bigint
		FROM orders o
		WHERE o.sales_page_id = $1 AND o.store_id = $2
		  AND o.created_at >= (((now() AT TIME ZONE 'Asia/Jakarta')::date - ($3::int - 1))::timestamp
		                       AT TIME ZONE 'Asia/Jakarta')
		GROUP BY 1, 2
		ORDER BY 5 DESC, 3 DESC
		LIMIT 20`, pageID, storeID, days)
	if err != nil {
		return nil, nil, err
	}
	defer srcRows.Close()
	sources := []SalesPageSource{}
	for srcRows.Next() {
		var s SalesPageSource
		if err := srcRows.Scan(&s.Source, &s.Campaign, &s.Orders, &s.PaidOrders, &s.RevenueCents); err != nil {
			return nil, nil, err
		}
		sources = append(sources, s)
	}
	return series, sources, srcRows.Err()
}

// OrderSalesPage is what an order remembers about the page it came from.
type OrderSalesPage struct {
	PageID      *uuid.UUID
	PageSlug    string
	PageTitle   string
	Attribution map[string]string
	// Trackers of the page, still set only while the page exists.
	TikTokPixelID    string
	GA4MeasurementID string
	GTMContainerID   string
}

// ForOrder loads an order's page link and ad attribution. Kept apart from the
// order scan on purpose: only the CAPI notifier, the public order page and the
// seller's order detail need it, and widening the shared order SELECT would
// touch every list query for three readers.
func (r *SalesPageRepo) ForOrder(ctx context.Context, storeID, orderID uuid.UUID) (*OrderSalesPage, error) {
	var out OrderSalesPage
	var attr []byte
	var slug, title, tt, ga, gtm *string
	err := r.pool.QueryRow(ctx, `
		SELECT o.sales_page_id, o.attribution,
		       p.slug, p.title, p.tiktok_pixel_id, p.ga4_measurement_id, p.gtm_container_id
		FROM orders o
		LEFT JOIN sales_pages p ON p.id = o.sales_page_id
		WHERE o.id = $1 AND o.store_id = $2`, orderID, storeID).
		Scan(&out.PageID, &attr, &slug, &title, &tt, &ga, &gtm)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	out.PageSlug, out.PageTitle = deref(slug), deref(title)
	out.TikTokPixelID, out.GA4MeasurementID, out.GTMContainerID = deref(tt), deref(ga), deref(gtm)
	if len(attr) > 0 {
		_ = json.Unmarshal(attr, &out.Attribution)
	}
	return &out, nil
}
