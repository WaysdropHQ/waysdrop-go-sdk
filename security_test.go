package waysdrop_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	waysdrop "github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

var merchantKey = "wsp_staging_" + strings.Repeat("ab12", 16)

func merchantClient(t *testing.T, options waysdrop.Options) *waysdrop.Client {
	t.Helper()
	options.APIKey = merchantKey
	client, err := waysdrop.NewClient(options)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func answering(t *testing.T, status int, body string, headers ...string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestTheMerchantClientFollowsNoRedirect(t *testing.T) {
	followed := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		followed++
		_, _ = io.WriteString(w, `{"success":true,"data":{}}`)
	}))
	defer other.Close()
	for _, status := range []int{301, 302, 307, 308} {
		server := answering(t, status, "", "Location", other.URL+"/x?token=PRIVATE")
		mine := &http.Client{}
		client := merchantClient(t, waysdrop.Options{BaseURL: server.URL, HTTPClient: mine})
		_, getErr := client.GetAccount()
		for _, err := range []error{getErr, client.DeletePackage("pkg")} {
			var failed *waysdrop.Error
			if !errors.As(err, &failed) || failed.StatusCode != status || !strings.Contains(failed.Message, "redirect") || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal(status, err)
			}
		}
		if mine.CheckRedirect != nil || mine.Timeout != 0 {
			t.Fatal("the caller's client was changed")
		}
	}
	if followed != 0 {
		t.Fatal("followed")
	}
}

func TestAnAnswerThatIsNotJSONIsTheSDKsError(t *testing.T) {
	for _, status := range []int{200, 201, 400, 500, 502, 503} {
		client := merchantClient(t, waysdrop.Options{BaseURL: answering(t, status, "<html>SECRET PAGE</html>").URL})
		_, getErr := client.GetAccount()
		for _, err := range []error{getErr, client.DeletePackage("pkg")} {
			var failed *waysdrop.Error
			if !errors.As(err, &failed) || failed.StatusCode != status || !strings.Contains(failed.Message, fmt.Sprint(status)) || strings.Contains(fmt.Sprintf("%+v %v", failed, err), "SECRET") {
				t.Fatal(status, err)
			}
		}
	}
}

func TestTheMerchantKeyIsNeverShown(t *testing.T) {
	options := waysdrop.Options{APIKey: merchantKey, BaseURL: "https://x.example.com", HTTPClient: &http.Client{}}
	client := merchantClient(t, options)
	type holder struct {
		C  *waysdrop.Client
		c  waysdrop.Client
		O  waysdrop.Options
		SF *waysdrop.StorefrontAPI
	}
	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("x", "client", client, "options", options)
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("x", "client", client, "options", waysdrop.Options{APIKey: merchantKey})
	text := logged.String()
	for _, thing := range []any{client, *client, options, &options, holder{client, *client, options, client.Storefront}, client.Storefront, client.Storefront.Catalogue, client.Storefront.PriceOffers} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			text += fmt.Sprintf(verb, thing)
		}
		encoded, _ := json.Marshal(thing)
		text += string(encoded)
	}
	for _, shape := range []string{merchantKey, merchantKey[12:], fmt.Sprintf("%x", merchantKey)} {
		if strings.Contains(text, shape) {
			t.Fatal("the key is shown")
		}
	}
}

func TestEveryCallHasATimeLimit(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	// A client of your own without a limit gets the SDK's.
	client := merchantClient(t, waysdrop.Options{BaseURL: server.URL, Timeout: 50 * time.Millisecond, HTTPClient: &http.Client{}})
	start := time.Now()
	if _, err := client.GetAccount(); err == nil || time.Since(start) > 5*time.Second {
		t.Fatal(err)
	}
	// And one that has a limit keeps it.
	client = merchantClient(t, waysdrop.Options{BaseURL: server.URL, HTTPClient: &http.Client{Timeout: 40 * time.Millisecond}})
	start = time.Now()
	if _, err := client.GetAccount(); err == nil || time.Since(start) > 5*time.Second {
		t.Fatal(err)
	}
}

func TestAShopperTokenWithASpaceIsRefusedWithoutSending(t *testing.T) {
	sent := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent++ }))
	defer server.Close()
	client := merchantClient(t, waysdrop.Options{BaseURL: server.URL})
	for _, token := range []string{"PRIVATE token", "PRIVATEtoken\n", "PRIVATE\ttoken", "PRIVATE\x00token", "PRIVATEtöken"} {
		options := waysdrop.StorefrontCallOptions{ShopperToken: token}
		_, order := client.Storefront.Orders.Get("store", "order", options)
		_, offer := client.Storefront.PriceOffers.Get("store", "offer", options)
		_, signOut := client.Storefront.Shoppers.SignOut("store", options)
		for _, err := range []error{order, offer, signOut} {
			if err == nil || !strings.Contains(err.Error(), "shopperToken") || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal(err)
			}
		}
	}
	if sent != 0 {
		t.Fatal("sent")
	}
}

