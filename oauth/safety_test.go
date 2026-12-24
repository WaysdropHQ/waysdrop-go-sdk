package oauth_test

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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/oauth"
)

var (
	clientID     = "wdo_staging_" + strings.Repeat("a1", 16)
	clientSecret = "SECRET-" + strings.Repeat("9f", 24)
)

func client(t *testing.T, options oauth.ClientOptions) *oauth.Client {
	t.Helper()
	options.ClientID, options.ClientSecret, options.RedirectURI = clientID, clientSecret, "https://app.example.com/cb"
	c, err := oauth.NewClient(options)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func calls(c *oauth.Client) []error {
	_, discovery := c.GetDiscovery()
	_, exchange := c.ExchangeCode("code", "verifier")
	_, refresh := c.RefreshToken("refresh")
	_, userInfo := c.GetUserInfo("access")
	return []error{discovery, exchange, refresh, c.RevokeToken("token"), userInfo}
}

func TestOAuthFollowsNoRedirectAndTakesOnlyJSON(t *testing.T) {
	followed := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		followed++
		_, _ = io.WriteString(w, `{}`)
	}))
	defer other.Close()
	for _, status := range []int{200, 302, 307, 308, 500, 502} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", other.URL+"/x?token=PRIVATE")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, "<html>PRIVATE</html>")
		}))
		mine := &http.Client{}
		for i, err := range calls(client(t, oauth.ClientOptions{Issuer: server.URL, HTTPClient: mine})) {
			var failed *oauth.Error
			if !errors.As(err, &failed) || failed.StatusCode != status || !strings.Contains(failed.Message, fmt.Sprint(status)) || strings.Contains(fmt.Sprintf("%+v %v", failed, err), "PRIVATE") {
				t.Fatal(status, i, err)
			}
		}
		if mine.CheckRedirect != nil || mine.Timeout != 0 {
			t.Fatal("the caller's client was changed")
		}
		server.Close()
	}
	if followed != 0 {
		t.Fatal("followed")
	}
}

func TestEveryOAuthCallHasATimeLimit(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	start := time.Now()
	for _, err := range calls(client(t, oauth.ClientOptions{Issuer: server.URL, Timeout: 30 * time.Millisecond, HTTPClient: &http.Client{}})) {
		if err == nil {
			t.Fatal("no time limit")
		}
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal(time.Since(start))
	}
}

func TestAnAccessTokenWithASpaceIsRefusedWithoutSending(t *testing.T) {
	sent := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent++ }))
	defer server.Close()
	c := client(t, oauth.ClientOptions{Issuer: server.URL})
	for _, token := range []string{"PRIVATE token", "PRIVATEtoken\n", "PRIVATE\r\nX-Other: 1", "PRIVATEtöken"} {
		if _, err := c.GetUserInfo(token); err == nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal(err)
		}
	}
	if sent != 0 {
		t.Fatal("sent")
	}
	// The secret is checked when the client is made.
	_, err := oauth.NewClient(oauth.ClientOptions{ClientID: clientID, ClientSecret: "PRIVATE\n"})
	if err == nil || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatal(err)
	}
}

func TestTheClientSecretIsNeverShown(t *testing.T) {
	options := oauth.ClientOptions{ClientID: clientID, ClientSecret: clientSecret, HTTPClient: &http.Client{}}
	c := client(t, options)
	type holder struct {
		C *oauth.Client
		c oauth.Client
		O oauth.ClientOptions
	}
	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("x", "client", c, "options", options)
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("x", "client", c, "options", oauth.ClientOptions{ClientSecret: clientSecret})
	text := logged.String()
	for _, thing := range []any{c, *c, options, &options, holder{c, *c, options}} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			text += fmt.Sprintf(verb, thing)
		}
		encoded, _ := json.Marshal(thing)
		text += string(encoded)
	}
	for _, shape := range []string{clientSecret, clientSecret[7:], fmt.Sprintf("%x", clientSecret)} {
		if strings.Contains(text, shape) {
			t.Fatal("the secret is shown")
		}
	}
}

func TestDiscoveryIsSafeWhenCallsRunAtOnce(t *testing.T) {
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = io.WriteString(w, `{"issuer":"x","authorization_endpoint":"https://x.example.com/a"}`)
	}))
	defer server.Close()
	c := client(t, oauth.ClientOptions{Issuer: server.URL})
	docs := make([]*oauth.DiscoveryDocument, 20)
	var all sync.WaitGroup
	for i := range docs {
		all.Add(1)
		go func() {
			defer all.Done()
			doc, err := c.GetDiscovery()
			if err != nil {
				t.Error(err)
			}
			docs[i] = doc
		}()
	}
	all.Wait()
	for _, doc := range docs {
		if doc == nil || doc != docs[0] {
			t.Fatal("not the one kept document")
		}
	}
	before := asked.Load()
	if _, err := c.GetDiscovery(); err != nil || asked.Load() != before {
		t.Fatal("fetched again", err)
	}
}

func TestABadIssuerIsAnErrorWhenTheClientIsMade(t *testing.T) {
	for _, issuer := range []string{"://x", "api.example.com", "https://", "https://user:PRIVATE@x.example.com:port", "https://x.example.com?a=1"} {
		c, err := oauth.NewClient(oauth.ClientOptions{ClientID: clientID, Issuer: issuer})
		if err == nil || c != nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Error(issuer, err)
		}
	}
}
