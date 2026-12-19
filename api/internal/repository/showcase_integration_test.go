package repository_test

// Integration test for the landing-page showcase (real Postgres, see
// authflow_integration_test.go for how to run).

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/sellon/sellon/api/internal/repository"
)

// A live catalogue is enough to be showcased; an order is not required. A
// store with no active product never appears, and sellers with paid sales
// still lead the list.
func TestShowcaseNeedsAProductNotAnOrder(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	stores := repository.NewStoreRepo(pool)
	orders := repository.NewOrderRepo(pool)

	slugOf := func(id uuid.UUID) string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT slug FROM stores WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// Store with a product but no orders.
	noOrdersID, _ := seedStoreProduct(t, pool)
	// Store with a product and a paid order.
	soldID, soldProduct := seedStoreProduct(t, pool)
	o, err := orders.Create(ctx, repository.CreateOrderInput{
		StoreID: soldID, CustomerName: "B", CustomerWA: "6281", PaymentMethod: "transfer",
		Items: []repository.OrderItemInput{{ProductID: soldProduct, ProductName: "Ebook", UnitCents: 5000000, Quantity: 1, ProductType: "digital"}},
	})
	if err != nil {
		t.Fatalf("order: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE orders SET payment_status = 'paid', paid_at = now() WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	// Store without any active product.
	emptyID, emptyProduct := seedStoreProduct(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE products SET status = 'inactive' WHERE id = $1`, emptyProduct); err != nil {
		t.Fatal(err)
	}

	list, err := stores.ListShowcaseStores(ctx, 24)
	if err != nil {
		t.Fatalf("showcase: %v", err)
	}
	pos := map[string]int{}
	for i, s := range list {
		pos[s.Slug] = i
	}
	noOrders, sold, empty := slugOf(noOrdersID), slugOf(soldID), slugOf(emptyID)
	if _, ok := pos[noOrders]; !ok {
		t.Errorf("store with products but no orders missing from showcase")
	}
	if _, ok := pos[empty]; ok {
		t.Errorf("store without an active product was showcased")
	}
	if ps, ok := pos[sold]; !ok || ps > pos[noOrders] {
		t.Errorf("a store with paid sales should rank above one without (sold=%d none=%d)", ps, pos[noOrders])
	}
}

// Stores with a logo take the slots before stores without one, even when the
// logo-less store has sold more.
func TestShowcaseLogoStoresFirst(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	stores := repository.NewStoreRepo(pool)
	orders := repository.NewOrderRepo(pool)

	withLogo, _ := seedStoreProduct(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE stores SET logo_url = 'https://files.test/logo.png' WHERE id = $1`, withLogo); err != nil {
		t.Fatal(err)
	}
	noLogoSold, product := seedStoreProduct(t, pool)
	o, err := orders.Create(ctx, repository.CreateOrderInput{
		StoreID: noLogoSold, CustomerName: "B", CustomerWA: "6281", PaymentMethod: "transfer",
		Items: []repository.OrderItemInput{{ProductID: product, ProductName: "Ebook", UnitCents: 9000000, Quantity: 1, ProductType: "digital"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE orders SET payment_status = 'paid', paid_at = now() WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}

	list, err := stores.ListShowcaseStores(ctx, 24)
	if err != nil {
		t.Fatal(err)
	}
	seenNoLogo := false
	for _, s := range list {
		if s.LogoURL == "" {
			seenNoLogo = true
		} else if seenNoLogo {
			t.Fatalf("store with a logo (%s) ranked after a store without one", s.Slug)
		}
	}
}
