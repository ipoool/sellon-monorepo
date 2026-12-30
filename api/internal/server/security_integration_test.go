package server

// End-to-end checks of the access and pricing rules an attacker would try,
// through the real router against a real Postgres. Skipped unless
// TEST_DATABASE_URL is set (see CLAUDE.md).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sellon/sellon/api/internal/auth"
	"github.com/sellon/sellon/api/internal/config"
	"github.com/sellon/sellon/api/internal/db"
	"github.com/sellon/sellon/api/internal/repository"
)

const testSecret = "integration-test-secret-integration-test"

type secFixture struct {
	t       *testing.T
	h       http.Handler
	pool    *pgxpool.Pool
	slug    string
	storeID uuid.UUID
	product uuid.UUID
	cookie  map[string]string
	visitor int
}

func newSecFixture(t *testing.T) *secFixture {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := db.Migrate(dsn, logger); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	srv, err := New(&config.Config{
		Port: "0", Env: "development", JWTSecret: testSecret, JWTTTL: time.Hour,
		WebOrigin: "http://localhost:3000", WebhookBaseURL: "http://localhost:8080",
	}, logger, pool)
	if err != nil {
		t.Fatalf("server: %v", err)
	}

	f := &secFixture{t: t, h: srv.httpServer.Handler, pool: pool, cookie: map[string]string{}}
	users, members := repository.NewUserRepo(pool), repository.NewMembershipRepo(pool)
	jwt := auth.NewJWTService(testSecret, time.Hour)
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	ids := map[string]uuid.UUID{}
	for _, role := range []string{"owner", "admin", "staff"} {
		u, err := users.CreateWithPassword(ctx, role+"-"+suffix+"@example.com", role, "")
		if err != nil {
			t.Fatal(err)
		}
		ids[role] = u.ID
		// The JWT's iat has second precision; make sure it isn't considered
		// older than the row's sessions_valid_after.
		tok, _, err := jwt.Issue(u.ID)
		if err != nil {
			t.Fatal(err)
		}
		f.cookie[role] = tok
	}
	f.slug = "toko-" + suffix
	store, err := repository.NewStoreRepo(pool).Create(ctx, repository.CreateStoreInput{
		OwnerID: ids["owner"], Slug: f.slug, Name: "Toko Uji", City: "Bandung",
	})
	if err != nil {
		t.Fatal(err)
	}
	f.storeID = store.ID
	for _, role := range []string{"admin", "staff"} {
		if err := members.AddMember(ctx, store.ID, ids[role], repository.Role(role)); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO products (store_id, name, slug, price_cents, stock, weight_g, status)
		VALUES ($1, 'Kopi', 'kopi', 5000000, 1000, 1000, 'active') RETURNING id`,
		store.ID).Scan(&f.product); err != nil {
		t.Fatal(err)
	}
	return f
}

// do sends one request; every call comes from a new visitor behind Caddy and
// Cloudflare unless hdr says otherwise.
func (f *secFixture) do(role, method, path string, body any, hdr map[string]string) (int, map[string]any) {
	f.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, &buf)
	req.RemoteAddr = "172.18.0.1:5000"
	f.visitor++
	req.Header.Set("X-Forwarded-For", "162.158.10.20")
	req.Header.Set("CF-Connecting-IP", fmt.Sprintf("198.51.%d.%d", f.visitor/250, f.visitor%250+1))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if role != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: f.cookie[role]})
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestSecurityTeamRoles(t *testing.T) {
	f := newSecFixture(t)
	bank := map[string]any{"bank_name": "BCA", "holder_name": "Uji", "account_no": "1234567890", "account_holder": "Uji", "account_number": "1234567890"}

	if code, _ := f.do("staff", "POST", "/bank-accounts", bank, nil); code != http.StatusForbidden {
		t.Errorf("staff added a bank account: %d", code)
	}
	for _, role := range []string{"owner", "admin"} {
		if code, out := f.do(role, "POST", "/bank-accounts", bank, nil); code >= 300 {
			t.Errorf("%s could not add a bank account: %d %v", role, code, out)
		}
	}
	for path, method := range map[string]string{
		"/payments/midtrans": "PUT", "/payments/midtrans/rotate-webhook": "POST",
		"/store/custom-domain": "PUT", "/subscription/cancel": "POST",
		"/customers": "GET", "/customers/export": "GET", "/orders/export": "GET",
	} {
		if code, _ := f.do("staff", method, path, map[string]any{}, nil); code != http.StatusForbidden {
			t.Errorf("staff %s %s = %d, want 403", method, path, code)
		}
	}
	if code, _ := f.do("admin", "POST", "/subscription/cancel", nil, nil); code != http.StatusForbidden {
		t.Errorf("admin touched billing: %d", code)
	}
	for _, path := range []string{"/store", "/orders", "/products", "/subscription", "/categories"} {
		if code, out := f.do("staff", "GET", path, nil, nil); code != http.StatusOK {
			t.Errorf("staff lost access to %s: %d %v", path, code, out)
		}
	}
	refund := map[string]any{"action": "refund", "refund_reason": "x", "refund_amount_cents": 100}
	if code, _ := f.do("staff", "PATCH", "/orders/"+uuid.NewString()+"/status", refund, nil); code != http.StatusForbidden {
		t.Errorf("staff reached refund: %d", code)
	}
	if code, _ := f.do("owner", "PATCH", "/orders/"+uuid.NewString()+"/status", refund, nil); code == http.StatusForbidden {
		t.Error("owner was refused a refund")
	}
}

func (f *secFixture) order(extra map[string]any) (int, map[string]any) {
	body := map[string]any{
		"customer_name": "Budi", "customer_whatsapp": "081234567890",
		"customer_address": "Jl. Uji 1", "customer_city": "Surabaya", "payment_method": "Transfer Manual",
		"items": []map[string]any{{"product_id": f.product, "quantity": 2}},
	}
	for k, v := range extra {
		body[k] = v
	}
	return f.do("", "POST", "/storefront/"+f.slug+"/orders", body, nil)
}

func (f *secFixture) quote(city string, qty int) map[string]any {
	f.t.Helper()
	code, out := f.do("", "POST", "/storefront/"+f.slug+"/shipping/quote", map[string]any{
		"city": city, "items": []map[string]any{{"product_id": f.product, "quantity": qty}},
	}, nil)
	opts, _ := out["options"].([]any)
	if code != http.StatusOK || len(opts) == 0 {
		f.t.Fatalf("quote: %d %v", code, out)
	}
	return opts[0].(map[string]any)
}

func TestSecurityCourierPriceCannotBeForged(t *testing.T) {
	f := newSecFixture(t)
	const goods = 2 * 5000000
	opt := f.quote("Surabaya", 2)
	price := opt["price_rpah"].(float64) * 100

	// Honest checkout, even with a lying shipping_cents next to the token.
	code, out := f.order(map[string]any{"courier": "gratis", "shipping_cents": 0, "shipping_code": opt["code"], "shipping_token": opt["token"]})
	if code != http.StatusCreated || out["total_cents"].(float64) != goods+price {
		t.Fatalf("order total = %v (%d), want %v", out["total_cents"], code, goods+price)
	}
	var courier string
	if err := f.pool.QueryRow(context.Background(), `SELECT courier FROM orders WHERE store_id=$1`, f.storeID).Scan(&courier); err != nil || courier != "JNE REG" {
		t.Errorf("courier = %q (%v), want the quoted name", courier, err)
	}

	for name, extra := range map[string]map[string]any{
		"no token":                {"courier": "JNE REG", "shipping_code": "jne", "shipping_cents": 0},
		"nothing picked":          {},
		"offer for lighter goods": {"shipping_token": f.quote("Surabaya", 1)["token"]},
		"offer for nearer city":   {"shipping_token": f.quote("Bandung", 2)["token"]},
		"unknown table":           {"table_id": uuid.NewString()},
	} {
		if code, out := f.order(extra); code != http.StatusBadRequest {
			t.Errorf("%s: accepted with %d %v", name, code, out)
		}
	}

	// Legitimate zero-ongkir paths must survive.
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `UPDATE stores SET enabled_couriers = ARRAY['pos'] WHERE id=$1`, f.storeID); err != nil {
		t.Fatal(err)
	}
	if code, out := f.order(map[string]any{"courier": "JNE REG"}); code != http.StatusCreated || out["total_cents"].(float64) != goods {
		t.Errorf("order without any courier on offer: %d %v", code, out)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE stores SET enabled_couriers = '{}', free_shipping_threshold_cents = 100 WHERE id=$1`, f.storeID); err != nil {
		t.Fatal(err)
	}
	free := f.quote("Surabaya", 2)
	if free["price_rpah"].(float64) != 0 {
		t.Error("free ongkir not shown")
	}
	if code, out := f.order(map[string]any{"shipping_token": free["token"]}); code != http.StatusCreated || out["total_cents"].(float64) != goods {
		t.Errorf("free ongkir order: %d %v", code, out)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE stores SET free_shipping_threshold_cents = 0 WHERE id=$1`, f.storeID); err != nil {
		t.Fatal(err)
	}
	if code, out := f.order(map[string]any{"shipping_token": free["token"]}); code != http.StatusCreated || out["total_cents"].(float64) != goods+price {
		t.Errorf("token minted under free ongkir must carry the real price: %d %v", code, out)
	}
	var table uuid.UUID
	if err := f.pool.QueryRow(ctx, `INSERT INTO restaurant_tables (store_id, label, qr_token) VALUES ($1,'1',$2) RETURNING id`, f.storeID, uuid.NewString()).Scan(&table); err != nil {
		t.Fatal(err)
	}
	if code, out := f.order(map[string]any{"table_id": table, "customer_city": "", "customer_address": ""}); code != http.StatusCreated || out["total_cents"].(float64) != goods {
		t.Errorf("table order: %d %v", code, out)
	}
}

func TestSecuritySellerRatesCannotBeSkipped(t *testing.T) {
	f := newSecFixture(t)
	ctx := context.Background()
	if code, out := f.do("owner", "GET", "/subscription", nil, nil); code != http.StatusOK {
		t.Fatalf("subscription: %d %v", code, out)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE subscriptions SET plan='pro' WHERE store_id=$1`, f.storeID); err != nil {
		t.Fatal(err)
	}
	var rate uuid.UUID
	if err := f.pool.QueryRow(ctx, `
		INSERT INTO shipping_rates (store_id, name, price_cents, areas, is_active)
		VALUES ($1, 'Kurir Toko', 1500000, ARRAY['surabaya'], true) RETURNING id`, f.storeID).Scan(&rate); err != nil {
		t.Fatal(err)
	}
	code := "custom:" + rate.String()
	if st, out := f.order(map[string]any{"shipping_code": code, "shipping_cents": 0}); st != http.StatusCreated || out["total_cents"].(float64) != 2*5000000+1500000 {
		t.Errorf("seller rate: %d %v", st, out)
	}
	if st, _ := f.order(map[string]any{"shipping_cents": 0}); st != http.StatusBadRequest {
		t.Errorf("order skipped the seller's rate: %d", st)
	}
	if st, out := f.order(map[string]any{"customer_city": "Medan", "shipping_code": code}); st != http.StatusCreated || out["total_cents"].(float64) != 2*5000000 {
		t.Errorf("city the seller does not serve: %d %v", st, out)
	}
}

func TestSecurityOneVisitorCannotLockOutOthers(t *testing.T) {
	f := newSecFixture(t)
	path := "/storefront/" + f.slug + "/orders/TIDAK-ADA"
	noisy := map[string]string{"CF-Connecting-IP": "203.0.113.50"}
	blocked := false
	for i := 0; i < 40; i++ {
		code, _ := f.do("", "GET", path, nil, noisy)
		blocked = blocked || code == http.StatusTooManyRequests
	}
	if !blocked {
		t.Error("noisy visitor was never throttled")
	}
	if code, _ := f.do("", "GET", path, nil, nil); code == http.StatusTooManyRequests {
		t.Error("another visitor was locked out by the noisy one")
	}
}
