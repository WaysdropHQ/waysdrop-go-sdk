package waysdrop_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

// Orders.List, Shoppers.SignOut, the error fields and the new fields of the answers.

func apiErrorOf(t *testing.T, err error) *waysdrop.Error {
	t.Helper()
	var apiErr *waysdrop.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("not an API error: %v", err)
	}
	return apiErr
}

func orderSummary(extra obj) obj {
	out := obj{
		"orderId": sfOrder, "orderNumber": "ORD-100045", "branchId": sfStore, "branchName": "Example Store",
		"status": "CONFIRMED", "method": "DELIVERY", "placedAt": "2026-12-10T10:00:00.000Z",
		"total": money("1550000"), "payment": "PAID",
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func TestStorefrontOrdersListSendsTheFiltersAndNoShopperToken(t *testing.T) {
	answer := obj{
		"items": []any{
			orderSummary(obj{"checkoutId": "c-1", "paymentReference": "PAY-0001", "updatedAt": "2026-12-10T10:04:00.000Z"}),
			// An old order, and values this version does not know.
			orderSummary(obj{"checkoutId": nil, "paymentReference": nil, "updatedAt": "2026-12-09T10:00:00.000Z", "status": "ON_HOLD", "payment": "PART_PAID", "extra": true}),
		},
		"page": obj{"limit": 2, "nextCursor": "next_-1"},
	}
	s := newStub(t, 200, ok(answer), nil)
	orders := s.client(t, "USD").Storefront.Orders

	first, err := orders.List(sfStore, &waysdrop.StorefrontListOrdersParams{
		// A time in another zone goes out as UTC.
		UpdatedSince: time.Date(2026, 12, 10, 10, 0, 0, 0, time.FixedZone("WAT", 3600)),
		Limit:        2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := orders.List(sfStore, &waysdrop.StorefrontListOrdersParams{
		UpdatedSinceText: "2026-12-10T10:00:00+01:00", Limit: 2, Cursor: *first.Page.NextCursor,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := orders.List(sfStore, nil); err != nil {
		t.Fatal(err)
	}

	wantURIs(t, s,
		"GET /api/stores/"+sfStore+"/orders?limit=2&updatedSince=2026-12-10T09%3A00%3A00.000Z",
		"GET /api/stores/"+sfStore+"/orders?cursor=next_-1&limit=2&updatedSince=2026-12-10T10%3A00%3A00%2B01%3A00",
		"GET /api/stores/"+sfStore+"/orders",
	)
	sent, err := url.Parse(s.calls[1].URI)
	if err != nil || sent.Query().Get("updatedSince") != "2026-12-10T10:00:00+01:00" {
		t.Errorf("the + was lost: %v %v", sent, err)
	}
	for _, c := range s.calls {
		if c.Header.Get("X-Shopper-Token") != "" || c.Header.Get("Idempotency-Key") != "" || len(c.Body) != 0 {
			t.Errorf("unexpected header or body on %s", c.URI)
		}
	}
	paid, old := first.Items[0], first.Items[1]
	if paid.OrderID != sfOrder || paid.UpdatedAt != "2026-12-10T10:04:00.000Z" ||
		paid.CheckoutID == nil || *paid.CheckoutID != "c-1" || paid.PaymentReference == nil || *paid.PaymentReference != "PAY-0001" {
		t.Errorf("item = %+v", paid)
	}
	if old.CheckoutID != nil || old.PaymentReference != nil || old.Status != "ON_HOLD" || old.Payment != "PART_PAID" {
		t.Errorf("old item = %+v", old)
	}

	_, err = orders.List(sfStore, &waysdrop.StorefrontListOrdersParams{UpdatedSince: time.Now(), UpdatedSinceText: "2026-12-10T10:00:00Z"})
	if err == nil || len(s.calls) != 3 {
		t.Errorf("both filters: %v, %d calls", err, len(s.calls))
	}
}

func TestStorefrontOrdersListErrors(t *testing.T) {
	for code, status := range map[string]int{"VALIDATION_FAILED": 400, "INVALID_CURSOR": 400, "STORE_NOT_FOUND": 404} {
		s := newStub(t, status, apiError(status, "No.", obj{"code": code}), nil)
		_, err := s.client(t, "").Storefront.Orders.List(sfStore, nil)
		if e := apiErrorOf(t, err); e.Code() != code || e.StatusCode != status || len(s.calls) != 1 {
			t.Errorf("%s: %v, %d calls", code, err, len(s.calls))
		}
	}
}

func TestStorefrontSignOutSendsTheTokenAndNoBody(t *testing.T) {
	s := newStub(t, 200, ok(obj{"signedOut": true}), nil)
	out, err := s.client(t, "USD").Storefront.Shoppers.SignOut(sfStore, waysdrop.StorefrontCallOptions{ShopperToken: sfToken, IdempotencyKey: "not-sent"})
	if err != nil || !out.SignedOut {
		t.Fatal(out, err)
	}
	wantURIs(t, s, "POST /api/stores/"+sfStore+"/shoppers/sign-out")
	c := s.calls[0]
	if c.Header.Get("X-Shopper-Token") != sfToken || c.Header.Get("Idempotency-Key") != "" || len(c.Body) != 0 || c.Header.Get("Content-Type") != "" {
		t.Errorf("headers %v body %q", c.Header, c.Body)
	}
}

func TestStorefrontSignOutWithoutATokenSendsNothing(t *testing.T) {
	s := newStub(t, 200, ok(obj{"signedOut": true}), nil)
	_, err := s.client(t, "").Storefront.Shoppers.SignOut(sfStore, waysdrop.StorefrontCallOptions{})
	if err == nil || !strings.Contains(err.Error(), "shopperToken") || len(s.calls) != 0 {
		t.Fatalf("err = %v, calls = %d", err, len(s.calls))
	}
}

func TestStorefrontSignOutFailuresAreToldApartAndSentOnce(t *testing.T) {
	ended := newStub(t, 401, apiError(401, "Signed out already.", obj{"code": "SHOPPER_TOKEN_INVALID"}), nil)
	_, err := ended.client(t, "").Storefront.Shoppers.SignOut(sfStore, waysdrop.StorefrontCallOptions{ShopperToken: sfToken})
	if !waysdrop.IsCode(err, "SHOPPER_TOKEN_INVALID") || apiErrorOf(t, err).StatusCode != 401 || len(ended.calls) != 1 {
		t.Fatalf("401: %v, %d calls", err, len(ended.calls))
	}
	busy := newStub(t, 503, apiError(503, "Busy.", obj{"code": "SERVICE_BUSY", "nextStep": "Send it again."}), map[string]string{"Retry-After": "5"})
	_, err = busy.client(t, "").Storefront.Shoppers.SignOut(sfStore, waysdrop.StorefrontCallOptions{ShopperToken: sfToken})
	e := apiErrorOf(t, err)
	if e.Code() != "SERVICE_BUSY" || e.StatusCode != 503 || e.RetryAfter != 5*time.Second || e.NextStep != "Send it again." || len(busy.calls) != 1 {
		t.Fatalf("503: %v %+v, %d calls", err, e, len(busy.calls))
	}
}

func TestEveryCommonCodeCarriesItsStatusNextStepAndCorrelationID(t *testing.T) {
	if len(waysdrop.CommonErrorStatus) != 21 {
		t.Errorf("%d common codes", len(waysdrop.CommonErrorStatus))
	}
	for code, status := range waysdrop.CommonErrorStatus {
		s := newStub(t, status, apiError(status, "No.", obj{"code": code, "nextStep": "Do " + code}), nil)
		_, err := s.client(t, "").Storefront.Catalogue.GetStore(sfStore)
		e := apiErrorOf(t, err)
		if e.Code() != code || e.StatusCode != status || e.NextStep != "Do "+code || e.CorrelationID != "corr-1" || len(s.calls) != 1 {
			t.Errorf("%s: %+v", code, e)
		}
		for name, other := range map[string]map[string]int{"storefront": waysdrop.StorefrontErrorStatus, "multi-stop": waysdrop.MultiStopErrorStatus} {
			if got, ok := other[code]; ok && got != status {
				t.Errorf("%s: %s says %d, common %d", code, name, got, status)
			}
		}
	}
}

func TestTheNewStorefrontCodesHaveTheirStatus(t *testing.T) {
	for code, want := range map[string]int{
		"INVALID_OPTIONS": 400, "INVALID_DELIVERY_SLOT": 400, "PROMO_INVALID": 400,
		"ACCOUNT_BANNED": 403, "ACCOUNT_CLOSED": 403, "ACCOUNT_UNAVAILABLE": 403, "IDENTITY_BLOCKED": 403,
		"PRODUCT_UNAVAILABLE": 409, "STORE_UNAVAILABLE": 409, "PROMO_CONFLICT": 409, "FLASH_SOLD_OUT": 409,
		"FLASH_ENDED": 409, "FLASH_LIMIT_REACHED": 409, "OWN_STORE_PURCHASE": 409,
		"CHECKOUT_SESSION_EXPIRED": 410,
		"PICKUP_UNAVAILABLE":       422, "CHECKOUT_STORE_LIMIT": 422, "ADDRESS_NOT_FOUND": 422,
		"ADDRESS_OUT_OF_SERVICE_AREA": 422, "STORE_OUT_OF_RANGE": 422, "DELIVERY_UNAVAILABLE": 422,
		"ROUTE_UNREACHABLE": 422, "PACKAGE_TOO_HEAVY_FOR_TYPE": 422, "PHONE_COUNTRY_UNAVAILABLE": 422,
		"PRICING_UNAVAILABLE": 503, "MAPS_UPSTREAM_UNAVAILABLE": 503,
	} {
		if got := waysdrop.StorefrontErrorStatus[code]; got != want {
			t.Errorf("%s = %d, want %d", code, got, want)
		}
	}
	for _, code := range []string{"PAYMENT_METHOD_NOT_SUPPORTED", "DELIVERY_TYPE_NOT_SUPPORTED"} {
		if waysdrop.DeliveryRequestErrorStatus[code] != 422 {
			t.Errorf("%s = %d", code, waysdrop.DeliveryRequestErrorStatus[code])
		}
	}
}

func TestPricingUnavailableKeepsTheStatusOfTheAnswer(t *testing.T) {
	if waysdrop.MultiStopErrorStatus["PRICING_UNAVAILABLE"] != 422 || waysdrop.StorefrontErrorStatus["PRICING_UNAVAILABLE"] != 503 {
		t.Error("maps")
	}
	for _, status := range []int{422, 503} {
		s := newStub(t, status, apiError(status, "No price.", obj{"code": "PRICING_UNAVAILABLE"}), nil)
		_, err := s.client(t, "").Storefront.Orders.Quote(sfStore, waysdrop.StorefrontQuoteRequest{}, waysdrop.StorefrontCallOptions{})
		if e := apiErrorOf(t, err); e.Code() != "PRICING_UNAVAILABLE" || e.StatusCode != status {
			t.Errorf("%d: %v", status, err)
		}
	}
}

func TestALimitWithoutAWaitHasNoRetryAfter(t *testing.T) {
	s := newStub(t, 429, apiError(429, "Too many.", obj{"code": "PRICE_OFFER_LIMIT", "limit": "TOO_MANY_LIVE"}), nil)
	_, err := s.client(t, "").Storefront.PriceOffers.Make(sfStore, waysdrop.BagItemProduct("p", 1), "100",
		waysdrop.StorefrontCallOptions{ShopperToken: sfToken, IdempotencyKey: "k"})
	if e := apiErrorOf(t, err); e.Code() != "PRICE_OFFER_LIMIT" || e.RetryAfter != 0 || e.Details["limit"] != "TOO_MANY_LIVE" {
		t.Fatalf("%+v", e)
	}
}

func TestFieldErrorsAreAlwaysAListAndNeverLoseTheError(t *testing.T) {
	two := []waysdrop.FieldError{{Field: "items.0.quantity", Message: "must be at least 1"}, {Field: "currency", Message: "is required"}}
	sent := []any{
		obj{"field": "items.0.quantity", "message": "must be at least 1"},
		obj{"field": "currency", "message": "is required", "extra": 1},
	}
	for name, c := range map[string]struct {
		errors any
		want   []waysdrop.FieldError
	}{
		"two fields":  {sent, two},
		"absent":      {nil, []waysdrop.FieldError{}},
		"text":        {"everything is wrong", []waysdrop.FieldError{}},
		"an object":   {obj{"field": "a", "message": "b"}, []waysdrop.FieldError{}},
		"bad entries": {append([]any{nil, "x", 7, []any{}, obj{"field": "a"}, obj{"message": "b"}, obj{"field": 1, "message": "b"}, obj{"field": "a", "message": nil}}, sent...), two},
	} {
		details := obj{"code": "VALIDATION_FAILED"}
		if c.errors != nil {
			details["errors"] = c.errors
		}
		// "absent" sends no key; a JSON null is checked after the loop.
		s := newStub(t, 400, apiError(400, "Check the fields.", details), nil)
		_, err := s.client(t, "").Storefront.Catalogue.GetStore(sfStore)
		e := apiErrorOf(t, err)
		if e.Code() != "VALIDATION_FAILED" || e.FieldErrors == nil || !slices.Equal(e.FieldErrors, c.want) {
			t.Errorf("%s: %+v", name, e.FieldErrors)
		}
	}
	null := newStub(t, 400, apiError(400, "Check the fields.", obj{"code": "VALIDATION_FAILED", "errors": nil, "nextStep": 7}), nil)
	_, err := null.client(t, "").Storefront.Catalogue.GetStore(sfStore)
	if e := apiErrorOf(t, err); e.FieldErrors == nil || len(e.FieldErrors) != 0 || e.NextStep != "" {
		t.Errorf("null: %+v", e)
	}
}

func TestCorrelationIDComesFromTheBodyElseTheHeader(t *testing.T) {
	both := newStub(t, 500, apiError(500, "Broke.", obj{}), map[string]string{"X-Correlation-Id": "from-header"})
	_, err := both.client(t, "").GetAccount()
	if e := apiErrorOf(t, err); e.CorrelationID != "corr-1" {
		t.Errorf("body: %q", e.CorrelationID)
	}
	headerOnly := newStub(t, 500, obj{"statusCode": 500, "message": "Broke."}, map[string]string{"X-Correlation-Id": "from-header"})
	_, err = headerOnly.client(t, "").GetAccount()
	if e := apiErrorOf(t, err); e.CorrelationID != "from-header" || e.NextStep != "" || len(e.FieldErrors) != 0 {
		t.Errorf("header: %+v", e)
	}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Correlation-Id", "from-proxy")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>502 Bad Gateway</html>"))
	}))
	t.Cleanup(proxy.Close)
	_, err = merchantClient(t, waysdrop.Options{BaseURL: proxy.URL}).Storefront.Orders.List(sfStore, nil)
	if e := apiErrorOf(t, err); e.StatusCode != 502 || e.CorrelationID != "from-proxy" || e.Code() != "" {
		t.Errorf("html: %+v", e)
	}
}

func TestAnUnknownCodeStillParses(t *testing.T) {
	s := newStub(t, 418, apiError(418, "New.", obj{"code": "SOMETHING_NEW", "nextStep": "Read the docs.", "more": obj{"a": 1}}), nil)
	_, err := s.client(t, "").Storefront.Shoppers.SignOut(sfStore, waysdrop.StorefrontCallOptions{ShopperToken: sfToken})
	if e := apiErrorOf(t, err); e.Code() != "SOMETHING_NEW" || e.StatusCode != 418 || e.NextStep != "Read the docs." || e.Details["more"] == nil {
		t.Fatalf("%+v", e)
	}
}

// answered answers one call with data and hands back what call read.
func answered[T any](t *testing.T, data any, call func(*waysdrop.Client) (T, error)) T {
	t.Helper()
	s := newStub(t, 200, ok(data), nil)
	out, err := call(s.client(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func is(p *string, want string) bool { return p != nil && *p == want }

func TestStoreBranchAndStockHaveTheNewFields(t *testing.T) {
	const back = "2026-12-27T07:00:00.000Z"
	store := answered(t, obj{"id": sfStore, "closedUntil": back}, func(c *waysdrop.Client) (waysdrop.StorefrontStore, error) {
		return c.Storefront.Catalogue.GetStore(sfStore)
	})
	branches := answered(t, sfPage(obj{"id": sfBranch, "closedUntil": nil, "location": obj{"lat": 6.5, "lon": 3.3, "lng": 3.3}}),
		func(c *waysdrop.Client) (waysdrop.StorefrontPage[waysdrop.StorefrontBranch], error) {
			return c.Storefront.Catalogue.ListBranches(sfStore, nil)
		})
	stock := answered(t, sfPage(
		obj{"productId": "p", "variantId": nil, "branchProductId": "bp", "branchVariantId": nil},
		obj{"productId": nil, "variantId": nil, "branchProductId": "bp2", "branchVariantId": "bv"},
	), func(c *waysdrop.Client) (waysdrop.StorefrontPage[waysdrop.StorefrontBranchStock], error) {
		return c.Storefront.Stock.List(sfStore, sfBranch, nil)
	})
	if !is(store.ClosedUntil, back) {
		t.Errorf("store: %v", store.ClosedUntil)
	}
	b := branches.Items[0]
	if b.ClosedUntil != nil || b.Location == nil || b.Location.Lat != 6.5 || b.Location.Lon() != 3.3 || b.Location.Lng != 3.3 {
		t.Errorf("branch: %+v", b.Location)
	}
	if stock.Items[0].BranchProductID != "bp" || stock.Items[0].BranchVariantID != nil || !is(stock.Items[1].BranchVariantID, "bv") {
		t.Errorf("stock: %+v", stock.Items)
	}
}

func TestQuoteHasTheHolidayKindAndNullReason(t *testing.T) {
	quote := answered(t, obj{
		"shipments": []any{obj{
			"opening": obj{"closedUntil": "2026-12-27T07:00:00.000Z", "closedUntilLabel": "Sun 27 Dec, 8:00 AM"},
			"lines": []any{
				obj{"issue": obj{"code": "INSUFFICIENT_STOCK", "message": "Only 1 left.", "available": 1, "reason": nil}},
				obj{"issue": obj{"code": "PRICE_OFFER_UNAVAILABLE", "message": "Gone.", "reason": "A_NEW_REASON"}},
			},
		}},
		"offers":   []any{obj{"kind": "A_NEW_KIND", "mechanic": "A_NEW_KIND"}},
		"progress": []any{obj{"kind": "BXGY", "mechanic": "BXGY"}},
	}, func(c *waysdrop.Client) (waysdrop.StorefrontBagQuote, error) {
		return c.Storefront.Orders.Quote(sfStore, waysdrop.StorefrontQuoteRequest{}, waysdrop.StorefrontCallOptions{})
	})
	opening, lines := quote.Shipments[0].Opening, quote.Shipments[0].Lines
	if opening.ClosedUntil == nil || !is(opening.ClosedUntilLabel, "Sun 27 Dec, 8:00 AM") {
		t.Errorf("opening: %+v", opening)
	}
	if lines[0].Issue.Reason != "" || lines[1].Issue.Reason != "A_NEW_REASON" {
		t.Errorf("reasons: %+v %+v", lines[0].Issue, lines[1].Issue)
	}
	if quote.Offers[0].Kind != "A_NEW_KIND" || quote.Progress[0].Kind != waysdrop.StorefrontOfferKindBXGY {
		t.Errorf("kinds: %+v %+v", quote.Offers, quote.Progress)
	}
}

func TestSignInOrdersAndRefundsHaveTheNewFields(t *testing.T) {
	const ends, latest = "2026-12-10T10:30:00.000Z", "2026-12-10T12:00:00.000Z"
	session := answered(t, obj{"shopperToken": sfToken, "expiresAt": ends, "sessionEndsAt": latest, "canOrder": true},
		func(c *waysdrop.Client) (waysdrop.StorefrontShopperSession, error) {
			return c.Storefront.Shoppers.Verify(sfStore, waysdrop.StorefrontVerifyRequest{Contact: waysdrop.StorefrontEmail("a@example.com")})
		})
	me := answered(t, obj{"expiresAt": ends, "sessionEndsAt": latest, "orders": sfPage(orderSummary(obj{"checkoutId": "c-1", "paymentReference": nil}))},
		func(c *waysdrop.Client) (waysdrop.StorefrontShopper, error) {
			return c.Storefront.Shoppers.Me(sfStore, nil, waysdrop.StorefrontCallOptions{ShopperToken: sfToken})
		})
	order := answered(t, orderSummary(obj{"checkoutId": "c-1", "paymentReference": "PAY-0001"}), func(c *waysdrop.Client) (waysdrop.StorefrontOrder, error) {
		return c.Storefront.Orders.Get(sfStore, sfOrder, waysdrop.StorefrontCallOptions{})
	})
	placed := answered(t, obj{"checkoutId": "c-1", "paymentReference": "PAY-0001"}, func(c *waysdrop.Client) (waysdrop.StorefrontOrderPlaced, error) {
		return c.Storefront.Orders.Create(sfStore, waysdrop.StorefrontCreateOrderRequest{}, waysdrop.StorefrontCallOptions{ShopperToken: sfToken, IdempotencyKey: "k"})
	})
	if session.ExpiresAt != ends || session.SessionEndsAt != latest || strings.Contains(session.String(), sfToken) {
		t.Errorf("session: %s", session)
	}
	if me.ExpiresAt != ends || me.SessionEndsAt != latest || !is(me.Orders.Items[0].CheckoutID, "c-1") || me.Orders.Items[0].PaymentReference != nil {
		t.Errorf("me: %+v", me)
	}
	if !is(order.CheckoutID, "c-1") || !is(order.PaymentReference, "PAY-0001") {
		t.Errorf("order: %+v", order.StorefrontOrderSummary)
	}
	if placed.CheckoutID != "c-1" || !is(placed.PaymentReference, "PAY-0001") {
		t.Errorf("placed: %+v", placed)
	}
	for _, status := range []waysdrop.StorefrontRefundStatus{waysdrop.RefundDeclined, waysdrop.RefundNeedsSupport, "A_NEW_STATE"} {
		back := answered(t, obj{"activeReturn": obj{"refund": obj{"status": status}}}, func(c *waysdrop.Client) (waysdrop.StorefrontReturn, error) {
			return c.Storefront.Returns.Get(sfStore, sfOrder, waysdrop.StorefrontCallOptions{ShopperToken: sfToken})
		})
		if back.ActiveReturn.Refund.Status != status {
			t.Errorf("refund: %s", back.ActiveReturn.Refund.Status)
		}
	}
}

func TestCreateDeliveryRequestAnswerHasEnginePaymentAndQuote(t *testing.T) {
	create := func(c *waysdrop.Client) (waysdrop.CreateDeliveryResponse, error) {
		return c.CreateDeliveryRequest(obj{}, "")
	}
	debit := obj{"amount": money("250000"), "covers": money("250000")}
	full := answered(t, obj{
		"id": "d1", "engine": "V2", "quote": obj{"total": money("500000")},
		"payment": obj{
			"status": "PAID", "method": "WALLET", "walletChannel": "MERCHANT", "reference": "PAY-1", "due": money("250000"),
			"debits": []any{debit}, "packageValue": obj{"amount": money("900"), "debits": []any{debit}},
		},
	}, create)
	p := full.Payment
	if full.Engine != waysdrop.DeliveryEngineV2 || full.Quote == nil || full.Quote.Total.AmountMinor != "500000" || p == nil ||
		p.Status != waysdrop.DeliveryRequestPaid || p.Method != waysdrop.PaymentMethodWallet || p.WalletChannel != "MERCHANT" ||
		p.Reference != "PAY-1" || p.Due.AmountMinor != "250000" || p.Debits[0].Covers.AmountMinor != "250000" ||
		p.PackageValue.Amount.AmountMinor != "900" || len(p.PackageValue.Debits) != 1 {
		t.Fatalf("%+v %+v", full, p)
	}
	retry := answered(t, obj{"id": "d1", "engine": "V2", "payment": obj{"status": "PENDING"}, "quote": obj{"total": nil}}, create)
	if retry.Payment.Status != waysdrop.DeliveryRequestPending || retry.Payment.Method != "" || retry.Payment.Due != nil || retry.Quote.Total != nil {
		t.Errorf("retry: %+v", retry.Payment)
	}
	older := answered(t, obj{"id": "d0"}, create)
	if older.Engine != "" || older.Payment != nil || older.Quote != nil {
		t.Errorf("older: %+v", older)
	}
}
