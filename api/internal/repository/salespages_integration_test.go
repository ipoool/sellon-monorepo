package repository_test

// Integration tests for Halaman Jualan (real Postgres, see
// authflow_integration_test.go for how to run).

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/sellon/sellon/api/internal/repository"
)

// The page quota follows every other tier limit: Free holds one, a plan
// change snapshots the new tier's number onto the subscription, and the
// create-path check is a bounded probe.
func TestSalesPageQuotaSnapshotsWithPlan(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	storeID, _ := seedStoreProduct(t, pool)
	subs := repository.NewSubscriptionRepo(pool)
	pages := repository.NewSalesPageRepo(pool)

	sub, err := subs.GetOrCreate(ctx, storeID)
	if err != nil {
		t.Fatalf("get sub: %v", err)
	}
	if sub.SalesPageLimit != 1 {
		t.Fatalf("free tier sales_page_limit = %d, want 1", sub.SalesPageLimit)
	}
	if over, _ := pages.HasAtLeast(ctx, storeID, 0); !over {
		t.Fatal("a zero quota must read as already reached")
	}

	sub, err = subs.Upgrade(ctx, storeID, "pro", 1, 0, "test")
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if sub.SalesPageLimit != 3 {
		t.Fatalf("pro sales_page_limit = %d, want 3", sub.SalesPageLimit)
	}

	for i, slug := range []string{"a", "b", "c"} {
		over, err := pages.HasAtLeast(ctx, storeID, 3)
		if err != nil || over {
			t.Fatalf("before page %d: over=%v err=%v", i, over, err)
		}
		if _, err := pages.Create(ctx, storeID, repository.SalesPageInput{
			Slug: slug, Title: slug, Content: json.RawMessage(`{}`),
		}); err != nil {
			t.Fatalf("create %s: %v", slug, err)
		}
	}
	if over, _ := pages.HasAtLeast(ctx, storeID, 3); !over {
		t.Fatal("quota of 3 not reached after 3 pages")
	}
}

