package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/sellon/sellon/api/internal/auth"
	"github.com/sellon/sellon/api/internal/pkg/response"
	"github.com/sellon/sellon/api/internal/repository"
)

// EnforceStoreRole applies the team roles the product promises on the Tim
// page to every seller route:
//
//	owner  everything
//	admin  everything except billing
//	staff  day-to-day orders, products, kitchen and cashier work
//
// Handlers resolve the store through FindByOwnerID, which returns the store
// for ANY member, so without this a cashier's account could repoint the bank
// account buyers transfer to. The policy lives in one place and denies staff
// writes by default: a new route is closed to staff until it is listed here.
//
// Finer rules that depend on the request body (refunds) or on whose shift it
// is (POS) stay in their handlers; the role is on the context for them.
func EnforceStoreRole(memberships *repository.MembershipRepo) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid, ok := auth.UserIDFromContext(r.Context())
			if !ok {
				response.Error(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			_, role, err := memberships.GetUserStoreRole(r.Context(), uid)
			if errors.Is(err, repository.ErrMembershipNotFound) {
				// No store yet: onboarding. Handlers answer "toko belum dibuat".
				next.ServeHTTP(w, r)
				return
			}
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "internal error")
				return
			}
			path := strings.TrimPrefix(r.URL.Path, "/api/v1")
			if !storeRoleAllows(role, r.Method, path) {
				msg := "Hanya pemilik atau admin toko yang bisa melakukan aksi ini"
				if role == repository.RoleAdmin {
					msg = "Hanya pemilik toko yang bisa mengubah langganan"
				}
				response.Error(w, http.StatusForbidden, msg)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithStoreRole(r.Context(), string(role))))
		})
	}
}

// staffHiddenReads are the areas whose data staff have no business reading:
// the customer book, finances, the team and its activity.
var staffHiddenReads = []string{
	"/customers", "/orders/export", "/reports", "/analytics", "/cash-entries",
	"/audit-log", "/staff", "/reseller", "/digital-downloads",
}

// staffWrites are the only areas staff may change.
var staffWrites = []string{"/orders", "/products", "/uploads", "/kds", "/pos"}

func storeRoleAllows(role repository.Role, method, path string) bool {
	read := method == http.MethodGet || method == http.MethodHead
	switch role {
	case repository.RoleOwner:
		return true
	case repository.RoleAdmin:
		return read || !underAny(path, "/subscription")
	case repository.RoleStaff:
		if read {
			return !underAny(path, staffHiddenReads...)
		}
		return underAny(path, staffWrites...) && !underAny(path, "/products/bulk-delete")
	default:
		return false
	}
}

// underAny matches whole path segments, so "/pos" never covers "/posts".
func underAny(path string, prefixes ...string) bool {
	for _, p := range prefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}
