package handler

// Integration test for the PDF preview sync (real Postgres, in-memory object
// storage). Skipped unless TEST_DATABASE_URL is set.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sellon/sellon/api/internal/repository"
	"github.com/sellon/sellon/api/internal/storage"
)

type memStorage struct {
	mu   sync.Mutex
	objs map[string][]byte
}

func (m *memStorage) IsConfigured() bool { return true }
func (m *memStorage) Upload(_ context.Context, path, _ string, body []byte) (*storage.UploadResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objs[path] = append([]byte(nil), body...)
	return &storage.UploadResult{Path: path, PublicURL: "https://files.test/" + path}, nil
}
func (m *memStorage) PathFromPublicURL(u string) string {
	return strings.TrimPrefix(u, "https://files.test/")
}
func (m *memStorage) DeleteObjects(_ context.Context, paths []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range paths {
		delete(m.objs, p)
	}
	return nil
}
func (m *memStorage) Get(_ context.Context, key, _ string) (*storage.Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.objs[key]
	if !ok {
		return nil, storage.ErrObjectNotFound
	}
	return &storage.Object{Body: io.NopCloser(bytes.NewReader(b))}, nil
}
func (m *memStorage) has(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.objs[key]
	return ok
}

func testPDF(n int) []byte {
	var b bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	b.WriteString("%PDF-1.4\n")
	kids := ""
	for i := 0; i < n; i++ {
		kids += fmt.Sprintf("%d 0 R ", 4+i*2)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, n))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i := 0; i < n; i++ {
		s := fmt.Sprintf("BT /F1 24 Tf 72 720 Td (Halaman %d) Tj ET", i+1)
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+i*2))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(s), s))
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, x)
	return b.Bytes()
}

func eventually(t *testing.T, cond func() bool, what string) {
	t.Helper()
	for i := 0; i < 50; i++ {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func TestPDFPreviewSyncLifecycle(t *testing.T) {
	pool := adminTestPool(t)
	defer pool.Close()
	ctx := context.Background()
	mem := &memStorage{objs: map[string][]byte{}}
	products := repository.NewProductRepo(pool)
	h := &ProductHandler{products: products, storage: mem, logger: slog.New(slog.NewTextHandler(os.Stderr, nil))}

	var userID, storeID, productID uuid.UUID
	sfx := adminRandSuffix()
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ($1, 'Fx') RETURNING id`, "pdfprev-"+sfx+"@example.com").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO stores (owner_id, slug, name) VALUES ($1, $2, 'Fx') RETURNING id`, userID, "pdfprev-"+sfx).Scan(&storeID); err != nil {
		t.Fatal(err)
	}
	srcKey := storeID.String() + "/digital/ebook.pdf"
	_, _ = mem.Upload(ctx, srcKey, "application/pdf", testPDF(12))
	if err := pool.QueryRow(ctx, `INSERT INTO products (store_id, name, slug, product_type, price_cents, digital_file_url)
		VALUES ($1, 'Ebook', $2, 'digital', 100, $3) RETURNING id`, storeID, "ebook-"+sfx, "https://files.test/"+srcKey).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	load := func() *repository.Product {
		p, err := products.FindByID(ctx, storeID, productID)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	// Turn on with 3 pages: a separate 3-page object is made.
	if w := h.syncPDFPreview(ctx, storeID, load(), true, 3); w != "" {
		t.Fatalf("unexpected warning: %s", w)
	}
	p := load()
	if !p.PDFPreviewEnabled || p.PDFPreviewURL == "" || p.PDFPreviewTotalPages != 12 || p.PDFPreviewPages != 3 {
		t.Fatalf("preview not recorded: %+v", p)
	}
	firstKey := mem.PathFromPublicURL(p.PDFPreviewURL)
	if firstKey == srcKey || !strings.HasPrefix(firstKey, storeID.String()+"/digital-preview/") {
		t.Fatalf("preview must be its own object under digital-preview/, got %q", firstKey)
	}
	if bytes.Contains(mem.objs[firstKey], []byte("Halaman 4")) {
		t.Fatal("preview object contains pages past the limit")
	}

	// Saving again unchanged does not regenerate.
	_ = h.syncPDFPreview(ctx, storeID, load(), true, 3)
	if load().PDFPreviewURL != p.PDFPreviewURL {
		t.Fatal("unchanged save regenerated the preview")
	}

	// Changing the page count regenerates and removes the old object.
	_ = h.syncPDFPreview(ctx, storeID, load(), true, 5)
	p2 := load()
	if p2.PDFPreviewURL == p.PDFPreviewURL || p2.PDFPreviewPages != 5 {
		t.Fatalf("page change did not regenerate: %+v", p2)
	}
	eventually(t, func() bool { return !mem.has(firstKey) }, "old preview object deleted")

	// Turning it off clears the URL and deletes the object.
	secondKey := mem.PathFromPublicURL(p2.PDFPreviewURL)
	_ = h.syncPDFPreview(ctx, storeID, load(), false, 5)
	if p3 := load(); p3.PDFPreviewEnabled || p3.PDFPreviewURL != "" {
		t.Fatalf("disable left a preview: %+v", p3)
	}
	eventually(t, func() bool { return !mem.has(secondKey) }, "preview object deleted on disable")

	// A deliverable that is not a PDF gives a warning, no preview.
	notPDF := storeID.String() + "/digital/bonus.zip"
	_, _ = mem.Upload(ctx, notPDF, "application/zip", []byte("PK\x03\x04zip"))
	if _, err := pool.Exec(ctx, `UPDATE products SET digital_file_url = $2 WHERE id = $1`, productID, "https://files.test/"+notPDF); err != nil {
		t.Fatal(err)
	}
	if w := h.syncPDFPreview(ctx, storeID, load(), true, 3); !strings.Contains(w, "PDF") {
		t.Fatalf("non-PDF should warn, got %q", w)
	}
	if load().PDFPreviewURL != "" {
		t.Fatal("non-PDF produced a preview")
	}

	// Another store's object is never read (cross-tenant guard).
	foreign := uuid.NewString() + "/digital/secret.pdf"
	_, _ = mem.Upload(ctx, foreign, "application/pdf", testPDF(3))
	if _, err := pool.Exec(ctx, `UPDATE products SET digital_file_url = $2 WHERE id = $1`, productID, "https://files.test/"+foreign); err != nil {
		t.Fatal(err)
	}
	if w := h.syncPDFPreview(ctx, storeID, load(), true, 3); w == "" || load().PDFPreviewURL != "" {
		t.Fatal("preview was cut from another store's file")
	}
}
