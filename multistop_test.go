package waysdrop_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

var apiKey = "wsp_staging_" + strings.Repeat("a", 64)

type recorded struct {
	Method string
	URI    string
	Header http.Header
	Body   []byte
}

type stub struct {
	srv   *httptest.Server
	calls []recorded
}

// newStub answers every call with status and payload (plus headers) and records it.
func newStub(t *testing.T, status int, payload any, headers map[string]string) *stub {
	t.Helper()
	s := &stub{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.calls = append(s.calls, recorded{r.Method, r.URL.RequestURI(), r.Header.Clone(), b})
		w.Header().Set("Content-Type", "application/json")
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(payload)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *stub) client(t *testing.T, display string) *waysdrop.Client {
	t.Helper()
	c, err := waysdrop.NewClient(waysdrop.Options{APIKey: apiKey, BaseURL: s.srv.URL, DisplayCurrency: display})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type obj = map[string]any

func money(minor string) obj { return obj{"amountMinor": minor, "currency": "NGN"} }

func ok(data any) obj { return obj{"success": true, "message": "OK", "data": data} }

func apiError(status int, message string, details obj) obj {
	return obj{
		"statusCode": status, "correlationId": "corr-1", "method": "POST",
		"timestamp": "2026-12-10T10:00:00.000Z", "path": "/api/deliveries",
		"message": message, "details": details,
	}
}

func jsonOf(t *testing.T, v any) obj {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out obj
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func parseBody(t *testing.T, b []byte) obj {
	t.Helper()
	var out obj
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func mustMoney(t *testing.T, m waysdrop.MoneyInput, err error) waysdrop.MoneyInput {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func stops(t *testing.T) waysdrop.DeliveryStopsRequest {
	t.Helper()
	pod, err := waysdrop.MinorUnitsInt64(1500000, "NGN")
	mustMoney(t, pod, err)
	return waysdrop.DeliveryStopsRequest{
		Pickups: []waysdrop.PickupInput{{
			Ref:     "shop",
			Address: waysdrop.StopAddressInput{Address: "12 Allen Avenue, Ikeja, Lagos"},
			Packages: []waysdrop.PickupPackageInput{
				{Ref: "p1", PackageID: "0193b2f4-0000-7000-8000-0000000000a1"},
				{Ref: "p2", PackageID: "0193b2f4-0000-7000-8000-0000000000a2"},
			},
		}},
		Dropoffs: []waysdrop.DropoffInput{
			{
				Address:     waysdrop.StopAddressInput{Address: "45 Admiralty Way, Lekki, Lagos"},
				Recipient:   &waysdrop.RecipientContact{Name: "Ada Obi", Phone: "+2348000000000"},
				PackageRefs: []string{"p1"},
			},
			{
				Address:       waysdrop.StopAddressInput{Address: "7 Awolowo Road, Ikoyi, Lagos"},
				Recipient:     &waysdrop.RecipientContact{Name: "Tunde Bello", Phone: "+2348000000001"},
				PackageRefs:   []string{"p2"},
				PayOnDelivery: &waysdrop.DropoffPayOnDeliveryInput{Amount: pod},
			},
		},
	}
}

func stopsJSON() obj {
	return obj{
		"pickups": []any{obj{
			"ref":     "shop",
			"address": obj{"address": "12 Allen Avenue, Ikeja, Lagos"},
			"packages": []any{
				obj{"ref": "p1", "packageId": "0193b2f4-0000-7000-8000-0000000000a1"},
				obj{"ref": "p2", "packageId": "0193b2f4-0000-7000-8000-0000000000a2"},
			},
		}},
		"dropoffs": []any{
			obj{
				"address":     obj{"address": "45 Admiralty Way, Lekki, Lagos"},
				"recipient":   obj{"name": "Ada Obi", "phone": "+2348000000000"},
				"packageRefs": []any{"p1"},
			},
			obj{
				"address":       obj{"address": "7 Awolowo Road, Ikoyi, Lagos"},
				"recipient":     obj{"name": "Tunde Bello", "phone": "+2348000000001"},
				"packageRefs":   []any{"p2"},
				"payOnDelivery": obj{"amount": money("1500000")},
			},
		},
	}
}

func quoteFixture() obj {
	return obj{
		"quoteId":     "0193b2f4-0000-7000-8000-00000000q001",
		"expiresAt":   "2026-12-10T10:15:00.000Z",
		"currency":    "NGN",
		"routeType":   "INTER_CITY",
		"fleetTypeId": nil,
		"urgency":     nil,
		"slot":        nil,
		"plan": obj{
			"version": 1, "algorithm": "insertion+2opt",
			"stops": []any{
				obj{
					"ref": "p0", "position": 0, "kind": "PICKUP", "status": "PENDING", "inputRef": "shop",
					"address":  obj{"addressLine1": "12 Allen Avenue", "lat": 6.6018, "lng": 3.3515},
					"serviceS": 300, "packageIds": []any{"0193b2f4-0000-7000-8000-0000000000a1"},
				},
				obj{
					"ref": "d1", "position": 1, "kind": "DROPOFF", "status": "PENDING", "pickupRefs": []any{"p0"},
					"address":  obj{"addressLine1": "7 Awolowo Road", "lat": 6.45, "lng": 3.43},
					"serviceS": 180, "feeShare": money("312500"), "packageIds": []any{"0193b2f4-0000-7000-8000-0000000000a2"},
				},
				obj{
					"ref": "d0", "position": 2, "kind": "DROPOFF", "status": "PENDING", "pickupRefs": []any{"p0"},
					"address":  obj{"addressLine1": "45 Admiralty Way", "lat": 6.44, "lng": 3.47},
					"serviceS": 180, "feeShare": money("437500"), "packageIds": []any{"0193b2f4-0000-7000-8000-0000000000a1"},
				},
			},
			"legs": []any{
				obj{"seq": 0, "fromRef": "p0", "toRef": "d1", "distanceM": 21000, "durationS": 2400, "source": "google"},
				obj{"seq": 1, "fromRef": "d1", "toRef": "d0", "distanceM": 6000, "durationS": 900, "source": "google"},
			},
			"totalDistanceM": 27000, "etaS": 3780, "degraded": false, "optimizedSavingsM": 4200,
		},
		"priceLines": []any{
			obj{"code": "DISTANCE", "label": "Distance", "amount": money("650000")},
			obj{"code": "EXTRA_STOPS", "label": "Extra stops", "amount": money("100000")},
		},
		"total": money("750000"),
		"perStopShare": []any{
			obj{"ref": "d0", "amount": money("437500")},
			obj{"ref": "d1", "amount": money("312500")},
		},
		"courier":  obj{"matching": "ANYONE", "courierProfileIds": []any{}},
		"feePayer": obj{"payer": "CREATOR", "creatorDue": money("750000"), "recipientDue": money("0")},
	}
}

func stopFixture(sequence int, kind, status string, failedReason any) obj {
	return obj{
		"object": "delivery_stop", "id": fmt.Sprintf("0193b2f4-0000-7000-8000-00000000500%d", sequence),
		"deliveryId": "0193b2f4-0000-7000-8000-00000000d001", "trackingId": "P2P-7Q2K9X",
		"sequence": sequence, "kind": kind, "status": status,
		"address": obj{
			"id": fmt.Sprintf("0193b2f4-0000-7000-8000-00000000a00%d", sequence), "label": nil,
			"addressLine1": "Somewhere", "addressLine2": nil, "floor": nil, "state": "Lagos", "region": "Lagos",
			"country": "Nigeria", "countryCode": "NG", "zipCode": nil, "lat": 6.5, "lon": 3.4,
			"contactName": nil, "contactPhone": nil, "contactEmail": nil, "note": nil,
		},
		"arrivedAt": nil, "completedAt": nil, "failedReason": failedReason,
	}
}

func v2Delivery(status string, outcome any) obj {
	return obj{
		"id": "0193b2f4-0000-7000-8000-00000000d001", "trackingId": "P2P-7Q2K9X",
		"status": status, "type": "P2P", "engine": "V2",
		"stops": []any{
			stopFixture(0, "PICKUP", "COMPLETED", nil),
			stopFixture(2, "DROPOFF", "COMPLETED", nil),
			stopFixture(1, "DROPOFF", "FAILED", "RECIPIENT_UNREACHABLE"),
			stopFixture(3, "RETURN", "COMPLETED", nil),
		},
		"planVersion": 1, "outcome": outcome, "proofs": []any{}, "deliverySteps": []any{},
	}
}

func createdWallet() obj {
	return obj{
		"engine":   "V2",
		"delivery": v2Delivery("ASSIGNING", nil),
		"payment": obj{
			"status": "PAID", "reference": "PAYMENT-abc",
			"debits": []any{obj{
				"amount": money("750000"), "covers": money("750000"),
				"fx": obj{"rateUsdToLocal": "1500", "source": "OPEN_EXCHANGE", "capturedAt": "2026-12-10T10:00:00.000Z"},
			}},
			"payer": "CREATOR", "due": money("750000"), "walletChannel": "MERCHANT",
		},
		"recipient": nil,
	}
}

func mustParse(t *testing.T, m waysdrop.MoneyWire) *big.Int {
	t.Helper()
	n, err := waysdrop.ParseMinorUnits(m)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// ---------------------------------------------------------------- quote

func TestQuotePostsTheStopsAsSentWithNoCurrencyOrIdempotencyKey(t *testing.T) {
	s := newStub(t, 200, ok(quoteFixture()), nil)
	quote, err := s.client(t, "USD").QuoteMultiStopDelivery(stops(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.calls) != 1 {
		t.Fatalf("calls = %d", len(s.calls))
	}
	c := s.calls[0]
	if c.Method != "POST" || c.URI != "/api/deliveries/quote" {
		t.Fatalf("got %s %s", c.Method, c.URI)
	}
	if !reflect.DeepEqual(parseBody(t, c.Body), stopsJSON()) {
		t.Fatalf("body = %s", c.Body)
	}
	if _, has := c.Header["Idempotency-Key"]; has {
		t.Fatal("quote must not send an Idempotency-Key")
	}
	if c.Header.Get("api-key") != apiKey {
		t.Fatal("api-key header missing")
	}
	if quote.QuoteID != "0193b2f4-0000-7000-8000-00000000q001" {
		t.Fatalf("quoteId = %s", quote.QuoteID)
	}
	if quote.Plan.Stops[1].Kind != waysdrop.DeliveryStopKindDropoff || quote.Plan.Stops[0].InputRef != "shop" {
		t.Fatalf("stops = %+v", quote.Plan.Stops)
	}
	sum := new(big.Int)
	for _, share := range quote.PerStopShare {
		sum.Add(sum, mustParse(t, share.Amount))
	}
	total := mustParse(t, quote.Total)
	if sum.Cmp(total) != 0 || total.Cmp(big.NewInt(750000)) != 0 {
		t.Fatalf("shares %s total %s", sum, total)
	}
}

// ---------------------------------------------------------------- create

func TestCreateFromAQuoteSendsKeyBodyAndCurrency(t *testing.T) {
	s := newStub(t, 201, ok(createdWallet()), nil)
	body := waysdrop.NewCreateFromQuote("0193b2f4-0000-7000-8000-00000000q001", waysdrop.WalletPayment("NGN"))
	body.ExternalReference = "order-48291"
	body.RequireDeliveryProofCode = waysdrop.Ptr(true)
	out, err := s.client(t, "").CreateMultiStopDelivery(body, waysdrop.CreateMultiStopDeliveryOptions{
		IdempotencyKey: "order-48291:attempt", Currency: "NGN",
	})
	if err != nil {
		t.Fatal(err)
	}
	c := s.calls[0]
	if c.Method != "POST" || c.URI != "/api/deliveries?currency=NGN" {
		t.Fatalf("got %s %s", c.Method, c.URI)
	}
	if c.Header.Get("Idempotency-Key") != "order-48291:attempt" || c.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("headers = %v", c.Header)
	}
	want := obj{
		"quoteId":                  "0193b2f4-0000-7000-8000-00000000q001",
		"payment":                  obj{"method": "WALLET", "walletCurrency": "NGN"},
		"externalReference":        "order-48291",
		"requireDeliveryProofCode": true,
	}
	if !reflect.DeepEqual(parseBody(t, c.Body), want) {
		t.Fatalf("body = %s", c.Body)
	}
	if out.Engine != waysdrop.DeliveryEngineV2 || out.Payment == nil || out.Payment.Status != waysdrop.MultiStopPaymentPaid {
		t.Fatalf("result = %+v", out)
	}
	if out.Payment.WalletChannel != waysdrop.WalletChannelMerchant {
		t.Fatalf("walletChannel = %s", out.Payment.WalletChannel)
	}
	if mustParse(t, out.Payment.Debits[0].Amount).Cmp(big.NewInt(750000)) != 0 {
		t.Fatal("debit amount")
	}
	if len(out.Delivery.Stops) != 4 {
		t.Fatalf("stops = %d", len(out.Delivery.Stops))
	}
}

func TestCreateFromStopsWithCheckout(t *testing.T) {
	created := obj{
		"engine":   "V2",
		"delivery": v2Delivery("DELIVERED", "SOME"),
		"payment": obj{
			"status": "PENDING", "checkoutUrl": "https://checkout.example/pay/abc", "reference": "PAYMENT-def",
			"hostedCheckout": obj{"reference": "PAYMENT-def", "processor": "PAYSTACK", "charge_amount": 3750, "charge_currency": "NGN"},
			"payer":          "SPLIT", "due": money("375000"),
		},
		"recipient": obj{"status": "PENDING", "amount": money("375000"), "checkoutUrl": nil},
	}
	s := newStub(t, 201, ok(created), nil)
	req := stops(t)
	req.Dropoffs = req.Dropoffs[:1]
	req.FeePayer = waysdrop.FeePayerSplit
	req.Urgency = waysdrop.UrgencyScheduled
	req.Slot = &waysdrop.DeliverySlotInput{Date: "2026-12-11", Window: "09:00 - 12:00"}
	req.TimeZone = "Africa/Lagos"
	courier := waysdrop.CourierSpecific("0193b2f4-0000-7000-8000-0000000000c1")
	req.Courier = &courier
	body := waysdrop.NewCreateFromStops(req, waysdrop.CheckoutPayment("https://shop.example/checkout/complete"))

	out, err := s.client(t, "").CreateMultiStopDelivery(body, waysdrop.CreateMultiStopDeliveryOptions{
		IdempotencyKey: "8f1c2d3e-0000-4000-8000-000000000001",
	})
	if err != nil {
		t.Fatal(err)
	}
	c := s.calls[0]
	if c.URI != "/api/deliveries" {
		t.Fatalf("uri = %s", c.URI)
	}
	want := stopsJSON()
	want["dropoffs"] = want["dropoffs"].([]any)[:1]
	want["feePayer"] = "SPLIT"
	want["urgency"] = "SCHEDULED"
	want["slot"] = obj{"date": "2026-12-11", "window": "09:00 - 12:00"}
	want["timeZone"] = "Africa/Lagos"
	want["courier"] = obj{"mode": "SPECIFIC", "courierProfileId": "0193b2f4-0000-7000-8000-0000000000c1"}
	want["payment"] = obj{"method": "CHECKOUT"}
	want["callbackUrl"] = "https://shop.example/checkout/complete"
	if !reflect.DeepEqual(parseBody(t, c.Body), want) {
		t.Fatalf("body = %s", c.Body)
	}
	if out.Payment == nil || out.Payment.Status != waysdrop.MultiStopPaymentPending ||
		out.Payment.CheckoutURL == nil || *out.Payment.CheckoutURL != "https://checkout.example/pay/abc" {
		t.Fatalf("payment = %+v", out.Payment)
	}
	if out.Recipient == nil || out.Recipient.CheckoutURL != nil {
		t.Fatalf("recipient = %+v", out.Recipient)
	}
	sum := new(big.Int).Add(mustParse(t, out.Recipient.Amount), mustParse(t, *out.Payment.Due))
	if sum.Cmp(big.NewInt(750000)) != 0 {
		t.Fatalf("sum = %s", sum)
	}
}

func TestExistingExternalReferenceGivesNullPaymentAndRecipient(t *testing.T) {
	s := newStub(t, 201, ok(obj{"engine": "V2", "delivery": v2Delivery("ASSIGNING", nil), "payment": nil, "recipient": nil}), nil)
	body := waysdrop.NewCreateFromQuote("q", waysdrop.WalletPayment(""))
	body.ExternalReference = "order-48291"
	out, err := s.client(t, "").CreateMultiStopDelivery(body, waysdrop.CreateMultiStopDeliveryOptions{IdempotencyKey: "k-2"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Payment != nil || out.Recipient != nil {
		t.Fatalf("result = %+v", out)
	}
}

func TestBadIdempotencyKeysSendNothing(t *testing.T) {
	for _, bad := range []string{"", "has space", strings.Repeat("x", 256), "emoji-✓"} {
		s := newStub(t, 201, ok(obj{}), nil)
		_, err := s.client(t, "").CreateMultiStopDelivery(
			waysdrop.NewCreateFromQuote("q", waysdrop.WalletPayment("")),
			waysdrop.CreateMultiStopDeliveryOptions{IdempotencyKey: bad},
		)
		if err == nil {
			t.Fatalf("key %q accepted", bad)
		}
		if len(s.calls) != 0 {
			t.Fatalf("key %q sent %d calls", bad, len(s.calls))
		}
	}
}

// ---------------------------------------------------------------- POST /api/request

func TestCreateDeliveryRequestKeyIsOptional(t *testing.T) {
	body := obj{"origin": "Ikeja, Lagos", "destination": "Lekki, Lagos"}
	s := newStub(t, 201, ok(obj{"id": "p2p-1", "status": "PENDING", "deliveryId": "d-1"}), nil)
	c := s.client(t, "")
	if _, err := c.CreateDeliveryRequestWithOptions(body, waysdrop.CreateDeliveryRequestOptions{IdempotencyKey: "order-48291", Currency: "NGN"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateDeliveryRequestWithOptions(body, waysdrop.CreateDeliveryRequestOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateDeliveryRequest(body, "NGN"); err != nil {
		t.Fatal(err)
	}
	want := []struct{ key, url string }{
		{"order-48291", "/api/request?currency=NGN"},
		{"", "/api/request"},
		{"", "/api/request?currency=NGN"},
	}
	for i, w := range want {
		got := s.calls[i]
		if got.Header.Get("Idempotency-Key") != w.key || got.URI != w.url {
			t.Errorf("call %d: key %q, url %q", i, got.Header.Get("Idempotency-Key"), got.URI)
		}
	}
	if _, has := s.calls[1].Header["Idempotency-Key"]; has {
		t.Error("no key must send no header")
	}
}

func TestCreateDeliveryRequestRefusesABadKey(t *testing.T) {
	for _, bad := range []string{"has space", strings.Repeat("x", 256), "emoji-✓"} {
		s := newStub(t, 201, ok(obj{}), nil)
		_, err := s.client(t, "").CreateDeliveryRequestWithOptions(obj{}, waysdrop.CreateDeliveryRequestOptions{IdempotencyKey: bad})
		if err == nil || len(s.calls) != 0 {
			t.Fatalf("key %q: err %v, %d calls", bad, err, len(s.calls))
		}
	}
}

// ---------------------------------------------------------------- errors

func TestRecipientPhoneRequiredIsTyped(t *testing.T) {
	s := newStub(t, 422, apiError(422, "Add the recipient's phone number. They need it to get the delivery code.", obj{
		"code": "RECIPIENT_PHONE_REQUIRED", "field": "dropoffs[2].recipient.phone", "reason": "DROP_CODE_UNREACHABLE",
	}), nil)
	_, err := s.client(t, "").CreateMultiStopDelivery(
		waysdrop.NewCreateFromQuote("q", waysdrop.WalletPayment("")),
		waysdrop.CreateMultiStopDeliveryOptions{IdempotencyKey: "k-3"},
	)
	var rpr *waysdrop.RecipientPhoneRequiredError
	if !errors.As(err, &rpr) {
		t.Fatalf("err = %v", err)
	}
	var base *waysdrop.Error
	if !errors.As(err, &base) {
		t.Fatal("not an *Error")
	}
	if rpr.StatusCode != 422 || rpr.Code() != "RECIPIENT_PHONE_REQUIRED" || rpr.Field() != "dropoffs[2].recipient.phone" ||
		rpr.Reason() != waysdrop.DropCodeUnreachable || rpr.DropoffIndex != 2 {
		t.Fatalf("rpr = %+v", rpr)
	}
	if !waysdrop.IsCode(err, "RECIPIENT_PHONE_REQUIRED") {
		t.Fatal("IsCode false")
	}
}

func TestRecipientPhoneRequiredWithoutAField(t *testing.T) {
	s := newStub(t, 422, apiError(422, "Add the phone", obj{"code": "RECIPIENT_PHONE_REQUIRED"}), nil)
	_, err := s.client(t, "").QuoteMultiStopDelivery(stops(t))
	var rpr *waysdrop.RecipientPhoneRequiredError
	if !errors.As(err, &rpr) {
		t.Fatalf("err = %v", err)
	}
	if rpr.Field() != "dropoffs.recipient.phone" || rpr.DropoffIndex != -1 {
		t.Fatalf("rpr = %+v", rpr)
	}
}

func TestStopsInvalidInputExposesFieldAndReason(t *testing.T) {
	s := newStub(t, 400, apiError(400, "One delivery has one vehicle, one pickup time and one courier choice.", obj{
		"code": "STOPS_INVALID_INPUT", "field": "dropoffs", "reason": "COURIERS_DIFFER",
	}), nil)
	_, err := s.client(t, "").QuoteMultiStopDelivery(stops(t))
	var rpr *waysdrop.RecipientPhoneRequiredError
	if errors.As(err, &rpr) {
		t.Fatal("must not be the typed error")
	}
	var base *waysdrop.Error
	if !errors.As(err, &base) {
		t.Fatalf("err = %v", err)
	}
	if base.Code() != "STOPS_INVALID_INPUT" || base.Field() != "dropoffs" || base.Reason() != "COURIERS_DIFFER" {
		t.Fatalf("base = %+v", base)
	}
	if waysdrop.IsCode(err, "QUOTE_EXPIRED") {
		t.Fatal("IsCode true for a different code")
	}
}

func TestRetryAfterIsRead(t *testing.T) {
	s := newStub(t, 409, apiError(409, "This request is still being processed. Try again in a moment.", obj{
		"code": "IDEMPOTENCY_REQUEST_IN_PROGRESS",
	}), map[string]string{"Retry-After": "2"})
	_, err := s.client(t, "").CreateMultiStopDelivery(
		waysdrop.NewCreateFromQuote("q", waysdrop.WalletPayment("")),
		waysdrop.CreateMultiStopDeliveryOptions{IdempotencyKey: "k-4"},
	)
	var base *waysdrop.Error
	if !errors.As(err, &base) || base.Code() != "IDEMPOTENCY_REQUEST_IN_PROGRESS" || base.RetryAfter != 2*time.Second {
		t.Fatalf("err = %v", err)
	}
}

func TestRetryAfterHTTPDateIsIgnored(t *testing.T) {
	s := newStub(t, 429, apiError(429, "slow down", obj{}), map[string]string{"Retry-After": "Wed, 21 Oct 2026 07:28:00 GMT"})
	_, err := s.client(t, "").QuoteMultiStopDelivery(stops(t))
	var base *waysdrop.Error
	if !errors.As(err, &base) || base.RetryAfter != 0 {
		t.Fatalf("err = %v", err)
	}
}

func TestEveryMultiStopCodeSurfaces(t *testing.T) {
	if len(waysdrop.MultiStopErrorStatus) != 32 {
		t.Fatalf("table has %d codes", len(waysdrop.MultiStopErrorStatus))
	}
	codes := make([]string, 0, len(waysdrop.MultiStopErrorStatus))
	for code := range waysdrop.MultiStopErrorStatus {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		status := waysdrop.MultiStopErrorStatus[code]
		details := obj{"code": code}
		if code == "API_KEY_SCOPE_REQUIRED" {
			details["scope"] = "wallet:spend"
		}
		s := newStub(t, status, apiError(status, "refused", details), nil)
		_, err := s.client(t, "").CreateMultiStopDelivery(
			waysdrop.NewCreateFromQuote("q", waysdrop.WalletPayment("")),
			waysdrop.CreateMultiStopDeliveryOptions{IdempotencyKey: "k-5"},
		)
		var base *waysdrop.Error
		if !errors.As(err, &base) || base.StatusCode != status || base.Code() != code || !waysdrop.IsCode(err, code) {
			t.Fatalf("%s: err = %v", code, err)
		}
		if code == "API_KEY_SCOPE_REQUIRED" && base.Details["scope"] != "wallet:spend" {
			t.Fatalf("scope = %v", base.Details["scope"])
		}
	}
}

func TestUnknownFutureCodeSurfaces(t *testing.T) {
	s := newStub(t, 422, apiError(422, "new rule", obj{"code": "SOMETHING_NEW"}), nil)
	_, err := s.client(t, "").QuoteMultiStopDelivery(stops(t))
	var base *waysdrop.Error
	if !errors.As(err, &base) || base.Code() != "SOMETHING_NEW" || base.StatusCode != 422 {
		t.Fatalf("err = %v", err)
	}
}

// ---------------------------------------------------------------- reads

func TestGetDeliveryV2(t *testing.T) {
	s := newStub(t, 200, ok(v2Delivery("DELIVERED", "SOME")), nil)
	d, err := s.client(t, "").GetDelivery("0193b2f4-0000-7000-8000-00000000d001", "")
	if err != nil {
		t.Fatal(err)
	}
	if s.calls[0].URI != "/api/deliveries/0193b2f4-0000-7000-8000-00000000d001" {
		t.Fatalf("uri = %s", s.calls[0].URI)
	}
	if !d.IsV2() || d.Engine != waysdrop.DeliveryEngineV2 {
		t.Fatalf("engine = %s", d.Engine)
	}
	var seq []int
	for _, st := range d.Stops {
		seq = append(seq, st.Sequence)
	}
	if !reflect.DeepEqual(seq, []int{0, 2, 1, 3}) {
		t.Fatalf("sequences = %v", seq)
	}
	if d.Stops[2].FailedReason == nil || *d.Stops[2].FailedReason != waysdrop.FailedReasonRecipientUnreachable {
		t.Fatal("failedReason")
	}
	if d.Stops[0].Address == nil || d.Stops[0].Address.Lon == nil || *d.Stops[0].Address.Lon != 3.4 {
		t.Fatal("lon")
	}
	if d.Outcome == nil || *d.Outcome != waysdrop.DropOutcomeSome || d.PlanVersion == nil || *d.PlanVersion != 1 {
		t.Fatalf("outcome %v planVersion %v", d.Outcome, d.PlanVersion)
	}
}

func TestGetDeliveryEscapesTheID(t *testing.T) {
	s := newStub(t, 200, ok(obj{"id": "x", "engine": "LEGACY"}), nil)
	if _, err := s.client(t, "").GetDelivery("a/b?c", ""); err != nil {
		t.Fatal(err)
	}
	if s.calls[0].URI != "/api/deliveries/a%2Fb%3Fc" {
		t.Fatalf("uri = %s", s.calls[0].URI)
	}
}

func TestGetDeliveryLegacyHasNoStops(t *testing.T) {
	s := newStub(t, 200, ok(obj{"id": "d-legacy", "trackingId": "P2P-OLD", "status": "DELIVERED", "engine": "LEGACY"}), nil)
	d, err := s.client(t, "").GetDelivery("d-legacy", "")
	if err != nil {
		t.Fatal(err)
	}
	if d.IsV2() || d.Engine != waysdrop.DeliveryEngineLegacy || d.Stops != nil || d.PlanVersion != nil || d.Outcome != nil {
		t.Fatalf("d = %+v", d)
	}
}

func TestListDeliveriesItemsCarryEngineAndStopCount(t *testing.T) {
	page := obj{
		"data": []any{
			obj{"id": "d1", "trackingId": "P2P-1", "status": "IN_TRANSIT", "type": "P2P", "createdAt": "2026-12-10T10:00:00.000Z", "deliveryFee": "5.00", "deliveryFeeDisplay": obj{"usd": 5}, "p2pDelivery": nil, "engine": "V2", "stopCount": 4},
			obj{"id": "d2", "trackingId": "P2P-2", "status": "DELIVERED", "type": "P2P", "createdAt": "2026-12-09T10:00:00.000Z", "deliveryFee": "3.00", "deliveryFeeDisplay": obj{"usd": 3}, "p2pDelivery": nil, "engine": "LEGACY", "stopCount": 2},
		},
		"meta": obj{"total": 2, "page": 1, "limit": 20, "totalPages": 1},
	}
	s := newStub(t, 200, ok(page), nil)
	out, err := s.client(t, "").ListDeliveries(map[string]string{"status": "IN_TRANSIT", "limit": "20"})
	if err != nil {
		t.Fatal(err)
	}
	uri := s.calls[0].URI
	if !strings.HasPrefix(uri, "/api/deliveries?") || !strings.Contains(uri, "status=IN_TRANSIT") || !strings.Contains(uri, "limit=20") {
		t.Fatalf("uri = %s", uri)
	}
	var got [][2]any
	for _, d := range out.Data {
		got = append(got, [2]any{string(d.Engine), d.StopCount})
	}
	if !reflect.DeepEqual(got, [][2]any{{"V2", 4}, {"LEGACY", 2}}) {
		t.Fatalf("got %v", got)
	}
}

// ---------------------------------------------------------------- money

func TestMinorUnitsBuild(t *testing.T) {
	m, err := waysdrop.MinorUnitsInt64(1_500_000, "NGN")
	if err != nil || m != (waysdrop.MoneyInput{AmountMinor: "1500000", Currency: "NGN"}) {
		t.Fatalf("m = %+v err %v", m, err)
	}
	if m, err := waysdrop.MinorUnitsInt64(0, "GHS"); err != nil || m.AmountMinor != "0" {
		t.Fatalf("m = %+v err %v", m, err)
	}
	max, _ := new(big.Int).SetString("999999999999999999", 10)
	if m, err := waysdrop.MinorUnits(max, "NGN"); err != nil || m.AmountMinor != "999999999999999999" {
		t.Fatalf("m = %+v err %v", m, err)
	}
	if _, err := waysdrop.MinorUnitsInt64(-1, "NGN"); err == nil {
		t.Fatal("negative accepted")
	}
	if _, err := waysdrop.MinorUnits(new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil), "NGN"); err == nil {
		t.Fatal("10^18 accepted")
	}
	if _, err := waysdrop.MinorUnits(nil, "NGN"); err == nil {
		t.Fatal("nil accepted")
	}
	if _, err := waysdrop.MinorUnitsInt64(1, "ngn"); err == nil {
		t.Fatal("lower-case currency accepted")
	}
}

func TestParseMinorUnits(t *testing.T) {
	n, err := waysdrop.ParseMinorUnits(waysdrop.MoneyWire{AmountMinor: "9007199254740993", Currency: "NGN"})
	if err != nil || n.String() != "9007199254740993" {
		t.Fatalf("n = %v err %v", n, err)
	}
	n, err = waysdrop.ParseMinorUnits(waysdrop.MoneyWire{AmountMinor: "-250", Currency: "NGN"})
	if err != nil || n.Int64() != -250 {
		t.Fatalf("n = %v err %v", n, err)
	}
	for _, bad := range []string{"1.5", "01", "", "-", "1e3"} {
		if _, err := waysdrop.ParseMinorUnits(waysdrop.MoneyWire{AmountMinor: bad, Currency: "NGN"}); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

// ---------------------------------------------------------------- marshal rules (no request is sent)

func TestIllegalStatesFailBeforeAnyRequest(t *testing.T) {
	good := stops(t)
	slot := &waysdrop.DeliverySlotInput{Date: "2026-12-11", Window: "09:00 - 12:00"}

	scheduledNoSlot := stops(t)
	scheduledNoSlot.Urgency = waysdrop.UrgencyScheduled
	slotNoScheduled := stops(t)
	slotNoScheduled.Slot = slot
	slotWithPriority := stops(t)
	slotWithPriority.Urgency = waysdrop.UrgencyPriority
	slotWithPriority.Slot = slot
	dropScheduledNoSlot := stops(t)
	dropScheduledNoSlot.Dropoffs[0].Urgency = waysdrop.UrgencyScheduled
	specificNoID := stops(t)
	specificNoID.Courier = &waysdrop.CourierChoice{Mode: waysdrop.CourierModeSpecific}
	companyNoID := stops(t)
	companyNoID.Courier = &waysdrop.CourierChoice{Mode: waysdrop.CourierModeCompany}

	for name, req := range map[string]waysdrop.DeliveryStopsRequest{
		"SCHEDULED without slot":      scheduledNoSlot,
		"slot without SCHEDULED":      slotNoScheduled,
		"slot with PRIORITY":          slotWithPriority,
		"drop SCHEDULED without slot": dropScheduledNoSlot,
		"SPECIFIC without id":         specificNoID,
		"COMPANY without id":          companyNoID,
	} {
		s := newStub(t, 200, ok(quoteFixture()), nil)
		if _, err := s.client(t, "").QuoteMultiStopDelivery(req); err == nil {
			t.Fatalf("%s: quote accepted", name)
		}
		if _, err := s.client(t, "").CreateMultiStopDelivery(
			waysdrop.NewCreateFromStops(req, waysdrop.WalletPayment("")),
			waysdrop.CreateMultiStopDeliveryOptions{IdempotencyKey: "k"},
		); err == nil {
			t.Fatalf("%s: create accepted", name)
		}
		if len(s.calls) != 0 {
			t.Fatalf("%s: %d calls sent", name, len(s.calls))
		}
	}

	bad := map[string]waysdrop.CreateMultiStopDelivery{
		"both sources":                 {QuoteID: "q", Stops: &good, Payment: waysdrop.WalletPayment("")},
		"no source":                    {Payment: waysdrop.WalletPayment("")},
		"callback with WALLET":         {QuoteID: "q", Payment: waysdrop.MultiStopPaymentInput{Method: waysdrop.PaymentMethodWallet, CallbackURL: "https://x.example"}},
		"walletCurrency with CHECKOUT": {QuoteID: "q", Payment: waysdrop.MultiStopPaymentInput{Method: waysdrop.PaymentMethodCheckout, WalletCurrency: "NGN"}},
		"no payment method":            {QuoteID: "q"},
	}
	for name, body := range bad {
		s := newStub(t, 201, ok(obj{}), nil)
		if _, err := s.client(t, "").CreateMultiStopDelivery(body, waysdrop.CreateMultiStopDeliveryOptions{IdempotencyKey: "k"}); err == nil {
			t.Fatalf("%s: accepted", name)
		}
		if len(s.calls) != 0 {
			t.Fatalf("%s: %d calls sent", name, len(s.calls))
		}
	}
}

func TestCourierChoiceWritesOnlyItsModeKey(t *testing.T) {
	cases := map[string]struct {
		c    waysdrop.CourierChoice
		want obj
	}{
		"anyone":    {waysdrop.CourierAnyone(), obj{"mode": "ANYONE"}},
		"saved":     {waysdrop.CourierSaved(), obj{"mode": "SAVED"}},
		"saved ids": {waysdrop.CourierSaved("a", "b"), obj{"mode": "SAVED", "courierProfileIds": []any{"a", "b"}}},
		"company":   {waysdrop.CourierCompany("c1"), obj{"mode": "COMPANY", "companyProfileId": "c1"}},
		"specific":  {waysdrop.CourierSpecific("u1"), obj{"mode": "SPECIFIC", "courierProfileId": "u1"}},
	}
	for name, tc := range cases {
		if got := jsonOf(t, tc.c); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: got %v", name, got)
		}
	}
}

func TestConvertCurrencySendsTheAmountWithoutExponent(t *testing.T) {
	s := newStub(t, 200, ok(obj{"from": "NGN", "to": "USD", "amount": 1e21, "convertedAmount": 1, "rate": 1}), nil)
	if _, err := s.client(t, "").ConvertCurrency(1e21, "NGN", "USD"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.calls[0].URI, "amount=1000000000000000000000&") {
		t.Fatalf("uri = %s", s.calls[0].URI)
	}
	s = newStub(t, 200, ok(obj{"from": "NGN", "to": "USD", "amount": 12.5, "convertedAmount": 1, "rate": 1}), nil)
	if _, err := s.client(t, "").ConvertCurrency(12.5, "NGN", "USD"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.calls[0].URI, "amount=12.5&") {
		t.Fatalf("uri = %s", s.calls[0].URI)
	}
}
