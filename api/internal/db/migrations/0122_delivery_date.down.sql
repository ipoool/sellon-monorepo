DROP INDEX IF EXISTS orders_store_ship_date_idx;
ALTER TABLE orders DROP COLUMN IF EXISTS ship_date_chosen;
ALTER TABLE stores DROP COLUMN IF EXISTS delivery_schedule;
