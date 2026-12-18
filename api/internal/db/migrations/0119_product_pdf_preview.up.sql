-- PDF preview for digital products: the seller opts in and picks how many
-- leading pages a would-be buyer may read before paying.
--
-- The preview is a SEPARATE object holding only those pages, generated
-- server-side from the deliverable. The deliverable itself is never shown:
-- /api/v1/files is unauthenticated, so the only thing keeping a paid file
-- paid is that its URL is handed out after payment alone.
--
-- pdf_preview_source records which digital_file_url the preview was cut
-- from, so a replaced file (or a changed page count) regenerates it.
ALTER TABLE products
    ADD COLUMN IF NOT EXISTS pdf_preview_enabled     BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS pdf_preview_pages       INT     NOT NULL DEFAULT 3
        CHECK (pdf_preview_pages BETWEEN 1 AND 50),
    ADD COLUMN IF NOT EXISTS pdf_preview_url         TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS pdf_preview_source      TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS pdf_preview_total_pages INT     NOT NULL DEFAULT 0;
