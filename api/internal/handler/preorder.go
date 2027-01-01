package handler

import (
	"errors"
	"strings"
	"time"

	"github.com/sellon/sellon/api/internal/email"
	"github.com/sellon/sellon/api/internal/repository"
)

// dateOnly renders a DATE column as YYYY-MM-DD, "" when unset.
func dateOnly(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

// parsePreorderDates validates the seller's PO window. A close date in the
// past is allowed on purpose: it simply means the PO is closed, and refusing it
// would block every other edit to a product whose PO has ended.
func parsePreorderDates(closeRaw, shipRaw string) (closeDate, shipDate *time.Time, err error) {
	c, cErr := time.Parse(time.DateOnly, strings.TrimSpace(closeRaw))
	if cErr != nil {
		return nil, nil, errors.New("tanggal tutup PO wajib diisi")
	}
	s, sErr := time.Parse(time.DateOnly, strings.TrimSpace(shipRaw))
	if sErr != nil {
		return nil, nil, errors.New("tanggal mulai kirim wajib diisi")
	}
	if s.Before(c) {
		return nil, nil, errors.New("tanggal mulai kirim tidak boleh sebelum tanggal tutup PO")
	}
	return &c, &s, nil
}

// publicPreorderDTO is what a buyer sees of a PO product.
type publicPreorderDTO struct {
	CloseDate string `json:"close_date"`
	ShipDate  string `json:"ship_date"`
	Closed    bool   `json:"closed"`
}

// toPublicPreorder returns nil for a product that ships as usual.
func toPublicPreorder(p *repository.Product, now time.Time) *publicPreorderDTO {
	if !p.PreorderEnabled || p.PreorderCloseDate == nil || p.PreorderShipDate == nil {
		return nil
	}
	return &publicPreorderDTO{
		CloseDate: dateOnly(p.PreorderCloseDate),
		ShipDate:  dateOnly(p.PreorderShipDate),
		Closed:    p.PreorderClosed(now),
	}
}

// shipDateEmailLine is appended to the item list in both order emails.
func shipDateEmailLine(o *repository.Order) string {
	switch {
	case o.ShipDate == nil:
		return ""
	case o.ShipDateChosen:
		return "\n\nTanggal kirim: " + email.FormatIndoDate(*o.ShipDate)
	default:
		return "\n\nPre-order: dikirim mulai " + email.FormatIndoDate(*o.ShipDate)
	}
}
