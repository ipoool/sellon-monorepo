ALTER TABLE subscriptions DROP COLUMN IF EXISTS sales_page_limit;
ALTER TABLE plans DROP COLUMN IF EXISTS sales_page_limit;
DROP INDEX IF EXISTS orders_sales_page_idx;
ALTER TABLE orders
    DROP COLUMN IF EXISTS attribution,
    DROP COLUMN IF EXISTS sales_page_id;
DROP TABLE IF EXISTS sales_page_daily_stats;
DROP TABLE IF EXISTS sales_pages;
