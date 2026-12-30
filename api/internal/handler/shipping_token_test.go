package handler

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestShippingOfferIsBoundToWhatWasQuoted(t *testing.T) {
	key := []byte("k")
	now := time.Now()
	scope := shippingScope{StoreID: uuid.New(), City: "Kota Bandung", WeightG: 1200}
	token := signShippingOffer(key, scope, shippingOffer{
		Label: "JNE REG", PriceCents: 1800000, ExpiresAt: now.Add(time.Hour).Unix(),
	})

	if o, ok := openShippingOffer(key, scope, token, now); !ok || o.PriceCents != 1800000 || o.Label != "JNE REG" {
		t.Fatalf("genuine offer refused: %+v %v", o, ok)
	}

	heavier, farther, elsewhere := scope, scope, scope
	heavier.WeightG = 9000
	farther.City = "Jayapura"
	elsewhere.StoreID = uuid.New()
	for name, s := range map[string]shippingScope{"weight": heavier, "city": farther, "store": elsewhere} {
		if _, ok := openShippingOffer(key, s, token, now); ok {
			t.Errorf("offer accepted for a different %s", name)
		}
	}
	forged := signShippingOffer([]byte("guess"), scope, shippingOffer{ExpiresAt: now.Add(time.Hour).Unix()})
	for name, tok := range map[string]string{"forged": forged, "empty": "", "no signature": "abc", "bad base64": "a.!"} {
		if _, ok := openShippingOffer(key, scope, tok, now); ok {
			t.Errorf("%s token accepted", name)
		}
	}
	if _, ok := openShippingOffer(key, scope, token, now.Add(2*time.Hour)); ok {
		t.Error("expired offer accepted")
	}
}
