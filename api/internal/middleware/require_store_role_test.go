package middleware

import (
	"testing"

	"github.com/sellon/sellon/api/internal/repository"
)

func TestStoreRoleAllows(t *testing.T) {
	const (
		owner = repository.RoleOwner
		admin = repository.RoleAdmin
		staff = repository.RoleStaff
	)
	cases := []struct {
		role   repository.Role
		method string
		path   string
		want   bool
	}{
		{owner, "POST", "/subscription/checkout", true},
		{owner, "PUT", "/bank-accounts/x", true},

		{admin, "PUT", "/bank-accounts/x", true},
		{admin, "GET", "/subscription", true},
		{admin, "POST", "/subscription/checkout", false},
		{admin, "DELETE", "/subscription/addons/kasir", false},

		// Everything that moves money or takes the shop over.
		{staff, "POST", "/bank-accounts", false},
		{staff, "PUT", "/bank-accounts/x", false},
		{staff, "DELETE", "/bank-accounts/x", false},
		{staff, "PUT", "/payments/midtrans", false},
		{staff, "POST", "/payments/midtrans/rotate-webhook", false},
		{staff, "PUT", "/store/custom-domain", false},
		{staff, "PUT", "/store", false},
		{staff, "PUT", "/store/", false},
		{staff, "POST", "/subscription/cancel", false},
		{staff, "POST", "/promos", false},
		{staff, "POST", "/products/bulk-delete", false},
		{staff, "GET", "/customers", false},
		{staff, "GET", "/customers/export", false},
		{staff, "GET", "/orders/export", false},
		{staff, "GET", "/audit-log", false},
		{staff, "POST", "/some-future-route", false},

		// Their actual job.
		{staff, "GET", "/store", true},
		{staff, "GET", "/orders", true},
		{staff, "GET", "/orders/stream", true},
		{staff, "PATCH", "/orders/x/status", true},
		{staff, "POST", "/products", true},
		{staff, "PUT", "/products/x", true},
		{staff, "POST", "/uploads/image", true},
		{staff, "POST", "/pos/orders", true},
		{staff, "GET", "/pos/customers/search", true},
		{staff, "POST", "/kds/orders/x/bump", true},

		{repository.Role("unknown"), "GET", "/orders", false},
	}
	for _, c := range cases {
		if got := storeRoleAllows(c.role, c.method, c.path); got != c.want {
			t.Errorf("%s %s %s = %v, want %v", c.role, c.method, c.path, got, c.want)
		}
	}
}
