package waysdrop_test

import (
	"encoding/json"
	"testing"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

func TestAReusedIdempotencyKeyIsA409SentOnce(t *testing.T) {
	s := newStub(t, 409, apiError(409, "Used.", obj{"code": "IDEMPOTENCY_KEY_REUSED"}), nil)
	_, err := s.client(t, "").CreateDeliveryRequestWithOptions(obj{}, waysdrop.CreateDeliveryRequestOptions{IdempotencyKey: "order-1"})
	if !waysdrop.IsCode(err, "IDEMPOTENCY_KEY_REUSED") || apiErrorOf(t, err).StatusCode != 409 || len(s.calls) != 1 {
		t.Fatalf("%v, %d calls", err, len(s.calls))
	}
}

func TestAProductConditionIsReadAndWritten(t *testing.T) {
	for raw, want := range map[string]string{`{"condition":"USED"}`: "USED", `{"condition":null}`: "", `{}`: ""} {
		var p waysdrop.StorefrontProduct
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		got := ""
		if p.Condition != nil {
			got = *p.Condition
		}
		if got != want || (want == "") != (p.Condition == nil) {
			t.Errorf("%s: %q", raw, got)
		}
	}
	for want, condition := range map[string]waysdrop.StorefrontSyncCondition{
		`{"sku":"A","condition":"NEW"}`:  waysdrop.StorefrontSyncConditionNew,
		`{"sku":"A","condition":"USED"}`: waysdrop.StorefrontSyncConditionUsed,
		`{"sku":"A","condition":null}`:   waysdrop.StorefrontSyncConditionClear,
		`{"sku":"A"}`:                    "",
	} {
		got, err := json.Marshal(waysdrop.StorefrontSyncProduct{SKU: "A", Condition: condition})
		if err != nil || string(got) != want {
			t.Errorf("%s %v, want %s", got, err, want)
		}
	}
}

func TestTheCheckoutCreditIsReadWhenThereIsOne(t *testing.T) {
	for name, c := range map[string]struct {
		data obj
		want *waysdrop.MinorAmount
	}{
		"value":   {obj{"credit": obj{"minor": "1000000", "currency": "NGN"}}, &waysdrop.MinorAmount{Minor: "1000000", Currency: "NGN"}},
		"null":    {obj{"credit": nil}, nil},
		"missing": {obj{}, nil},
	} {
		s := newStub(t, 200, ok(c.data), nil)
		got, err := s.client(t, "").CreatePaymentCheckout(obj{}, "")
		if err != nil {
			t.Fatal(err)
		}
		if (got.Credit == nil) != (c.want == nil) || (got.Credit != nil && *got.Credit != *c.want) {
			t.Errorf("%s: %+v", name, got.Credit)
		}
	}
}