// Every call of the merchant and storefront clients that puts an id in its path.
func callsWithIDs(c *waysdrop.Client) map[string]func(id string) error {
	sf := c.Storefront
	read := waysdrop.StorefrontCallOptions{ShopperToken: "token"}
	write := waysdrop.StorefrontCallOptions{ShopperToken: "token", IdempotencyKey: "key-1"}
	item := waysdrop.BagItemVariant("variant", 1)
	calls := map[string]func(string) error{
		"CancelDeliveryRequest":         func(id string) error { _, err := c.CancelDeliveryRequest(id); return err },
		"DeletePackage":                 c.DeletePackage,
		"GetDelivery":                   func(id string) error { _, err := c.GetDelivery(id, ""); return err },
		"ResendCollectionLink":          func(id string) error { _, err := c.ResendCollectionLink(id); return err },
		"GetPaymentByExternalReference": func(id string) error { _, err := c.GetPaymentByExternalReference(id); return err },
		"GetProduct product":            func(id string) error { _, err := sf.Catalogue.GetProduct("s", id, ""); return err },
		"Stock.List branch":             func(id string) error { _, err := sf.Stock.List("s", id, nil); return err },
		"Stock.Set branch":              func(id string) error { _, err := sf.Stock.Set("s", id, nil, write); return err },
		"Orders.Get order":              func(id string) error { _, err := sf.Orders.Get("s", id, read); return err },
		"Returns.Get order":             func(id string) error { _, err := sf.Returns.Get("s", id, read); return err },
		"Returns.Quote order": func(id string) error {
			_, err := sf.Returns.Quote("s", id, waysdrop.StorefrontReturnQuoteRequest{}, read)
			return err
		},
		"Returns.Book order": func(id string) error {
			_, err := sf.Returns.Book("s", id, waysdrop.StorefrontReturnBookRequest{}, write)
			return err
		},
		"PriceOffers.Get offer":      func(id string) error { _, err := sf.PriceOffers.Get("s", id, read); return err },
		"PriceOffers.Accept offer":   func(id string) error { _, err := sf.PriceOffers.Accept("s", id, write); return err },
		"PriceOffers.Counter offer":  func(id string) error { _, err := sf.PriceOffers.Counter("s", id, "100", write); return err },
		"PriceOffers.Withdraw offer": func(id string) error { _, err := sf.PriceOffers.Withdraw("s", id, write); return err },
		"PriceOffers.Decline offer": func(id string) error {
			_, err := sf.PriceOffers.Decline("s", id, waysdrop.StorefrontDeclinePriceOfferRequest{}, write)
			return err
		},
	}
	// The store's id, in every storefront call.
	for name, call := range map[string]func(string) error{
		"GetStore":     func(s string) error { _, err := sf.Catalogue.GetStore(s); return err },
		"ListBranches": func(s string) error { _, err := sf.Catalogue.ListBranches(s, nil); return err },
		"ListProducts": func(s string) error { _, err := sf.Catalogue.ListProducts(s, nil); return err },
		"GetProduct":   func(s string) error { _, err := sf.Catalogue.GetProduct(s, "p", ""); return err },
		"ListOffers":   func(s string) error { _, err := sf.Catalogue.ListOffers(s, nil); return err },
		"SyncProducts": func(s string) error {
			_, err := sf.Catalogue.SyncProducts(s, waysdrop.StorefrontProductSyncRequest{}, write)
			return err
		},
		"Stock.List": func(s string) error { _, err := sf.Stock.List(s, "b", nil); return err },
		"Stock.Set":  func(s string) error { _, err := sf.Stock.Set(s, "b", nil, write); return err },
		"Shoppers.SendCode": func(s string) error {
			_, err := sf.Shoppers.SendCode(s, waysdrop.StorefrontLoginCodeRequest{Contact: waysdrop.StorefrontEmail("a@example.com")})
			return err
		},
		"Shoppers.Verify": func(s string) error {
			_, err := sf.Shoppers.Verify(s, waysdrop.StorefrontVerifyRequest{Contact: waysdrop.StorefrontEmail("a@example.com")})
			return err
		},
		"Shoppers.Me":      func(s string) error { _, err := sf.Shoppers.Me(s, nil, read); return err },
		"Shoppers.SignOut": func(s string) error { _, err := sf.Shoppers.SignOut(s, read); return err },
		"Orders.List":      func(s string) error { _, err := sf.Orders.List(s, nil); return err },
		"Orders.Quote": func(s string) error {
			_, err := sf.Orders.Quote(s, waysdrop.StorefrontQuoteRequest{}, read)
			return err
		},
		"Orders.Create": func(s string) error {
			_, err := sf.Orders.Create(s, waysdrop.StorefrontCreateOrderRequest{}, write)
			return err
		},
		"Orders.Get":         func(s string) error { _, err := sf.Orders.Get(s, "o", read); return err },
		"Returns.Get":        func(s string) error { _, err := sf.Returns.Get(s, "o", read); return err },
		"PriceOffers.Bounds": func(s string) error { _, err := sf.PriceOffers.Bounds(s, item, read); return err },
		"PriceOffers.Make":   func(s string) error { _, err := sf.PriceOffers.Make(s, item, "100", write); return err },
		"PriceOffers.List":   func(s string) error { _, err := sf.PriceOffers.List(s, nil, read); return err },
	} {
		calls[name+" store"] = call
	}
	return calls
}

