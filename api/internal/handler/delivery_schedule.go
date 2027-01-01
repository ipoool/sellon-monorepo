package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sellon/sellon/api/internal/auth"
	"github.com/sellon/sellon/api/internal/domain/feature"
	"github.com/sellon/sellon/api/internal/pkg/response"
	"github.com/sellon/sellon/api/internal/repository"
)

const (
	// deliveryHorizonDays is how far ahead a buyer may book. It also covers a
	// pre-order taken a season early; past it, the PO date alone applies.
	deliveryHorizonDays   = 120
	maxDeliveryPrepDays   = 60
	maxDeliveryClosedDays = 30
)

// deliveryRange is a stretch of closed days, both ends included.
type deliveryRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// deliverySchedule is stores.delivery_schedule. All dates are WIB calendar
// days as YYYY-MM-DD, so they compare as text.
type deliverySchedule struct {
	Enabled bool `json:"enabled"`
	// PrepDays: an order placed today ships in this many days at the earliest.
	PrepDays int `json:"prep_days"`
	// ClosedWeekdays: days of the week nothing ships, 0 = Sunday.
	ClosedWeekdays []int           `json:"closed_weekdays"`
	Closed         []deliveryRange `json:"closed"`
}

// normalize validates a seller's input. Ranges already over are dropped so
// the list does not fill up with past holidays.
func (d deliverySchedule) normalize(now time.Time) (deliverySchedule, error) {
	if d.PrepDays < 0 || d.PrepDays > maxDeliveryPrepDays {
		return d, errors.New("lama persiapan harus 0 sampai 60 hari")
	}
	days := []int{}
	for _, w := range d.ClosedWeekdays {
		if w < 0 || w > 6 {
			return d, errors.New("hari libur tidak valid")
		}
		if !slices.Contains(days, w) {
			days = append(days, w)
		}
	}
	if len(days) == 7 {
		return d, errors.New("sisakan minimal satu hari untuk mengirim")
	}
	slices.Sort(days)
	today := now.In(wib).Format(time.DateOnly)
	ranges := []deliveryRange{}
	for _, c := range d.Closed {
		from, fErr := time.Parse(time.DateOnly, strings.TrimSpace(c.From))
		to, tErr := time.Parse(time.DateOnly, strings.TrimSpace(c.To))
		if fErr != nil || tErr != nil {
			return d, errors.New("isi tanggal mulai dan selesai libur")
		}
		if to.Before(from) {
			return d, errors.New("tanggal selesai libur tidak boleh sebelum tanggal mulai")
		}
		if r := (deliveryRange{from.Format(time.DateOnly), to.Format(time.DateOnly)}); r.To >= today {
			ranges = append(ranges, r)
		}
	}
	if len(ranges) > maxDeliveryClosedDays {
		return d, errors.New("maksimal 30 tanggal libur")
	}
	slices.SortFunc(ranges, func(a, b deliveryRange) int { return strings.Compare(a.From, b.From) })
	d.ClosedWeekdays, d.Closed = days, ranges
	return d, nil
}

// dates lists the days a buyer ordering at `now` may pick.
func (d deliverySchedule) dates(now time.Time) []string {
	out := []string{}
	if !d.Enabled {
		return out
	}
	local := now.In(wib)
	for i := max(d.PrepDays, 0); i <= deliveryHorizonDays; i++ {
		t := local.AddDate(0, 0, i)
		day := t.Format(time.DateOnly)
		if slices.Contains(d.ClosedWeekdays, int(t.Weekday())) ||
			slices.ContainsFunc(d.Closed, func(c deliveryRange) bool { return day >= c.From && day <= c.To }) {
			continue
		}
		out = append(out, day)
	}
	return out
}

// deliveryDates is what this store offers right now: empty unless the seller
// turned it on AND the plan still includes it. A failed plan read counts as
// "not included", which only means the buyer is not asked for a date.
func (h *StorefrontHandler) deliveryDates(ctx context.Context, store *repository.Store) []string {
	var d deliverySchedule
	if err := json.Unmarshal(store.DeliverySchedule, &d); err != nil || !d.Enabled {
		return []string{}
	}
	plan, err := h.subs.GetPlan(ctx, store.ID)
	if err != nil || !feature.EntitlementsFor(plan, nil).Has(feature.DeliveryDate) {
		return []string{}
	}
	return d.dates(time.Now())
}

// resolveShipDate settles the day an order ships. poDate is the earliest day
// its pre-order lines allow (nil = none). chosen is true when the buyer picked
// the day. msg is the buyer-facing refusal.
func resolveShipDate(offered []string, picked string, poDate *time.Time) (date *time.Time, chosen bool, msg string) {
	floor := dateOnly(poDate)
	open := slices.DeleteFunc(slices.Clone(offered), func(d string) bool { return d < floor })
	if len(open) == 0 {
		return poDate, false, ""
	}
	picked = strings.TrimSpace(picked)
	if picked == "" {
		return nil, false, "pilih tanggal kirim dulu. Kalau pilihannya tidak muncul, muat ulang halaman"
	}
	if !slices.Contains(open, picked) {
		return nil, false, "tanggal kirim itu sudah tidak tersedia. Muat ulang halaman lalu pilih tanggal lain"
	}
	t, err := time.Parse(time.DateOnly, picked)
	if err != nil {
		return nil, false, "tanggal kirim tidak valid"
	}
	return &t, true, ""
}

// PUT /api/v1/store/delivery-schedule
func (h *StoreHandler) UpdateDeliverySchedule(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	store, err := h.stores.FindByOwnerID(r.Context(), uid)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "toko belum dibuat")
		return
	}
	var in deliverySchedule
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid body")
		return
	}
	clean, err := in.normalize(time.Now())
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, _ := json.Marshal(clean)
	if err := h.stores.UpdateDeliverySchedule(r.Context(), store.ID, raw); err != nil {
		h.logger.Error("update delivery schedule", "err", err)
		response.Error(w, http.StatusInternalServerError, "gagal menyimpan")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"delivery_schedule": clean})
}