func TestSalesPageLifecycle(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	storeID, _ := seedStoreProduct(t, pool)
	otherStore, _ := seedStoreProduct(t, pool)
	pages := repository.NewSalesPageRepo(pool)

	p, err := pages.Create(ctx, storeID, repository.SalesPageInput{
		Slug: "promo", Title: "Promo", Content: json.RawMessage(`{"sections":[{"type":"hero"}]}`),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.Status != "draft" {
		t.Fatalf("new page status = %q, want draft", p.Status)
	}

	// Same slug in the same store collides; in another store it does not.
	if _, err := pages.Create(ctx, storeID, repository.SalesPageInput{Slug: "promo", Title: "x", Content: json.RawMessage(`{}`)}); !errors.Is(err, repository.ErrSalesPageSlugTaken) {
		t.Fatalf("duplicate slug: want ErrSalesPageSlugTaken, got %v", err)
	}
	if _, err := pages.Create(ctx, otherStore, repository.SalesPageInput{Slug: "promo", Title: "x", Content: json.RawMessage(`{}`)}); err != nil {
		t.Fatalf("same slug in another store refused: %v", err)
	}

	// Drafts are not public; tenancy holds on every read and write.
	if _, err := pages.FindPublished(ctx, storeID, "promo"); !errors.Is(err, repository.ErrSalesPageNotFound) {
		t.Fatalf("draft served publicly: %v", err)
	}
	if _, err := pages.Get(ctx, p.ID, otherStore); !errors.Is(err, repository.ErrSalesPageNotFound) {
		t.Fatalf("cross-tenant read: %v", err)
	}
	if _, err := pages.SetStatus(ctx, p.ID, otherStore, "published"); !errors.Is(err, repository.ErrSalesPageNotFound) {
		t.Fatalf("cross-tenant publish: %v", err)
	}

	pub, err := pages.SetStatus(ctx, p.ID, storeID, "published")
	if err != nil || pub.PublishedAt == nil {
		t.Fatalf("publish: %v (published_at %v)", err, pub)
	}
	first := *pub.PublishedAt
	if _, err := pages.FindPublished(ctx, storeID, "promo"); err != nil {
		t.Fatalf("published page not served: %v", err)
	}
	// Unpublish + republish keeps the FIRST publish time.
	_, _ = pages.SetStatus(ctx, p.ID, storeID, "draft")
	again, _ := pages.SetStatus(ctx, p.ID, storeID, "published")
	if again.PublishedAt == nil || !again.PublishedAt.Equal(first) {
		t.Fatalf("published_at moved on republish: %v -> %v", first, again.PublishedAt)
	}

	if err := pages.Delete(ctx, p.ID, otherStore); !errors.Is(err, repository.ErrSalesPageNotFound) {
		t.Fatalf("cross-tenant delete: %v", err)
	}
}

// An order placed from a page keeps the link and the ad attribution, shows
// up in the page's stats once paid, and survives the page being deleted.
func TestSalesPageOrderAttributionAndStats(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	storeID, productID := seedStoreProduct(t, pool)
	pages := repository.NewSalesPageRepo(pool)
	orders := repository.NewOrderRepo(pool)

	p, err := pages.Create(ctx, storeID, repository.SalesPageInput{
		Slug: "ebook", Title: "Ebook", Content: json.RawMessage(`{}`), TikTokPixelID: "C4ABCDEFGHIJ1234567",
	})
	if err != nil {
		t.Fatalf("create page: %v", err)
	}
	if _, err := pages.FindPublishedByID(ctx, storeID, p.ID); !errors.Is(err, repository.ErrSalesPageNotFound) {
		t.Fatal("an order must not be attributable to a draft page")
	}
	_, _ = pages.SetStatus(ctx, p.ID, storeID, "published")

	for _, ev := range []repository.SalesPageEvent{
		repository.SalesPageEventView, repository.SalesPageEventView,
		repository.SalesPageEventCTAClick, repository.SalesPageEventCheckoutStart,
	} {
		if err := pages.RecordEvent(ctx, p.ID, ev); err != nil {
			t.Fatalf("record %s: %v", ev, err)
		}
	}
	if err := pages.RecordEvent(ctx, p.ID, "views; DROP TABLE x"); err == nil {
		t.Fatal("unknown event accepted")
	}

	attr := []byte(`{"utm_source":"facebook","utm_campaign":"lebaran","fbp":"fb.1.1700000000000.1"}`)
	pid := p.ID
	o, err := orders.Create(ctx, repository.CreateOrderInput{
		StoreID: storeID, CustomerName: "Buyer", CustomerWA: "628111111111",
		PaymentMethod: "transfer", SalesPageID: &pid, Attribution: attr,
		Items: []repository.OrderItemInput{{
			ProductID: productID, ProductName: "Ebook", UnitCents: 5000000, Quantity: 1, ProductType: "digital",
		}},
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE orders SET payment_status = 'paid', paid_at = now() WHERE id = $1`, o.ID); err != nil {
		t.Fatalf("mark paid: %v", err)
	}

	sp, err := pages.ForOrder(ctx, storeID, o.ID)
	if err != nil {
		t.Fatalf("for order: %v", err)
	}
	if sp.PageID == nil || *sp.PageID != p.ID || sp.PageSlug != "ebook" ||
		sp.Attribution["utm_campaign"] != "lebaran" || sp.Attribution["fbp"] == "" ||
		sp.TikTokPixelID != "C4ABCDEFGHIJ1234567" {
		t.Fatalf("attribution round trip: %+v", sp)
	}

	series, sources, err := pages.Stats(ctx, p.ID, storeID, 7)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if len(series) != 7 {
		t.Fatalf("series length = %d, want 7 zero-filled days", len(series))
	}
	today := series[len(series)-1]
	if today.Views != 2 || today.CTAClicks != 1 || today.CheckoutStarts != 1 ||
		today.Orders != 1 || today.PaidOrders != 1 || today.RevenueCents != 5000000 {
		t.Fatalf("today's funnel = %+v", today)
	}
	if len(sources) != 1 || sources[0].Source != "facebook" || sources[0].Campaign != "lebaran" || sources[0].PaidOrders != 1 {
		t.Fatalf("sources = %+v", sources)
	}

	list, err := pages.ListByStore(ctx, storeID)
	if err != nil || len(list) != 1 || list[0].Views30d != 2 || list[0].PaidOrders != 1 || list[0].RevenueCents != 5000000 {
		t.Fatalf("list summary = %+v (err %v)", list, err)
	}

	// Deleting the page must not delete order history.
	if err := pages.Delete(ctx, p.ID, storeID); err != nil {
		t.Fatalf("delete page: %v", err)
	}
	if _, err := orders.FindByID(ctx, storeID, o.ID); err != nil {
		t.Fatalf("order gone after page delete: %v", err)
	}
	sp, _ = pages.ForOrder(ctx, storeID, o.ID)
	if sp.PageID != nil || sp.Attribution["utm_campaign"] != "lebaran" {
		t.Fatalf("after delete: page link should be cleared, attribution kept: %+v", sp)
	}
}

// After a downgrade the quota covers the OLDEST pages only, so pages made on
// a higher tier cannot all stay live on a lower one.
func TestSalesPageQuotaCoversOldestPages(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	storeID, _ := seedStoreProduct(t, pool)
	pages := repository.NewSalesPageRepo(pool)

	var ids []string
	for _, slug := range []string{"pertama", "kedua", "ketiga"} {
		p, err := pages.Create(ctx, storeID, repository.SalesPageInput{Slug: slug, Title: slug, Content: json.RawMessage(`{}`)})
		if err != nil {
			t.Fatalf("create %s: %v", slug, err)
		}
		ids = append(ids, p.ID.String())
		// Distinct creation times; equal timestamps fall back to id order.
		if _, err := pool.Exec(ctx, `UPDATE sales_pages SET created_at = now() - make_interval(mins => $2) WHERE id = $1`,
			p.ID, 10-len(ids)); err != nil {
			t.Fatalf("age page: %v", err)
		}
	}
	list, _ := pages.ListByStore(ctx, storeID)
	byID := map[string]repository.SalesPageSummary{}
	for _, p := range list {
		byID[p.ID.String()] = p
	}
	for i, id := range ids {
		for _, n := range []int{0, 1, 3} {
			got, err := pages.WithinOldest(ctx, storeID, byID[id].ID, n)
			if err != nil {
				t.Fatalf("within oldest: %v", err)
			}
			if want := i < n; got != want {
				t.Errorf("page %d with quota %d: within=%v, want %v", i, n, got, want)
			}
		}
	}
}
