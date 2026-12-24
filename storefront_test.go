package waysdrop_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

const (
	sfStore  = "0193b2f4-0000-7000-8000-00000000b001"
	sfBranch = "0193b2f4-0000-7000-8000-00000000b002"
	sfOrder  = "0193b2f4-0000-7000-8000-00000000f001"
	sfToken  = "shopper-token-example"
)

func sfPage(items ...any) obj {
	if items == nil {
		items = []any{}
	}
	return obj{"items": items, "page": obj{"limit": 20, "nextCursor": nil}}
}

func (s *stub) uris() []string {
	out := make([]string, len(s.calls))
	for i, c := range s.calls {
		out[i] = c.Method + " " + c.URI
	}
	return out
}

func wantURIs(t *testing.T, s *stub, want ...string) {
	t.Helper()
	got := s.uris()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n got %q\nwant %q", got, want)
	}
}

// 1. Catalogue reads: paths, query, no display currency, no shopper header, no body.
func TestStorefrontCatalogueReadsNeverAddTheDisplayCurrency(t *testing.T) {
	s := newStub(t, 200, ok(sfPage()), nil)
	sf := s.client(t, "USD").Storefront
	if _, err := sf.Catalogue.ListStores(&waysdrop.StorefrontPageParams{Limit: 5, Cursor: "abc_-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sf.Catalogue.ListBranches(sfStore, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := sf.Catalogue.ListOffers(sfStore, &waysdrop.StorefrontListOffersParams{Currency: "GHS"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sf.Stock.List(sfStore, sfBranch, &waysdrop.StorefrontPageParams{Limit: 50}); err != nil {
		t.Fatal(err)
	}
	// GetStore answers a store, not a page.
	one := newStub(t, 200, ok(obj{"id": sfStore, "currency": "NGN", "support": obj{}}), nil)
	st, err := one.client(t, "USD").Storefront.Catalogue.GetStore(sfStore)
	if err != nil || st.ID != sfStore {
		t.Fatalf("GetStore: %v %+v", err, st)
	}
	wantURIs(t, s,
		"GET /api/stores?cursor=abc_-1&limit=5",
		"GET /api/stores/"+sfStore+"/branches",
		"GET /api/stores/"+sfStore+"/offers?currency=GHS",
		"GET /api/stores/"+sfStore+"/branches/"+sfBranch+"/stock?limit=50",
	)
	wantURIs(t, one, "GET /api/stores/"+sfStore)
	for _, c := range append(s.calls, one.calls...) {
		if c.Header.Get("api-key") != apiKey {
			t.Errorf("api-key = %q", c.Header.Get("api-key"))
		}
		if c.Header.Get("X-Shopper-Token") != "" || len(c.Body) != 0 {
			t.Errorf("unexpected shopper header or body on %s", c.URI)
		}
	}
}

// 2. listProducts encoding.
func TestStorefrontListProductsEncodesTagsIdsAndUpdatedSince(t *testing.T) {
	s := newStub(t, 200, ok(sfPage()), nil)
	_, err := s.client(t, "").Storefront.Catalogue.ListProducts(sfStore, &waysdrop.StorefrontListProductsParams{
		Q:        "trail shoe",
		Category: "Shoes",
		Tags:     []waysdrop.StorefrontAttribute{{Key: "range", Value: "Active"}, {Key: "fit", Value: "Wide & long"}},
		IDs:      []string{"0193b2f4-0000-7000-8000-00000000e201", "0193b2f4-0000-7000-8000-00000000e202"},
		// A non-UTC time is converted to UTC with a Z.
		UpdatedSince: time.Date(2026, 12, 1, 1, 0, 0, 0, time.FixedZone("WAT", 3600)),
		Currency:     "NGN",
		Limit:        10,
	})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(s.calls[0].URI)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Path != "/api/stores/"+sfStore+"/products" {
		t.Errorf("path = %s", u.Path)
	}
	if got := q["tag"]; strings.Join(got, "|") != "range=Active|fit=Wide & long" {
		t.Errorf("tag = %q", got)
	}
	if !strings.Contains(u.RawQuery, "tag=range%3DActive&tag=fit%3DWide+%26+long") {
		t.Errorf("tag order lost in %s", u.RawQuery)
	}
	if q.Get("ids") != "0193b2f4-0000-7000-8000-00000000e201,0193b2f4-0000-7000-8000-00000000e202" {
		t.Errorf("ids = %q", q.Get("ids"))
	}
	if q.Get("updatedSince") != "2026-12-01T00:00:00.000Z" {
		t.Errorf("updatedSince = %q", q.Get("updatedSince"))
	}
	if q.Get("q") != "trail shoe" || q.Get("category") != "Shoes" || q.Get("limit") != "10" || q.Get("currency") != "NGN" {
		t.Errorf("query = %s", u.RawQuery)
	}

	// Unset fields and an empty ids list are left out.
	bare := newStub(t, 200, ok(sfPage()), nil)
	if _, err := bare.client(t, "USD").Storefront.Catalogue.ListProducts(sfStore, &waysdrop.StorefrontListProductsParams{IDs: []string{}}); err != nil {
		t.Fatal(err)
	}
	wantURIs(t, bare, "GET /api/stores/"+sfStore+"/products")
}

// 3. getProduct escapes idOrSlug.
func TestStorefrontGetProductEscapesTheIdOrSlug(t *testing.T) {
	s := newStub(t, 200, ok(obj{"id": "p1", "slug": "x", "name": "n"}), nil)
	if _, err := s.client(t, "").Storefront.Catalogue.GetProduct(sfStore, "trail shoe/2", "NGN"); err != nil {
		t.Fatal(err)
	}
	wantURIs(t, s, "GET /api/stores/"+sfStore+"/products/trail%20shoe%2F2?currency=NGN")
}

// 4. stock.set.
func TestStorefrontStockSetSendsPutItemsAndKeyAndReturnsRowResults(t *testing.T) {
	result := obj{
		"updated": 1, "unchanged": 0, "conflicts": 1, "failed": 0,
		"items": []any{
			obj{"index": 0, "status": "UPDATED", "available": 7, "error": nil},
			obj{"index": 1, "status": "CONFLICT", "available": 2, "error": obj{"code": "STOCK_CHANGED", "message": "The count changed."}},
		},
	}
	s := newStub(t, 200, ok(result), nil)
	rows := []waysdrop.StorefrontStockRow{
		waysdrop.StockBySKU("BX-M-BLK", 7).WithExpected(5),
		waysdrop.StockByVariantID("0193b2f4-0000-7000-8000-00000000e301", 4).WithExpected(3),
		waysdrop.StockByProductID("0193b2f4-0000-7000-8000-00000000e201", 0),
	}
	out, err := s.client(t, "USD").Storefront.Stock.Set(sfStore, sfBranch, rows, waysdrop.StorefrontCallOptions{IdempotencyKey: "stock-2026-12-21T10:00"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Updated != 1 || out.Conflicts != 1 || len(out.Items) != 2 ||
		out.Items[1].Status != waysdrop.StockResultConflict || out.Items[1].Error == nil ||
		out.Items[1].Error.Code != waysdrop.StockRowStockChanged || out.Items[1].Available == nil || *out.Items[1].Available != 2 ||
		out.Items[0].Error != nil {
		t.Fatalf("result = %+v", out)
	}
	wantURIs(t, s, "PUT /api/stores/"+sfStore+"/branches/"+sfBranch+"/stock")
	c := s.calls[0]
	if c.Header.Get("Idempotency-Key") != "stock-2026-12-21T10:00" {
		t.Errorf("key = %q", c.Header.Get("Idempotency-Key"))
	}
	want := obj{"items": []any{
		obj{"sku": "BX-M-BLK", "available": float64(7), "expected": float64(5)},
		obj{"variantId": "0193b2f4-0000-7000-8000-00000000e301", "available": float64(4), "expected": float64(3)},
		obj{"productId": "0193b2f4-0000-7000-8000-00000000e201", "available": float64(0)},
	}}
	if fmt.Sprint(parseBody(t, c.Body)) != fmt.Sprint(want) {
		t.Errorf("body = %s", c.Body)
	}
}

// A stock row names exactly one identifier: the zero value is refused before any request.
func TestStorefrontStockRowWithoutAnIdentifierSendsNothing(t *testing.T) {
	s := newStub(t, 200, ok(obj{}), nil)
	_, err := s.client(t, "").Storefront.Stock.Set(sfStore, sfBranch, []waysdrop.StorefrontStockRow{{}}, waysdrop.StorefrontCallOptions{IdempotencyKey: "k1"})
	if err == nil || len(s.calls) != 0 {
		t.Fatalf("err = %v, calls = %d", err, len(s.calls))
	}
}

// 5. syncProducts.
func TestStorefrontSyncProductsPostsTheBodyWithTheKey(t *testing.T) {
	s := newStub(t, 200, ok(obj{"created": 0, "updated": 0, "unchanged": 0, "failed": 0, "items": []any{}}), nil)
	w := 400
	_, err := s.client(t, "").Storefront.Catalogue.SyncProducts(sfStore, waysdrop.StorefrontProductSyncRequest{
		Products: []waysdrop.StorefrontSyncProduct{{
			SKU: "BX-M-BLK", Name: "Trail shoe", WeightGrams: &w,
			Price: &waysdrop.StorefrontSyncPrice{AmountMinor: "2500000", Currency: "NGN"},
		}},
	}, waysdrop.StorefrontCallOptions{IdempotencyKey: "sync-1"})
	if err != nil {
		t.Fatal(err)
	}
	wantURIs(t, s, "POST /api/stores/"+sfStore+"/products/sync")
	if s.calls[0].Header.Get("Idempotency-Key") != "sync-1" {
		t.Errorf("key = %q", s.calls[0].Header.Get("Idempotency-Key"))
	}
	want := `map[products:[map[name:Trail shoe price:map[amountMinor:2500000 currency:NGN] sku:BX-M-BLK weightGrams:400]]]`
	if got := fmt.Sprint(parseBody(t, s.calls[0].Body)); got != want {
		t.Errorf("body = %s", got)
	}
}

// 6. A missing or malformed key fails before any request, on all four writes.
func TestStorefrontBadIdempotencyKeysSendNothing(t *testing.T) {
	s := newStub(t, 200, ok(obj{}), nil)
	sf := s.client(t, "").Storefront
	for _, key := range []string{"", "has space", strings.Repeat("x", 256), "é"} {
		opts := waysdrop.StorefrontCallOptions{ShopperToken: sfToken, IdempotencyKey: key}
		if _, err := sf.Stock.Set(sfStore, sfBranch, []waysdrop.StorefrontStockRow{waysdrop.StockBySKU("A", 1)}, opts); err == nil {
			t.Errorf("stock.Set accepted key %q", key)
		}
		if _, err := sf.Orders.Create(sfStore, waysdrop.StorefrontCreateOrderRequest{}, opts); err == nil {
			t.Errorf("orders.Create accepted key %q", key)
		}
		if _, err := sf.Returns.Book(sfStore, sfOrder, waysdrop.StorefrontReturnBookRequest{}, opts); err == nil {
			t.Errorf("returns.Book accepted key %q", key)
		}
		if _, err := sf.Catalogue.SyncProducts(sfStore, waysdrop.StorefrontProductSyncRequest{}, opts); err == nil {
			t.Errorf("catalogue.SyncProducts accepted key %q", key)
		}
	}
	if len(s.calls) != 0 {
		t.Fatalf("%d requests were sent", len(s.calls))
	}
}

// 7. Sign-in: sendCode, verify, then me with the token header, and the token is not in the URL.
func TestStorefrontShopperSignInThenMe(t *testing.T) {
	s := newStub(t, 200, ok(obj{"orders": sfPage()}), nil)
	sf := s.client(t, "").Storefront
	phone := waysdrop.StorefrontPhone("+2348000000000")
	if _, err := sf.Shoppers.SendCode(sfStore, waysdrop.StorefrontLoginCodeRequest{Contact: phone, ShopperIP: "203.0.113.7"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sf.Shoppers.Verify(sfStore, waysdrop.StorefrontVerifyRequest{Contact: phone, LoginID: "login-1", Code: "123456"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sf.Shoppers.Me(sfStore, &waysdrop.StorefrontPageParams{Limit: 5}, waysdrop.StorefrontCallOptions{ShopperToken: sfToken}); err != nil {
		t.Fatal(err)
	}
	wantURIs(t, s,
		"POST /api/stores/"+sfStore+"/shoppers/login-code",
		"POST /api/stores/"+sfStore+"/shoppers/verify",
		"GET /api/stores/"+sfStore+"/shoppers/me?limit=5",
	)
	if got := fmt.Sprint(parseBody(t, s.calls[0].Body)); got != "map[phone:+2348000000000 shopperIp:203.0.113.7]" {
		t.Errorf("sendCode body = %s", got)
	}
	if got := fmt.Sprint(parseBody(t, s.calls[1].Body)); got != "map[code:123456 loginId:login-1 phone:+2348000000000]" {
		t.Errorf("verify body = %s", got)
	}
	if s.calls[0].Header.Get("X-Shopper-Token") != "" || s.calls[2].Header.Get("X-Shopper-Token") != sfToken {
		t.Errorf("token headers: %q %q", s.calls[0].Header.Get("X-Shopper-Token"), s.calls[2].Header.Get("X-Shopper-Token"))
	}
	for _, c := range s.calls {
		if strings.Contains(c.URI, sfToken) {
			t.Errorf("token in URL %s", c.URI)
		}
	}
}

// One contact per sign-in: a nil contact is refused before any request; an email works.
func TestStorefrontContactIsExactlyOne(t *testing.T) {
	s := newStub(t, 200, ok(obj{}), nil)
	sf := s.client(t, "").Storefront
	if _, err := sf.Shoppers.SendCode(sfStore, waysdrop.StorefrontLoginCodeRequest{}); err == nil {
		t.Error("a request without a contact was accepted")
	}
	if len(s.calls) != 0 {
		t.Fatalf("%d requests were sent", len(s.calls))
	}
	if _, err := sf.Shoppers.SendCode(sfStore, waysdrop.StorefrontLoginCodeRequest{Contact: waysdrop.StorefrontEmail("shopper@example.com")}); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(parseBody(t, s.calls[0].Body)); got != "map[email:shopper@example.com]" {
		t.Errorf("body = %s", got)
	}
}

// 8. A required token that is missing or empty fails with zero requests.
func TestStorefrontRoutesThatNeedAShopperRejectWithoutATokenBeforeAnyRequest(t *testing.T) {
	s := newStub(t, 200, ok(obj{}), nil)
	sf := s.client(t, "").Storefront
	if _, err := sf.Shoppers.Me(sfStore, nil, waysdrop.StorefrontCallOptions{}); err == nil {
		t.Error("me accepted no token")
	}
	if _, err := sf.Orders.Create(sfStore, waysdrop.StorefrontCreateOrderRequest{}, waysdrop.StorefrontCallOptions{IdempotencyKey: "k1"}); err == nil {
		t.Error("create accepted no token")
	}
	if _, err := sf.Returns.Get(sfStore, sfOrder, waysdrop.StorefrontCallOptions{}); err == nil {
		t.Error("returns.get accepted no token")
	}
	_, err := sf.Returns.Quote(sfStore, sfOrder, waysdrop.StorefrontReturnQuoteRequest{}, waysdrop.StorefrontCallOptions{})
	if err == nil || !strings.Contains(err.Error(), "shopperToken is required: sign the shopper in first") {
		t.Errorf("returns.quote err = %v", err)
	}
	if len(s.calls) != 0 {
		t.Fatalf("%d requests were sent", len(s.calls))
	}
}

// Price offers: paths, headers and bodies; nothing is sent without a token or a key.
func TestStorefrontPriceOffers(t *testing.T) {
	s := newStub(t, 200, ok(obj{"id": "o1", "canOrder": true}), nil)
	po := s.client(t, "").Storefront.PriceOffers
	read := waysdrop.StorefrontCallOptions{ShopperToken: sfToken}
	write := waysdrop.StorefrontCallOptions{ShopperToken: sfToken, IdempotencyKey: "offer-1"}
	item := waysdrop.BagItemVariant("v1", 2).AtPriceOffer("never-sent")
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(po.Bounds(sfStore, item, read))
	must(po.List(sfStore, &waysdrop.StorefrontPageParams{Limit: 5}, read))
	must(po.Get(sfStore, "o1", read))
	must(po.Make(sfStore, item, "900000", write))
	must(po.Accept(sfStore, "o1", write))
	must(po.Counter(sfStore, "o1", "950000", write))
	must(po.Decline(sfStore, "o1", waysdrop.StorefrontDeclinePriceOfferRequest{}, write))
	must(po.Withdraw(sfStore, "o1", write))
	at := "/api/stores/" + sfStore + "/price-offers"
	wantURIs(t, s, "GET "+at+"/bounds?quantity=2&variantId=v1", "GET "+at+"?limit=5", "GET "+at+"/o1",
		"POST "+at, "POST "+at+"/o1/accept", "POST "+at+"/o1/counter", "POST "+at+"/o1/decline", "POST "+at+"/o1/withdraw")
	bodies := []string{"", "", "", `{"variantId":"v1","quantity":2,"unitPriceMinor":"900000"}`, "", `{"unitPriceMinor":"950000"}`, "{}", ""}
	for i, c := range s.calls {
		key := ""
		if i >= 3 {
			key = "offer-1"
		}
		if c.Header.Get("X-Shopper-Token") != sfToken || c.Header.Get("Idempotency-Key") != key {
			t.Errorf("%s: headers %v", c.URI, c.Header)
		}
		if string(c.Body) != bodies[i] {
			t.Errorf("%s: body %s", c.URI, c.Body)
		}
	}
	if raw, _ := json.Marshal(waysdrop.BagItemProduct("p1", 1).AtPriceOffer("o1")); string(raw) != `{"productId":"p1","quantity":1,"priceOfferId":"o1"}` {
		t.Errorf("bag item %s", raw)
	}

	none := newStub(t, 200, ok(obj{}), nil)
	po = none.client(t, "").Storefront.PriceOffers
	if _, err := po.Get(sfStore, "o1", waysdrop.StorefrontCallOptions{}); err == nil {
		t.Error("get accepted no token")
	}
	if _, err := po.Accept(sfStore, "o1", read); err == nil {
		t.Error("accept accepted no key")
	}
	if _, err := po.Make(sfStore, waysdrop.StorefrontBagItem{}, "1", write); err == nil {
		t.Error("make accepted no item")
	}
	if len(none.calls) != 0 {
		t.Fatalf("%d requests were sent", len(none.calls))
	}
}

// 9. orders.quote and orders.get send the header only when given.
func TestStorefrontQuoteAndOrderReadsTakeTheTokenOnlyWhenGiven(t *testing.T) {
	s := newStub(t, 200, ok(obj{}), nil)
	sf := s.client(t, "").Storefront
	bag := waysdrop.StorefrontQuoteRequest{
		Items:    []waysdrop.StorefrontBagItem{waysdrop.BagItemVariant("v1", 2)},
		Delivery: waysdrop.StorefrontPickup{},
	}
	for _, opts := range []waysdrop.StorefrontCallOptions{{}, {ShopperToken: sfToken}} {
		if _, err := sf.Orders.Quote(sfStore, bag, opts); err != nil {
			t.Fatal(err)
		}
	}
	for _, opts := range []waysdrop.StorefrontCallOptions{{}, {ShopperToken: sfToken}} {
		if _, err := sf.Orders.Get(sfStore, sfOrder, opts); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, c := range s.calls {
		got = append(got, c.Header.Get("X-Shopper-Token"))
	}
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", []string{"", sfToken, "", sfToken}) {
		t.Errorf("token headers = %q", got)
	}
	if s.calls[0].URI != "/api/stores/"+sfStore+"/quote" || s.calls[2].URI != "/api/stores/"+sfStore+"/orders/"+sfOrder {
		t.Errorf("paths = %q", s.uris())
	}
	if got := fmt.Sprint(parseBody(t, s.calls[0].Body)); got != "map[delivery:map[method:PICKUP] items:[map[quantity:2 variantId:v1]]]" {
		t.Errorf("body = %s", got)
	}
}

// 10. orders.create sends both headers and the body as given.
func TestStorefrontOrdersCreateSendsBothHeadersAndTheBody(t *testing.T) {
	placed := obj{
		"orders": []any{}, "total": money("2650000"), "dueNow": money("2650000"), "dueOnDelivery": money("0"),
		"paymentUrl": "https://pay.example/checkout/abc", "cancelUrlUsed": true, "payBefore": "2026-12-21T10:30:00.000Z",
	}
	s := newStub(t, 201, ok(placed), nil)
	lat, lon := 6.4474, 3.3903
	out, err := s.client(t, "").Storefront.Orders.Create(sfStore, waysdrop.StorefrontCreateOrderRequest{
		Items: []waysdrop.StorefrontBagItem{waysdrop.BagItemVariant("v1", 1).WithProductID("p1")},
		Delivery: waysdrop.StorefrontDeliveryNow{
			Address: &waysdrop.StorefrontAddressInput{Address: "1 Example Road", Lat: &lat, Lon: &lon},
			Speed:   waysdrop.StorefrontImmediateStandard,
		},
		ExpectedTotalMinor: "2650000",
		Currency:           "NGN",
		ReturnURL:          "https://shop.example/thanks",
		CancelURL:          "https://shop.example/bag",
	}, waysdrop.StorefrontCallOptions{ShopperToken: sfToken, IdempotencyKey: "checkout-7f3a"})
	if err != nil {
		t.Fatal(err)
	}
	if out.PaymentURL == nil || *out.PaymentURL != "https://pay.example/checkout/abc" || out.CancelURLUsed == nil || !*out.CancelURLUsed || out.Total.AmountMinor != "2650000" {
		t.Fatalf("out = %+v", out)
	}
	wantURIs(t, s, "POST /api/stores/"+sfStore+"/orders")
	c := s.calls[0]
	if c.Header.Get("X-Shopper-Token") != sfToken || c.Header.Get("Idempotency-Key") != "checkout-7f3a" {
		t.Errorf("headers: %q %q", c.Header.Get("X-Shopper-Token"), c.Header.Get("Idempotency-Key"))
	}
	want := `map[cancelUrl:https://shop.example/bag currency:NGN delivery:map[address:map[address:1 Example Road lat:6.4474 lon:3.3903] method:DELIVERY speed:STANDARD] expectedTotalMinor:2650000 items:[map[productId:p1 quantity:1 variantId:v1]] returnUrl:https://shop.example/thanks]`
	if got := fmt.Sprint(parseBody(t, c.Body)); got != want {
		t.Errorf("body = %s", got)
	}
}

// The three delivery shapes and the bag item rule write only what is valid.
func TestStorefrontDeliveryShapesAndBagItems(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"now, no speed", waysdrop.StorefrontDeliveryNow{Notes: "Ring twice"}, `{"method":"DELIVERY","notes":"Ring twice"}`},
		{"scheduled", waysdrop.StorefrontScheduledDelivery{Date: "2026-12-24", Slot: "10:00 - 12:00"}, `{"method":"DELIVERY","speed":"SCHEDULED","date":"2026-12-24","slot":"10:00 - 12:00"}`},
		{"pickup", waysdrop.StorefrontPickup{BranchID: sfBranch, Notes: "After 5"}, `{"method":"PICKUP","branchId":"` + sfBranch + `","notes":"After 5"}`},
		{"product alone", waysdrop.BagItemProduct("p1", 3), `{"productId":"p1","quantity":3}`},
		{"variant with options", waysdrop.BagItemVariant("v1", 1).WithOptions(waysdrop.StorefrontBagItemOption{OptionID: "o1", ItemIDs: []string{"i1"}}), `{"variantId":"v1","quantity":1,"options":[{"optionId":"o1","itemIds":["i1"]}]}`},
		{"product ignores a variant's product id", waysdrop.BagItemProduct("p1", 1).WithProductID("other"), `{"productId":"p1","quantity":1}`},
	}
	for _, tc := range cases {
		b, err := json.Marshal(tc.v)
		if err != nil || string(b) != tc.want {
			t.Errorf("%s: %s, %v; want %s", tc.name, b, err, tc.want)
		}
	}
	for name, v := range map[string]any{
		"scheduled without a slot": waysdrop.StorefrontScheduledDelivery{Date: "2026-12-24"},
		"empty bag item":           waysdrop.StorefrontBagItem{},
	} {
		if _, err := json.Marshal(v); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// 11. Returns: the three paths and headers.
func TestStorefrontReturnsPathsAndHeaders(t *testing.T) {
	s := newStub(t, 200, ok(obj{}), nil)
	sf := s.client(t, "").Storefront
	if _, err := sf.Returns.Get(sfStore, sfOrder, waysdrop.StorefrontCallOptions{ShopperToken: sfToken}); err != nil {
		t.Fatal(err)
	}
	if _, err := sf.Returns.Quote(sfStore, sfOrder, waysdrop.StorefrontReturnQuoteRequest{
		Items:  []waysdrop.StorefrontReturnQuoteItem{{OrderItemID: "i1", Quantity: 1}},
		Reason: waysdrop.ReturnReasonDamaged,
	}, waysdrop.StorefrontCallOptions{ShopperToken: sfToken}); err != nil {
		t.Fatal(err)
	}
	if _, err := sf.Returns.Book(sfStore, sfOrder, waysdrop.StorefrontReturnBookRequest{QuoteID: "q1", Reason: waysdrop.ReturnReasonDamaged},
		waysdrop.StorefrontCallOptions{ShopperToken: sfToken, IdempotencyKey: "return-q1"}); err != nil {
		t.Fatal(err)
	}
	wantURIs(t, s,
		"GET /api/stores/"+sfStore+"/orders/"+sfOrder+"/return",
		"POST /api/stores/"+sfStore+"/orders/"+sfOrder+"/return/quote",
		"POST /api/stores/"+sfStore+"/orders/"+sfOrder+"/return",
	)
	if s.calls[2].Header.Get("Idempotency-Key") != "return-q1" || s.calls[0].Header.Get("Idempotency-Key") != "" {
		t.Errorf("keys: %q %q", s.calls[0].Header.Get("Idempotency-Key"), s.calls[2].Header.Get("Idempotency-Key"))
	}
	for _, c := range s.calls {
		if c.Header.Get("X-Shopper-Token") != sfToken {
			t.Errorf("token on %s = %q", c.URI, c.Header.Get("X-Shopper-Token"))
		}
	}
}

// 12. Errors: details.code with extras, and Retry-After.
func TestStorefrontErrorsCarryTheCodeExtrasAndRetryAfter(t *testing.T) {
	path := "/api/stores/" + sfStore + "/orders"
	e := apiError(409, "The total changed.", obj{"code": "TOTAL_CHANGED", "total": money("2700000")})
	e["path"] = path
	s := newStub(t, 409, e, nil)
	_, err := s.client(t, "").Storefront.Orders.Create(sfStore, waysdrop.StorefrontCreateOrderRequest{}, waysdrop.StorefrontCallOptions{ShopperToken: sfToken, IdempotencyKey: "k"})
	var apiErr *waysdrop.Error
	if !errors.As(err, &apiErr) || !waysdrop.IsCode(err, "TOTAL_CHANGED") || apiErr.StatusCode != 409 || apiErr.Path != path {
		t.Fatalf("err = %v", err)
	}
	total, _ := apiErr.Details["total"].(map[string]any)
	if total["amountMinor"] != "2700000" || total["currency"] != "NGN" {
		t.Errorf("details.total = %v", apiErr.Details["total"])
	}

	limited := newStub(t, 429, apiError(429, "Too many codes.", obj{"code": "LOGIN_RATE_LIMITED"}), map[string]string{"Retry-After": "60"})
	_, err = limited.client(t, "").Storefront.Shoppers.SendCode(sfStore, waysdrop.StorefrontLoginCodeRequest{Contact: waysdrop.StorefrontEmail("shopper@example.com")})
	if !errors.As(err, &apiErr) || apiErr.Code() != "LOGIN_RATE_LIMITED" || apiErr.RetryAfter != 60*time.Second {
		t.Fatalf("err = %v, retry after %v", err, apiErr.RetryAfter)
	}
}

// 13. StorefrontErrorStatus agrees with MultiStopErrorStatus on shared codes,
// except PRICING_UNAVAILABLE.
func TestStorefrontErrorStatusAgreesWithMultiStop(t *testing.T) {
	if len(waysdrop.StorefrontErrorStatus) != 71 {
		t.Errorf("%d entries", len(waysdrop.StorefrontErrorStatus))
	}
	for code, status := range waysdrop.StorefrontErrorStatus {
		if status < 400 || status >= 600 {
			t.Errorf("%s: status %d", code, status)
		}
		if shared, ok := waysdrop.MultiStopErrorStatus[code]; ok && shared != status && code != "PRICING_UNAVAILABLE" {
			t.Errorf("%s: storefront %d, multi-stop %d", code, status, shared)
		}
	}
	for code, want := range map[string]int{"SHOPPER_TOKEN_INVALID": 401, "STORE_NOT_TRADING": 403, "PAYMENT_START_FAILED": 503, "INSUFFICIENT_STOCK": 409} {
		if waysdrop.StorefrontErrorStatus[code] != want {
			t.Errorf("%s = %d, want %d", code, waysdrop.StorefrontErrorStatus[code], want)
		}
	}
}

// 14. Webhooks: the six fixtures parse into the typed event; the type check accepts each and refuses the rest.
func TestStorefrontWebhookFixturesParseAndTypeCheck(t *testing.T) {
	types := []waysdrop.StorefrontWebhookEventType{"product.updated", "product.deleted", "inventory.updated", "offer.updated", "store.updated", "price_offer.updated"}
	if got := waysdrop.StorefrontWebhookEventTypes; len(got) != 6 || got[0] != types[0] || got[1] != types[1] || got[2] != types[2] || got[3] != types[3] || got[4] != types[4] || got[5] != types[5] {
		t.Fatalf("types = %v", got)
	}
	for _, typ := range types {
		raw, err := os.ReadFile(filepath.Join("tests", "fixtures", "webhooks", "v2", string(typ)+".json"))
		if err != nil {
			t.Fatal(err)
		}
		ev, err := waysdrop.ParseStorefrontWebhookEvent(raw)
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		if ev.Type != typ || ev.ID == "" || ev.Account.ID == "" || ev.Sequence == 0 || !ev.Livemode {
			t.Errorf("%s: envelope %+v", typ, ev)
		}
		set := 0
		for _, present := range []bool{ev.Data.Product != nil, ev.Data.Inventory != nil, ev.Data.Offer != nil, ev.Data.Store != nil, ev.Data.PriceOffer != nil} {
			if present {
				set++
			}
		}
		if set != 1 {
			t.Errorf("%s: %d objects set", typ, set)
		}
		if !waysdrop.IsStorefrontWebhookEvent(ev, "") || !waysdrop.IsStorefrontWebhookEvent(ev, typ) || !waysdrop.IsStorefrontWebhookEvent(raw, typ) {
			t.Errorf("%s: type check refused it", typ)
		}
		other := types[(indexOf(types, typ)+1)%len(types)]
		if waysdrop.IsStorefrontWebhookEvent(ev, other) {
			t.Errorf("%s: matched %s", typ, other)
		}
	}
	raw, _ := os.ReadFile(filepath.Join("tests", "fixtures", "webhooks", "v2", "inventory.updated.json"))
	inv, _ := waysdrop.ParseStorefrontWebhookEvent(raw)
	if o := inv.Data.Inventory; o == nil || o.ID != o.BranchID+":0193b2f4-0000-7000-8000-00000000e301" || o.Available == nil || *o.Available != 3 || o.StockState != waysdrop.StorefrontLowStock {
		t.Errorf("inventory = %+v", o)
	}
	del, _ := os.ReadFile(filepath.Join("tests", "fixtures", "webhooks", "v2", "product.deleted.json"))
	pd, _ := waysdrop.ParseStorefrontWebhookEvent(del)
	if pd.Data.Product == nil || pd.Data.Product.Status != waysdrop.StorefrontProductDeleted {
		t.Errorf("product.deleted = %+v", pd.Data.Product)
	}

	if waysdrop.IsStorefrontWebhookEvent(map[string]any{"type": "order.created"}, "") ||
		waysdrop.IsStorefrontWebhookEvent([]byte(`{"type":"order.created"}`), "") ||
		waysdrop.IsStorefrontWebhookEvent(nil, "") ||
		waysdrop.IsStorefrontWebhookEvent("store.updated", "") ||
		waysdrop.IsStorefrontWebhookEvent((*waysdrop.StorefrontWebhookEvent)(nil), "") {
		t.Error("a non-storefront event was accepted")
	}
	if _, err := waysdrop.ParseStorefrontWebhookEvent([]byte(`{"type":"order.created","data":{"object":{}}}`)); err == nil {
		t.Error("order.created parsed as a storefront event")
	}
}

func indexOf(types []waysdrop.StorefrontWebhookEventType, t waysdrop.StorefrontWebhookEventType) int {
	for i, x := range types {
		if x == t {
			return i
		}
	}
	return -1
}
