-- Threads and X handles beside Instagram/TikTok on the store profile, shown
-- on the storefront when show_social_public is on. Stored as "@handle".
ALTER TABLE stores
    ADD COLUMN IF NOT EXISTS threads  TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS x_handle TEXT NOT NULL DEFAULT '';
