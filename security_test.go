package waysdrop_test

import (
	"bytes"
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
		for _, err := range []error{order, offer} {
			if err == nil || !strings.Contains(err.Error(), "shopperToken") || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal(err)
			}
		}
	}
	if sent != 0 {
		t.Fatal("sent")
	}
}
