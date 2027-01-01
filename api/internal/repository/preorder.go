package repository

import "time"

// wib is the zone every pre-order date is read in. Indonesia's western zone
// has no DST, so a fixed offset is exact and needs no tzdata in the image.
var wib = time.FixedZone("WIB", 7*3600)

// PreorderClosed reports whether the PO window is over at `now`. The close
// date itself is still open: "PO sampai 20 Februari" ends when the 21st
// starts in WIB.
func (p *Product) PreorderClosed(now time.Time) bool {
	if !p.PreorderEnabled || p.PreorderCloseDate == nil {
		return false
	}
	return now.In(wib).Format(time.DateOnly) > p.PreorderCloseDate.Format(time.DateOnly)
}

// LatestPreorderShipDate is the day a whole order can leave: everything goes
// in one parcel, so the slowest pre-order line decides. nil = no PO line.
func LatestPreorderShipDate(items []OrderItemInput) *time.Time {
	var latest *time.Time
	for _, it := range items {
		if it.PreorderShipDate != nil && (latest == nil || it.PreorderShipDate.After(*latest)) {
			latest = it.PreorderShipDate
		}
	}
	return latest
}
