// Package pdfpreview cuts the first pages out of a PDF so a would-be buyer
// can read a sample of a digital product before paying.
//
// The output is a new, self-contained PDF holding only the selected pages —
// never a viewer trick over the full file — because the full deliverable is
// served by an unauthenticated proxy and must stay unreachable until paid.
package pdfpreview

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// MaxPages is the most a seller may give away as a preview.
const MaxPages = 50

var (
	ErrNotPDF     = errors.New("file is not a PDF")
	ErrEncrypted  = errors.New("PDF is password protected")
	ErrUnreadable = errors.New("PDF could not be read")
)

func init() {
	// pdfcpu otherwise creates a config directory under $HOME on first use;
	// the API runs in a distroless image with no writable home.
	api.DisableConfigDir()
}

func config() *model.Configuration {
	conf := model.NewDefaultConfiguration()
	// Seller PDFs come from every exporter under the sun; relaxed mode
	// accepts the common small spec violations strict mode rejects.
	conf.ValidationMode = model.ValidationRelaxed
	return conf
}

// Result is a generated preview.
type Result struct {
	PDF        []byte
	Pages      int // pages in the preview
	TotalPages int // pages in the source
}

// Cut returns a PDF with the first `pages` pages of src (fewer when src is
// shorter). pages is clamped to 1..MaxPages.
func Cut(src []byte, pages int) (*Result, error) {
	if !bytes.HasPrefix(bytes.TrimLeft(src[:min(len(src), 1024)], "\x00\t\r\n "), []byte("%PDF-")) {
		return nil, ErrNotPDF
	}
	if pages < 1 {
		pages = 1
	}
	if pages > MaxPages {
		pages = MaxPages
	}
	conf := config()
	total, err := api.PageCount(bytes.NewReader(src), conf)
	if err != nil {
		return nil, classify(err)
	}
	if total < 1 {
		return nil, ErrUnreadable
	}
	n := min(pages, total)
	var out bytes.Buffer
	if err := api.Trim(bytes.NewReader(src), &out, []string{fmt.Sprintf("1-%d", n)}, conf); err != nil {
		return nil, classify(err)
	}
	return &Result{PDF: out.Bytes(), Pages: n, TotalPages: total}, nil
}

func classify(err error) error {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "password") || strings.Contains(msg, "encrypt") {
		return fmt.Errorf("%w: %v", ErrEncrypted, err)
	}
	return fmt.Errorf("%w: %v", ErrUnreadable, err)
}
