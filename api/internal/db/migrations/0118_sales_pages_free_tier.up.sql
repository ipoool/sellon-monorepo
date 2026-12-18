-- Halaman Jualan opens to the Free tier with one page (was Pro-only, 0).
-- Only Free subscriptions still holding the original 0 are moved; a quota an
-- admin set by hand is left alone.
UPDATE plans SET sales_page_limit = 1 WHERE tier = 'free' AND sales_page_limit = 0;
UPDATE subscriptions SET sales_page_limit = 1 WHERE plan = 'free' AND sales_page_limit = 0;
