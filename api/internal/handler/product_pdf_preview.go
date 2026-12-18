package handler

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/google/uuid"

	"github.com/sellon/sellon/api/internal/pdfpreview"
	"github.com/sellon/sellon/api/internal/repository"
	"github.com/sellon/sellon/api/internal/storage"
)

// pdfPreviewMaxSource bounds how much of a deliverable is read to cut a
// preview. Uploads cap at 25 MB (digitalFileMaxBytes); a little headroom
// covers files uploaded before that cap.
const pdfPreviewMaxSource = 40 << 20

// syncPDFPreview brings a product's PDF preview in line with what the seller
// asked for, after the product itself has been saved. It returns a
// seller-facing warning when a preview was requested but could not be made;
// the product save has already succeeded either way.
//
// The preview is a separate object containing only the first N pages. It is
// regenerated when the deliverable or the page count changes, and removed
// (object deleted) when the seller turns it off or the file goes away.
func (h *ProductHandler) syncPDFPreview(ctx context.Context, storeID uuid.UUID, p *repository.Product, enabled bool, pages int) string {
	if pages < 1 {
		pages = 3
	}
	if pages > pdfpreview.MaxPages {
		pages = pdfpreview.MaxPages
	}

	ownKey := func(url string) string {
		if url == "" || h.storage == nil {
			return ""
		}
		key := h.storage.PathFromPublicURL(url)
		// Cross-tenant guard: only ever read or delete this store's objects.
		if key == "" || !strings.HasPrefix(key, storeID.String()+"/") {
			return ""
		}
		return key
	}
	oldPreviewKey := ownKey(p.PDFPreviewURL)

	clear := func(warning string) string {
		if oldPreviewKey != "" {
			h.deletePreviewObject(storeID, oldPreviewKey)
		}
		st := repository.PDFPreviewState{Enabled: enabled, Pages: pages}
		if err := h.products.SetPDFPreview(ctx, storeID, p.ID, st); err != nil {
			h.logger.Error("pdf preview: clear", "err", err, "product", p.ID)
		}
		p.PDFPreviewEnabled, p.PDFPreviewPages = enabled, pages
		p.PDFPreviewURL, p.PDFPreviewSource, p.PDFPreviewTotalPages = "", "", 0
		return warning
	}

	if !enabled || p.ProductType != "digital" || p.DigitalFileURL == "" {
		if !enabled && !p.PDFPreviewEnabled && p.PDFPreviewURL == "" {
			return "" // nothing was on, nothing to do
		}
		if enabled && p.ProductType == "digital" {
			return clear("Preview PDF butuh file yang diupload. Upload file PDF dulu.")
		}
		return clear("")
	}

	// Already current: same file, same page count.
	if p.PDFPreviewEnabled && p.PDFPreviewURL != "" &&
		p.PDFPreviewSource == p.DigitalFileURL && p.PDFPreviewPages == pages {
		return ""
	}

	srcKey := ownKey(p.DigitalFileURL)
	if srcKey == "" {
		return clear("Preview hanya bisa dibuat dari file yang diupload ke SellOn, bukan dari link luar.")
	}
	if !h.storage.IsConfigured() {
		return clear("Penyimpanan file belum aktif, preview belum bisa dibuat.")
	}

	obj, err := h.storage.Get(ctx, srcKey, "")
	if err != nil {
		h.logger.Error("pdf preview: read source", "err", err, "product", p.ID)
		return clear("File digital tidak bisa dibaca untuk membuat preview. Coba simpan lagi.")
	}
	src, err := io.ReadAll(io.LimitReader(obj.Body, pdfPreviewMaxSource+1))
	obj.Body.Close()
	if err != nil {
		return clear("File digital tidak bisa dibaca untuk membuat preview. Coba simpan lagi.")
	}
	if len(src) > pdfPreviewMaxSource {
		return clear("File terlalu besar untuk dibuatkan preview.")
	}

	res, err := pdfpreview.Cut(src, pages)
	switch {
	case errors.Is(err, pdfpreview.ErrNotPDF):
		return clear("Preview hanya tersedia untuk file PDF.")
	case errors.Is(err, pdfpreview.ErrEncrypted):
		return clear("PDF dikunci password, jadi preview tidak bisa dibuat. Upload versi tanpa password.")
	case err != nil:
		h.logger.Warn("pdf preview: cut", "err", err, "product", p.ID)
		return clear("PDF ini tidak bisa dibaca untuk membuat preview.")
	}

	key, err := storage.RandomKey(storeID.String()+"/digital-preview", "pdf")
	if err != nil {
		return clear("Preview gagal dibuat. Coba simpan lagi.")
	}
	up, err := h.storage.Upload(ctx, key, "application/pdf", res.PDF)
	if err != nil {
		h.logger.Error("pdf preview: upload", "err", err, "product", p.ID)
		return clear("Preview gagal diunggah. Coba simpan lagi.")
	}

	st := repository.PDFPreviewState{
		Enabled: true, Pages: pages, URL: up.PublicURL,
		Source: p.DigitalFileURL, TotalPages: res.TotalPages,
	}
	if err := h.products.SetPDFPreview(ctx, storeID, p.ID, st); err != nil {
		h.logger.Error("pdf preview: save", "err", err, "product", p.ID)
		h.deletePreviewObject(storeID, key)
		return "Preview gagal disimpan. Coba simpan lagi."
	}
	if oldPreviewKey != "" && oldPreviewKey != key {
		h.deletePreviewObject(storeID, oldPreviewKey)
	}
	p.PDFPreviewEnabled, p.PDFPreviewPages = true, pages
	p.PDFPreviewURL, p.PDFPreviewSource, p.PDFPreviewTotalPages = up.PublicURL, p.DigitalFileURL, res.TotalPages
	return ""
}

// deletePreviewObject removes a superseded preview in the background — an
// orphan costs a few KB, a blocked save costs the seller.
func (h *ProductHandler) deletePreviewObject(storeID uuid.UUID, key string) {
	if h.storage == nil || !strings.HasPrefix(key, storeID.String()+"/") {
		return
	}
	go func() {
		if err := h.storage.DeleteObjects(context.Background(), []string{key}); err != nil {
			h.logger.Warn("pdf preview: delete old object", "err", err, "key", key)
		}
	}()
}
