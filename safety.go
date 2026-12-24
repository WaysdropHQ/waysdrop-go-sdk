package waysdrop

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// What keeps a key from leaving this package by accident: in a redirect, in a
// log line or in a header's error text.

const redacted = "[redacted]"

// secretKey holds the API key inside a function, so that not even a dumper
// that reads private fields can show it.
type secretKey struct{ reveal func() string }

func newSecretKey(key string) secretKey { return secretKey{func() string { return key }} }

func (secretKey) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, redacted) }

// safeHTTPClient is a copy of the caller's client (or a new one) that follows
// no redirect, which would take the key to another address, and that always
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

// Format prints the client's address and never its key, whatever the verb.
func (c Client) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, "waysdrop.Client{baseURL: "+c.baseURL+", apiKey: "+redacted+"}")
}

// Format prints the options without the key, whatever the verb.
func (o Options) Format(f fmt.State, verb rune) {
	type optionsView Options
	view := optionsView(o)
	if view.APIKey != "" {
		view.APIKey = redacted
	}
	fmt.Fprintf(f, fmt.FormatString(f, verb), view)
}

// MarshalJSON writes the options without the key and without the HTTP client.
func (o Options) MarshalJSON() ([]byte, error) {
	key := ""
	if o.APIKey != "" {
		key = redacted
	}
	return json.Marshal(struct {
		APIKey          string
		BaseURL         string
		Timeout         time.Duration
		DisplayCurrency string
		CorrelationID   string
	}{key, o.BaseURL, o.Timeout, o.DisplayCurrency, o.CorrelationID})
}

// isPlainSecret reports whether a token is plain visible ASCII, as all that
// Waysdrop issues are. Check before sending: an HTTP library can put a header
// it cannot send in the text of its error.
func isPlainSecret(value string) bool {
	return !strings.ContainsFunc(value, func(r rune) bool { return r < '!' || r > '~' })
}

// notOurs is the error for an answer that the Waysdrop API did not write: a
// redirect, or a body that is not JSON (a proxy's page). It repeats neither
// the body nor the address: we don't know who wrote them.
func notOurs(res *http.Response) *Error {
	message := fmt.Sprintf("The answer (status %d) is not from the Waysdrop API.", res.StatusCode)
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		message = fmt.Sprintf("The answer is a redirect (status %d). It is not followed, because your key would go along.", res.StatusCode)
	}
	return &Error{
		StatusCode: res.StatusCode,
		Message:    message,
		RetryAfter: parseRetryAfter(res.Header.Get("Retry-After")),
	}
}
