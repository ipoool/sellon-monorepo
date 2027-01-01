-- "Pilih tanggal kirim": the seller's shipping calendar, and whether an
-- order's ship_date was picked by the buyer (an exact day) or is only the
-- earliest day a pre-order leaves.
ALTER TABLE stores
    ADD COLUMN delivery_schedule JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE orders
    ADD COLUMN ship_date_chosen BOOLEAN NOT NULL DEFAULT false;

-- Serves the "Kirim hari ini / besok" filter; most orders have no date.
CREATE INDEX orders_store_ship_date_idx
    ON orders (store_id, ship_date) WHERE ship_date IS NOT NULL;
