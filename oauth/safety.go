package oauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// What keeps the client secret from leaving this package by accident.

const redacted = "[redacted]"

// secretValue holds the client secret inside a function, so that not even a
// dumper that reads private fields can show it.
type secretValue struct{ reveal func() string }

func newSecretValue(secret string) secretValue { return secretValue{func() string { return secret }} }

func (secretValue) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, redacted) }

// safeHTTPClient is a copy of the caller's client (or a new one) that follows
// no redirect, which would take the secret to another address, and that always
// has a time limit. The caller's client is not changed.
func safeHTTPClient(given *http.Client, limit time.Duration) *http.Client {
	var client http.Client
	if given != nil {
		client = *given
	}
	if client.Timeout == 0 {
		client.Timeout = limit
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}

// discoveryCache keeps the discovery document for calls that run at once. The
// lock is not held while it is fetched, so that one slow call holds up no other.
type discoveryCache struct {
	mu  sync.Mutex
	doc *DiscoveryDocument
}

func (d *discoveryCache) get() *DiscoveryDocument {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.doc
}

// keep stores the first document that arrives, and gives the stored one.
func (d *discoveryCache) keep(doc *DiscoveryDocument) *DiscoveryDocument {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.doc == nil {
		d.doc = doc
	}
	return d.doc
}

// checkIssuer refuses an address that would make every call fail, or go
// somewhere else. The address is not repeated: it may hold a password.
func checkIssuer(issuer string) error {
	u, err := url.Parse(issuer)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(issuer, "?#") {
		return errors.New("waysdrop: Issuer must be a full address, such as https://api.waysdrop.com, without ? or #")
	}
	return nil
}

// isPlainSecret reports whether a token or secret is plain visible ASCII, as
// all that Waysdrop issues are. Check before sending: an HTTP library can put a
// header it cannot send in the text of its error.
func isPlainSecret(value string) bool {
	return !strings.ContainsFunc(value, func(r rune) bool { return r < '!' || r > '~' })
}

// hide is a secret as it is printed: never shown. An unset one still shows as empty.
func hide(value string) string {
	if value == "" {
		return ""
	}
	return redacted
}

// Format prints the answer without its tokens, whatever the verb. Its JSON
// keeps them, so that you can save them.
func (t TokenResponse) Format(f fmt.State, verb rune) {
	type tokenView TokenResponse
	view := tokenView(t)
	view.AccessToken, view.RefreshToken = hide(view.AccessToken), hide(view.RefreshToken)
	fmt.Fprintf(f, fmt.FormatString(f, verb), view)
}

// LogValue keeps the tokens out of log/slog, whose JSON handler does not use Format.
func (t TokenResponse) LogValue() slog.Value {
	return slog.StringValue(fmt.Sprintf("%+v", t))
}

// Format prints the pair without its verifier, whatever the verb. With the
// "plain" method the challenge is the verifier, so it is hidden too.
func (p PkcePair) Format(f fmt.State, verb rune) {
	type pkceView PkcePair
	view := pkceView(p)
	if view.CodeChallenge == view.CodeVerifier {
		view.CodeChallenge = hide(view.CodeChallenge)
	}
	view.CodeVerifier = hide(view.CodeVerifier)
	fmt.Fprintf(f, fmt.FormatString(f, verb), view)
}

// LogValue keeps the verifier out of log/slog.
func (p PkcePair) LogValue() slog.Value {
	return slog.StringValue(fmt.Sprintf("%+v", p))
}

// Format prints the client without its secret, whatever the verb.
func (c Client) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, "oauth.Client{clientID: "+c.clientID+", issuer: "+c.issuer+", clientSecret: "+redacted+"}")
}

// Format prints the options without the client secret, whatever the verb.
func (o ClientOptions) Format(f fmt.State, verb rune) {
	type optionsView ClientOptions
	view := optionsView(o)
	if view.ClientSecret != "" {
		view.ClientSecret = redacted
	}
	fmt.Fprintf(f, fmt.FormatString(f, verb), view)
}

// MarshalJSON writes the options without the client secret and without the HTTP client.
func (o ClientOptions) MarshalJSON() ([]byte, error) {
	secret := ""
	if o.ClientSecret != "" {
		secret = redacted
	}
	return json.Marshal(struct {
		ClientID     string
		ClientSecret string
		RedirectURI  string
		Issuer       string
		Timeout      time.Duration
	}{o.ClientID, secret, o.RedirectURI, o.Issuer, o.Timeout})
}