func TestAnIDCannotReachAnotherRoute(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"no"}`)
	}))
	defer server.Close()
	client := merchantClient(t, waysdrop.Options{BaseURL: server.URL})
	for name, call := range callsWithIDs(client) {
		for _, id := range []string{"", ".", ".."} {
			paths = nil
			if err := call(id); err == nil || !strings.Contains(err.Error(), "another route") || len(paths) != 0 {
				t.Errorf("%s %q: %v %v", name, id, err, paths)
			}
		}
		for id, escaped := range map[string]string{"../x": "..%2Fx", "a/b": "a%2Fb", "a?b#c": "a%3Fb%23c", "%2e%2e": "%252e%252e"} {
			paths = nil
			_ = call(id)
			if len(paths) != 1 || !strings.Contains(paths[0]+"/", "/"+escaped+"/") {
				t.Errorf("%s %q: %v", name, id, paths)
			}
		}
	}
}

func TestABadBaseURLIsAnErrorWhenTheClientIsMade(t *testing.T) {
	for _, base := range []string{
		"://x", "api.example.com", "https://", "ftp://x.example.com", "https://x.example.com:port",
		"https://x.example.com/%zz", "https://x.example.com/a b", "https://x.example.com?a=1", "https://x.example.com#",
		"https://user:PRIVATE@x.example.com:port",
	} {
		client, err := waysdrop.NewClient(waysdrop.Options{APIKey: merchantKey, BaseURL: base})
		if err == nil || client != nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Error(base, err)
		}
	}
	for _, base := range []string{"", "http://localhost:3000", "https://x.example.com/proxy/", "HTTPS://x.example.com"} {
		if _, err := waysdrop.NewClient(waysdrop.Options{APIKey: merchantKey, BaseURL: base}); err != nil {
			t.Error(base, err)
		}
	}
}

type countedBody struct{ read int }

func (c *countedBody) Read(p []byte) (int, error) {
	c.read += len(p)
	return len(p), nil
}

func TestTheMiddlewareReadsUpTo1MBAndHandsTheBodyOn(t *testing.T) {
	var got []byte
	calls := 0
	handler := waysdrop.VerifyMiddleware(merchantKey, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		calls++
		got, _ = io.ReadAll(r.Body)
	}))
	send := func(body io.Reader, signature string) int {
		request := httptest.NewRequest(http.MethodPost, "/webhooks", body)
		request.Header.Set("x-waysdrop-signature", signature)
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, request)
		return answer.Code
	}
	sign := func(body []byte) string {
		mac := hmac.New(sha256.New, []byte(merchantKey))
		mac.Write(body)
		return hex.EncodeToString(mac.Sum(nil))
	}
	for _, body := range [][]byte{[]byte(`{ "event": "x",  "data": {} }`), bytes.Repeat([]byte("a"), 1<<20)} {
		if code := send(bytes.NewReader(body), sign(body)); code != http.StatusOK || !bytes.Equal(got, body) {
			t.Fatal(code, len(got))
		}
	}
	tooBig := bytes.Repeat([]byte("a"), 1<<20+1)
	endless := &countedBody{}
	if code := send(bytes.NewReader(tooBig), sign(tooBig)); code != http.StatusRequestEntityTooLarge {
		t.Fatal(code)
	}
	if code := send(endless, "x"); code != http.StatusRequestEntityTooLarge || endless.read > 3<<20 {
		t.Fatal(code, endless.read)
	}
	if code := send(strings.NewReader("{}"), "wrong"); code != http.StatusUnauthorized || calls != 2 {
		t.Fatal(code, calls)
	}
}
