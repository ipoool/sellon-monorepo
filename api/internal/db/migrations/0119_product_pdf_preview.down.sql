ALTER TABLE products
    DROP COLUMN IF EXISTS pdf_preview_total_pages,
    DROP COLUMN IF EXISTS pdf_preview_source,
    DROP COLUMN IF EXISTS pdf_preview_url,
    DROP COLUMN IF EXISTS pdf_preview_pages,
    DROP COLUMN IF EXISTS pdf_preview_enabled;
