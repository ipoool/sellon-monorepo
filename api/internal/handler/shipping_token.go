package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Courier prices come from an external, quota-limited API, so the order path
// cannot simply look them up again. The quote signs each price it offers and
// the order must present that signature, which is what stops a buyer from
// submitting an ongkir of their own.

const shippingTokenTTL = 24 * time.Hour

// shippingOffer is one courier option exactly as it was quoted.
type shippingOffer struct {
	Label      string `json:"l"`
	PriceCents int64  `json:"p"`
	ExpiresAt  int64  `json:"e"`
}

// shippingScope is what the price depends on. It is recomputed from the
// order rather than read from the token, so a quote for one light parcel to
// a near city cannot pay for a heavy one going far.
type shippingScope struct {
	StoreID uuid.UUID
	City    string
	WeightG int
}

func (s shippingScope) mac(key []byte, payload string) []byte {
	m := hmac.New(sha256.New, key)
	scope, _ := json.Marshal([]any{
		"shipping-quote", s.StoreID.String(),
		strings.ToLower(strings.TrimSpace(s.City)), s.WeightG, payload,
	})
	m.Write(scope)
	return m.Sum(nil)
}

func signShippingOffer(key []byte, scope shippingScope, o shippingOffer) string {
	raw, _ := json.Marshal(o)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + base64.RawURLEncoding.EncodeToString(scope.mac(key, payload))
}

func openShippingOffer(key []byte, scope shippingScope, token string, now time.Time) (shippingOffer, bool) {
	var o shippingOffer
	payload, sig, found := strings.Cut(token, ".")
	if !found || len(key) == 0 {
		return o, false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, scope.mac(key, payload)) {
		return o, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(raw, &o) != nil {
		return shippingOffer{}, false
	}
	return o, now.Unix() < o.ExpiresAt
}
