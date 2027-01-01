package handler

// Pre-order checkout against a real Postgres. Skipped unless
// TEST_DATABASE_URL is set.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sellon/sellon/api/internal/audit"
	"github.com/sellon/sellon/api/internal/email"
	"github.com/sellon/sellon/api/internal/repository"
)

func preorderTestHandler(pool *pgxpool.Pool) *StorefrontHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewStorefrontHandler(
		repository.NewStoreRepo(pool), repository.NewProductRepo(pool), repository.NewVariantRepo(pool),
		repository.NewOrderRepo(pool), repository.NewBankAccountRepo(pool), repository.NewCategoryRepo(pool),
		repository.NewPromoRepo(pool), repository.NewPaymentRepo(pool),
		nil, nil,
		repository.NewSubscriptionRepo(pool), repository.NewPlanRepo(pool), repository.NewUserRepo(pool),
		repository.NewWATemplateRepo(pool), repository.NewModifierRepo(pool), repository.NewTableRepo(pool),
		repository.NewShippingRateRepo(pool),
		nil, nil, &email.Mailer{}, nil, nil,
		audit.New(repository.NewAuditRepo(pool), repository.NewUserRepo(pool), logger), "http://localhost", 0, logger)
}

func TestPreorderCheckout(t *testing.T) {
	pool := adminTestPool(t)
	ctx := context.Background()
	h := preorderTestHandler(pool)
	sfx := adminRandSuffix()

	var userID, storeID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ($1, 'Seller') RETURNING id`,
		"po-"+sfx+"@example.com").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	slug := "po-" + sfx
	// A courier whitelist nothing matches, so checkout asks for no shipping pick.
	if err := pool.QueryRow(ctx, `INSERT INTO stores (owner_id, slug, name, enabled_couriers)
		VALUES ($1, $2, 'PO Store', '{none}') RETURNING id`,
		userID, slug).Scan(&storeID); err != nil {
		t.Fatal(err)
	}

	today := time.Now().In(time.FixedZone("WIB", 7*3600))
	day := func(n int) *time.Time {
		d := today.AddDate(0, 0, n)
		u := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
		return &u
	}
	products := repository.NewProductRepo(pool)
	mk := func(name string, closeDate, ship *time.Time) *repository.Product {
		t.Helper()
		p, err := products.Create(ctx, repository.SaveProductInput{
			StoreID: storeID, Name: name, Slug: name, PriceCents: 100000, Stock: 3,
			Status: "active", PhotoURLs: []string{}, ProductType: "physical", AccessValidityUnit: "lifetime",
			PreorderEnabled: closeDate != nil, PreorderCloseDate: closeDate, PreorderShipDate: ship,
		})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	ready := mk("ready", nil, nil)
	poEarly := mk("po-early", day(0), day(10)) // closes today: still open
	poLate := mk("po-late", day(5), day(20))
	closed := mk("po-closed", day(-1), day(10))

	r := chi.NewRouter()
	r.Post("/s/{slug}/orders", h.CreateOrder)
	r.Get("/s/{slug}/orders/{number}", h.GetOrder)
	r.Get("/s/{slug}", h.GetStore)

	order := func(qty int, ps ...*repository.Product) (int, map[string]any) {
		t.Helper()
		items := []map[string]any{}
		for _, p := range ps {
			items = append(items, map[string]any{"product_id": p.ID.String(), "quantity": qty})
		}
		raw, _ := json.Marshal(map[string]any{
			"customer_name": "Sari", "customer_whatsapp": "081234567890",
			"customer_address": "Jl. Mawar 1", "customer_city": "Bandung", "items": items,
		})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/s/"+slug+"/orders", bytes.NewReader(raw)))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	buyerView := func(number any) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/"+slug+"/orders/"+number.(string), nil))
		var out struct {
			Order map[string]any `json:"order"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Order
	}

	if code, out := order(1, ready, closed); code != http.StatusConflict {
		t.Fatalf("closed PO must be refused, got %d %v", code, out)
	}

	code, out := order(1, ready)
	if code != http.StatusCreated {
		t.Fatalf("ready order: %d %v", code, out)
	}
	if v := buyerView(out["order_number"]); v["is_preorder"] != false || v["ship_date"] != "" {
		t.Fatalf("ready order must carry no ship date: %v %v", v["is_preorder"], v["ship_date"])
	}

	code, out = order(1, ready, poLate, poEarly)
	if code != http.StatusCreated {
		t.Fatalf("mixed order: %d %v", code, out)
	}
	number := out["order_number"]
	want := day(20).Format(time.DateOnly)
	if v := buyerView(number); v["is_preorder"] != true || v["ship_date"] != want {
		t.Fatalf("mixed cart ships on the latest PO date %s, got %v %v", want, v["is_preorder"], v["ship_date"])
	}

	// The promise is a snapshot: moving the product's date leaves it alone.
	if _, err := pool.Exec(ctx, `UPDATE products SET preorder_ship_date = preorder_ship_date + 30 WHERE id = $1`, poLate.ID); err != nil {
		t.Fatal(err)
	}
	if v := buyerView(number); v["ship_date"] != want {
		t.Fatalf("order date moved with the product: %v", v["ship_date"])
	}

	// Stock is the PO quota: 3, one sold, so 3 more must fail.
	if code, out := order(3, poLate); code != http.StatusBadRequest {
		t.Fatalf("PO quota not enforced: %d %v", code, out)
	}

	// The list and detail reads carry the columns too.
	orders := repository.NewOrderRepo(pool)
	rows, err := orders.ListByStore(ctx, storeID, 10)
	if err != nil || len(rows) != 2 || !rows[0].IsPreorder || dateOnly(rows[0].ShipDate) != want {
		t.Fatalf("list: err=%v rows=%+v", err, rows)
	}
	full, err := orders.FindByID(ctx, storeID, rows[0].ID)
	if err != nil || !full.IsPreorder || dateOnly(full.ShipDate) != want {
		t.Fatalf("detail: err=%v", err)
	}

	// Storefront: a closed PO is listed but reports nothing left to buy.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/"+slug, nil))
	var page struct {
		Products []publicProductDTO `json:"products"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	seen := map[string]publicProductDTO{}
	for _, p := range page.Products {
		seen[p.ID] = p
	}
	if c := seen[closed.ID.String()]; c.Preorder == nil || !c.Preorder.Closed || c.Stock != 0 {
		t.Fatalf("closed PO in storefront: %+v", c)
	}
	if o := seen[poEarly.ID.String()]; o.Preorder == nil || o.Preorder.Closed || o.Stock != 2 {
		t.Fatalf("PO closing today must still be open: %+v", o)
	}
	if seen[ready.ID.String()].Preorder != nil {
		t.Fatal("ready product must carry no preorder block")
	}
}

func TestProductInputPreorder(t *testing.T) {
	base := productInput{Name: "Nastar", PreorderEnabled: true}
	for name, tc := range map[string]struct {
		close, ship, kind string
		wantErr, wantOn   bool
	}{
		"valid":             {"2027-02-20", "2027-03-01", "physical", false, true},
		"same day":          {"2027-02-20", "2027-02-20", "physical", false, true},
		"ship before close": {"2027-03-01", "2027-02-20", "physical", true, false},
		"missing ship":      {"2027-03-01", "", "physical", true, false},
		"garbage":           {"besok", "2027-03-01", "physical", true, false},
	} {
		in := base
		in.PreorderCloseDate, in.PreorderShipDate, in.ProductType = tc.close, tc.ship, tc.kind
		got, err := in.sanitize()
		if (err != nil) != tc.wantErr || got.PreorderEnabled != tc.wantOn {
			t.Errorf("%s: err=%v enabled=%v", name, err, got.PreorderEnabled)
		}
	}
	// Digital products cannot be on pre-order, whatever the client sends.
	d := productInput{Name: "Ebook", ProductType: "digital", DigitalInstructions: "x",
		PreorderEnabled: true, PreorderCloseDate: "2027-02-20", PreorderShipDate: "2027-03-01"}
	if got, err := d.sanitize(); err != nil || got.PreorderEnabled || got.PreorderCloseDate != nil {
		t.Errorf("digital: err=%v %+v", err, got.PreorderEnabled)
	}
}

func TestPreorderClosedUsesWIB(t *testing.T) {
	day := time.Date(2027, 2, 20, 0, 0, 0, 0, time.UTC)
	p := &repository.Product{PreorderEnabled: true, PreorderCloseDate: &day, PreorderShipDate: &day}
	if p.PreorderClosed(time.Date(2027, 2, 20, 16, 59, 0, 0, time.UTC)) { // 23:59 WIB
		t.Error("closed before the day ended in WIB")
	}
	if !p.PreorderClosed(time.Date(2027, 2, 20, 17, 0, 0, 0, time.UTC)) { // 00:00 WIB on the 21st
		t.Error("still open after midnight WIB")
	}
}
