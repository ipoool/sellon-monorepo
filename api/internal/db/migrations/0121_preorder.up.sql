-- Pre-order (PO) products: orders are taken until preorder_close_date and
-- ship from preorder_ship_date. Both are WIB calendar days. Product stock
-- doubles as the PO quota, so nothing changes on the stock path.
ALTER TABLE products
    ADD COLUMN preorder_enabled    BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN preorder_close_date DATE,
    ADD COLUMN preorder_ship_date  DATE,
    ADD CONSTRAINT products_preorder_dates_check CHECK (
        NOT preorder_enabled
        OR (preorder_close_date IS NOT NULL
            AND preorder_ship_date IS NOT NULL
            AND preorder_ship_date >= preorder_close_date)
    );

-- Snapshot of what the buyer was promised at checkout: later edits to the
-- product must not move the date of an order already placed.
ALTER TABLE orders
    ADD COLUMN is_preorder BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN ship_date   DATE;
