ALTER TABLE orders
    DROP COLUMN IF EXISTS ship_date,
    DROP COLUMN IF EXISTS is_preorder;

ALTER TABLE products
    DROP CONSTRAINT IF EXISTS products_preorder_dates_check,
    DROP COLUMN IF EXISTS preorder_ship_date,
    DROP COLUMN IF EXISTS preorder_close_date,
    DROP COLUMN IF EXISTS preorder_enabled;
