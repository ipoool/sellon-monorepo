package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/sellon/sellon/api/internal/repository"
)

func TestDeliveryScheduleDates(t *testing.T) {
	// Friday 1 Jan 2027, 00:30 WIB: still Thursday in UTC.
	now := time.Date(2026, 12, 31, 17, 30, 0, 0, time.UTC)
	d, err := deliverySchedule{
		Enabled: true, PrepDays: 1, ClosedWeekdays: []int{0, 0},
		Closed: []deliveryRange{{"2027-01-05", "2027-01-06"}, {"2026-12-01", "2026-12-02"}},
	}.normalize(now)
	if err != nil || len(d.Closed) != 1 || len(d.ClosedWeekdays) != 1 {
		t.Fatalf("normalize: %+v %v", d, err)
	}
	got := d.dates(now)
	want := []string{"2027-01-02", "2027-01-04", "2027-01-07"} // Sunday 3rd and the holiday skipped
	if len(got) < 3 || !slices.Equal(got[:3], want) {
		t.Fatalf("dates = %v, want %v first", got, want)
	}
	if got[len(got)-1] > "2027-05-01" {
		t.Fatalf("past the horizon: %s", got[len(got)-1])
	}
	for name, bad := range map[string]deliverySchedule{
		"all week closed": {ClosedWeekdays: []int{0, 1, 2, 3, 4, 5, 6}},
		"weekday":         {ClosedWeekdays: []int{7}},
		"prep":            {PrepDays: 61},
		"reversed":        {Closed: []deliveryRange{{"2027-02-02", "2027-02-01"}}},
		"blank":           {Closed: []deliveryRange{{"", ""}}},
	} {
		if _, err := bad.normalize(now); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestShipDayFilterUsesWIB(t *testing.T) {
	now := time.Date(2027, 1, 1, 18, 0, 0, 0, time.UTC) // 01:00 WIB on the 2nd
	if a, b, c := shipDayFilter("today", now), shipDayFilter("tomorrow", now), shipDayFilter("x", now); a != "2027-01-02" || b != "2027-01-03" || c != "" {
		t.Fatalf("got %q %q %q", a, b, c)
	}
}

func TestDeliveryDateCheckout(t *testing.T) {
	pool := adminTestPool(t)
	ctx := context.Background()
	h := preorderTestHandler(pool)
	sfx := adminRandSuffix()
	slug := "dd-" + sfx
	var userID, storeID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ($1, 'Seller') RETURNING id`,
		slug+"@example.com").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO stores (owner_id, slug, name, enabled_couriers, delivery_schedule)
		VALUES ($1, $2, 'Dapur', '{none}', '{"enabled":true,"prep_days":2}') RETURNING id`, userID, slug).Scan(&storeID); err != nil {
		t.Fatal(err)
	}
	local := time.Now().In(wib)
	day := func(n int) string { return local.AddDate(0, 0, n).Format(time.DateOnly) }
	at := func(n int) *time.Time { d, _ := time.Parse(time.DateOnly, day(n)); return &d }
	products := repository.NewProductRepo(pool)
	mk := func(name, kind string, po bool) string {
		in := repository.SaveProductInput{StoreID: storeID, Name: name, Slug: name, PriceCents: 1000, Stock: 50,
			Status: "active", PhotoURLs: []string{}, ProductType: kind, AccessValidityUnit: "lifetime", DigitalInstructions: "x"}
		if po {
			in.PreorderEnabled, in.PreorderCloseDate, in.PreorderShipDate = true, at(5), at(10)
		}
		p, err := products.Create(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID.String()
	}
	cake, po, ebook := mk("cake", "physical", false), mk("po", "physical", true), mk("ebook", "digital", false)

	r := chi.NewRouter()
	r.Post("/s/{slug}/orders", h.CreateOrder)
	r.Get("/s/{slug}", h.GetStore)
	order := func(shipDate string, ids ...string) (int, string) {
		t.Helper()
		items := []map[string]any{}
		for _, id := range ids {
			items = append(items, map[string]any{"product_id": id, "quantity": 1})
		}
		raw, _ := json.Marshal(map[string]any{"customer_name": "Sari", "customer_whatsapp": "081234567890",
			"customer_email": "sari@example.com", "customer_address": "Jl. Mawar 1", "customer_city": "Bandung",
			"items": items, "ship_date": shipDate})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/s/"+slug+"/orders", bytes.NewReader(raw)))
		var out struct {
			Number string `json:"order_number"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out.Number
	}
	stored := func(number string) (date string, chosen, isPO bool) {
		t.Helper()
		var d *time.Time
		if err := pool.QueryRow(ctx, `SELECT ship_date, ship_date_chosen, is_preorder FROM orders WHERE store_id=$1 AND order_number=$2`,
			storeID, number).Scan(&d, &chosen, &isPO); err != nil {
			t.Fatal(err)
		}
		return dateOnly(d), chosen, isPO
	}
	offered := func() []string {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/"+slug, nil))
		var out struct {
			Store publicStoreDTO `json:"store"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Store.DeliveryDates
	}

	// Free plan: the saved schedule is inert and a sent date is ignored.
	if got := offered(); len(got) != 0 {
		t.Fatalf("Free store offers dates: %v", got)
	}
	code, n := order(day(3), cake)
	if code != http.StatusCreated {
		t.Fatalf("free order: %d", code)
	}
	if d, chosen, _ := stored(n); d != "" || chosen {
		t.Fatalf("free order stored %q %v", d, chosen)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO subscriptions (store_id, plan, status, current_period_end)
		VALUES ($1, 'pro', 'active', now() + interval '30 days')
		ON CONFLICT (store_id) DO UPDATE SET plan='pro', status='active', current_period_end=excluded.current_period_end`, storeID); err != nil {
		t.Fatal(err)
	}
	if got := offered(); len(got) == 0 || got[0] != day(2) {
		t.Fatalf("Pro store dates: %v", got)
	}
	for name, d := range map[string]string{"none": "", "inside prep time": day(1), "garbage": "besok", "too far": day(400)} {
		if code, _ := order(d, cake); code != http.StatusBadRequest {
			t.Errorf("%s: got %d", name, code)
		}
	}
	if code, _ := order(day(9), cake, po); code != http.StatusBadRequest {
		t.Errorf("date before the PO ships: got %d", code)
	}
	code, n = order(day(3), cake)
	if code != http.StatusCreated {
		t.Fatalf("picked date: %d", code)
	}
	if d, chosen, isPO := stored(n); d != day(3) || !chosen || isPO {
		t.Fatalf("stored %q %v %v", d, chosen, isPO)
	}
	code, n = order(day(12), cake, po)
	if code != http.StatusCreated {
		t.Fatalf("PO with date: %d", code)
	}
	if d, chosen, isPO := stored(n); d != day(12) || !chosen || !isPO {
		t.Fatalf("PO stored %q %v %v", d, chosen, isPO)
	}
	code, n = order("", ebook)
	if code != http.StatusCreated {
		t.Fatalf("digital order must not need a date: %d", code)
	}
	if d, _, _ := stored(n); d != "" {
		t.Fatalf("digital order got a ship date %q", d)
	}

	// Seller's day filter.
	rows, total, err := repository.NewOrderRepo(pool).List(ctx, repository.ListOrdersFilter{StoreID: storeID, ShipDate: day(3), Limit: 10})
	if err != nil || total != 1 || len(rows) != 1 || !rows[0].ShipDateChosen {
		t.Fatalf("filter: total=%d rows=%d err=%v", total, len(rows), err)
	}
}
