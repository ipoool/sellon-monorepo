-- Halaman Jualan: a one-page sales site per campaign/product, assembled by the
-- seller from ordered sections and meant to be the destination of paid ads.
--
-- `content` is the section list + page settings. The frontend owns its schema
-- (web/src/lib/sales-page.ts normalises whatever is stored); the API only caps
-- its size and refuses non-http(s) URLs inside it, so a hand-crafted request
-- cannot plant a javascript: link on a public page.
--
-- Tracker ids are columns rather than part of `content` because they are
-- injected into <script> tags: the API validates each against a strict pattern
-- before it is stored, and the renderer never sees free text there.
CREATE TABLE IF NOT EXISTS sales_pages (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    store_id            UUID        NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    slug                TEXT        NOT NULL
                        CHECK (slug ~ '^[a-z0-9](?:[a-z0-9-]{0,58}[a-z0-9])?$'),
    title               TEXT        NOT NULL DEFAULT '',
    status              TEXT        NOT NULL DEFAULT 'draft'
                        CHECK (status IN ('draft', 'published')),
    content             JSONB       NOT NULL DEFAULT '{}'::jsonb,
    seo_title           TEXT        NOT NULL DEFAULT '',
    seo_description     TEXT        NOT NULL DEFAULT '',
    og_image_url        TEXT        NOT NULL DEFAULT '',
    tiktok_pixel_id     TEXT        NOT NULL DEFAULT '',
    ga4_measurement_id  TEXT        NOT NULL DEFAULT '',
    gtm_container_id    TEXT        NOT NULL DEFAULT '',
    published_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (store_id, slug)
);

CREATE INDEX IF NOT EXISTS sales_pages_store_updated_idx
    ON sales_pages (store_id, updated_at DESC);

-- Funnel counters per page per WIB day. Orders and revenue are NOT counted
-- here: they come from orders.sales_page_id, so a cancelled or unpaid order
-- is judged by its real state rather than by a counter bumped at checkout.
CREATE TABLE IF NOT EXISTS sales_page_daily_stats (
    page_id         UUID NOT NULL REFERENCES sales_pages(id) ON DELETE CASCADE,
    day             DATE NOT NULL,
    views           INT  NOT NULL DEFAULT 0,
    cta_clicks      INT  NOT NULL DEFAULT 0,
    checkout_starts INT  NOT NULL DEFAULT 0,
    PRIMARY KEY (page_id, day)
);

-- Which page an order came from, and the ad click that brought the buyer
-- (utm_*, fbclid, _fbp/_fbc). ON DELETE SET NULL: deleting a page must never
-- take order history with it.
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS sales_page_id UUID REFERENCES sales_pages(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS attribution   JSONB;

CREATE INDEX IF NOT EXISTS orders_sales_page_idx
    ON orders (sales_page_id, created_at) WHERE sales_page_id IS NOT NULL;

-- Per-tier page quota, snapshotted onto subscriptions like every other limit
-- (see 0022): -1 = unlimited, 0 = none.
ALTER TABLE plans ADD COLUMN IF NOT EXISTS sales_page_limit INT NOT NULL DEFAULT -1;
UPDATE plans SET sales_page_limit = CASE tier
    WHEN 'free' THEN 0
    WHEN 'pro'  THEN 3
    ELSE -1
END;

ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS sales_page_limit INT;
UPDATE subscriptions s
SET sales_page_limit = p.sales_page_limit
FROM plans p
WHERE p.tier = s.plan AND s.sales_page_limit IS NULL;
UPDATE subscriptions SET sales_page_limit = -1 WHERE sales_page_limit IS NULL;
ALTER TABLE subscriptions
    ALTER COLUMN sales_page_limit SET DEFAULT -1,
    ALTER COLUMN sales_page_limit SET NOT NULL;
