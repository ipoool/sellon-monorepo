package pdfpreview

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// makePDF builds a minimal valid PDF with n pages, each printing its number.
func makePDF(n int) []byte {
	var b bytes.Buffer
	offsets := []int{}
	obj := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	b.WriteString("%PDF-1.4\n")
	// 1 catalog, 2 pages tree, 3 font, then (page, content) pairs.
	kids := ""
	for i := 0; i < n; i++ {
		kids += fmt.Sprintf("%d 0 R ", 4+i*2)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, n))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i := 0; i < n; i++ {
		stream := fmt.Sprintf("BT /F1 24 Tf 72 720 Td (Halaman %d) Tj ET", i+1)
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+i*2))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return b.Bytes()
}

func pageCount(t *testing.T, pdf []byte) int {
	t.Helper()
	n, err := api.PageCount(bytes.NewReader(pdf), config())
	if err != nil {
		t.Fatalf("output is not a readable PDF: %v", err)
	}
	return n
}

func TestCutKeepsOnlyLeadingPages(t *testing.T) {
	src := makePDF(10)
	res, err := Cut(src, 3)
	if err != nil {
		t.Fatalf("cut: %v", err)
	}
	if res.Pages != 3 || res.TotalPages != 10 {
		t.Fatalf("pages=%d total=%d, want 3/10", res.Pages, res.TotalPages)
	}
	if got := pageCount(t, res.PDF); got != 3 {
		t.Fatalf("preview has %d pages, want 3", got)
	}
	// The point of the feature: later pages must not be in the preview.
	if bytes.Contains(res.PDF, []byte("Halaman 4")) || bytes.Contains(res.PDF, []byte("Halaman 10")) {
		t.Fatal("preview still contains pages beyond the limit")
	}
}

func TestCutShorterThanLimitAndClamps(t *testing.T) {
	res, err := Cut(makePDF(2), 5)
	if err != nil || res.Pages != 2 || pageCount(t, res.PDF) != 2 {
		t.Fatalf("short source: res=%+v err=%v", res, err)
	}
	res, err = Cut(makePDF(60), 999)
	if err != nil || res.Pages != MaxPages {
		t.Fatalf("clamp: pages=%d err=%v, want %d", res.Pages, err, MaxPages)
	}
	res, err = Cut(makePDF(4), 0)
	if err != nil || res.Pages != 1 {
		t.Fatalf("zero pages should mean 1: %+v %v", res, err)
	}
}

func TestCutRejectsNonPDF(t *testing.T) {
	if _, err := Cut([]byte("PK\x03\x04 a zip file"), 3); !errors.Is(err, ErrNotPDF) {
		t.Fatalf("zip accepted as PDF: %v", err)
	}
	if _, err := Cut([]byte("%PDF-1.4\ngarbage"), 3); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("broken PDF: want ErrUnreadable, got %v", err)
	}
}
