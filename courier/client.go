package courier

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	defaultTimeout = 30 * time.Second
	defaultRetries = 2
	mostRetries    = 10

	liveBaseURL    = "https://api.waysdrop.com"
	stagingBaseURL = "https://staging-api.waysdrop.com"

	redacted = "[redacted]"
)

// Options are the settings of a CourierClient. Only APIKey is required.
// Printing or serialising Options never shows the key.
type Options struct {
	// APIKey is the key from the courier website, under API. It decides
	// everything: wsc_test_... works with practice jobs, wsc_live_... with real
	// ones. Keep it on your server, in an environment variable or a secret store.
	APIKey string
	// BaseURL is another address for the API, for example a test server of
	// your own. It must be https, or http to this computer. Empty means
	// https://api.waysdrop.com.
	BaseURL string
	// Timeout is how long one try may take. Zero means 30 seconds.
	Timeout time.Duration
	// MaxRetries is how many times a call is sent again when that is safe, from
	// 0 to 10. Nil means 2; courier.Ptr(0) turns retries off.
	MaxRetries *int
	// HTTPClient is your own HTTP client, for example one that goes through a
	// proxy. The SDK works with a copy of it that follows no redirects; yours is
	// not changed.
	HTTPClient *http.Client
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
		APIKey     string
		BaseURL    string
		Timeout    time.Duration
		MaxRetries *int
	}{key, o.BaseURL, o.Timeout, o.MaxRetries})
}

// secret holds the key inside a function, so that not even a dumper that reads
// private fields can show it.
type secret struct{ reveal func() string }

func (secret) String() string               { return redacted }
func (secret) GoString() string             { return redacted }
func (secret) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, redacted) }
func (secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }

// CourierClient runs your courier company's Waysdrop jobs. Make one with
// NewCourierClient and use it for your whole program: it is safe to use from
// several goroutines. Printing it never shows the key.
type CourierClient struct {
	key        secret
	baseURL    string
	http       *http.Client
	timeout    time.Duration
	maxRetries int
	// random gives the random part of a wait, in [0, 1). Tests replace it.
	random func() float64
}

// Format prints the client's address and never its key, whatever the verb.
func (c CourierClient) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, c.String())
}

// String is the client without its key.
func (c CourierClient) String() string {
	return "courier.CourierClient{baseURL: " + c.baseURL + ", apiKey: " + redacted + "}"
}

var courierKey = regexp.MustCompile(`\Awsc_[A-Za-z0-9_]+\z`)

// checkKey refuses what is not a courier key, without repeating it.
func checkKey(key string) error {
	switch {
	case key == "":
		return errors.New("waysdrop/courier: APIKey is missing. Make a test key on the courier website, under API, and pass it in: courier.NewCourierClient(courier.Options{APIKey: os.Getenv(\"WAYSDROP_COURIER_KEY\")})")
	case strings.HasPrefix(key, "wsp_"):
		return errors.New("waysdrop/courier: this is a merchant key (wsp_). The courier API needs a courier key, which starts with wsc_. Make one on the courier website, under API")
	// Only its shape: Waysdrop says exactly what is wrong with the rest.
	case !courierKey.MatchString(key):
		return errors.New("waysdrop/courier: this is not a courier key. It starts with wsc_test_ or wsc_live_ and has no spaces or line breaks. Copy it again")
	}
	return nil
}

// checkBaseURL: the key goes to this address, so it must be encrypted on the way.
func checkBaseURL(text string) (string, error) {
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || u.Opaque != "" {
		return "", errors.New("waysdrop/courier: BaseURL must be a full address, such as https://api.example.com")
	}
	host := u.Hostname()
	thisComputer := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if u.Scheme != "https" && (u.Scheme != "http" || !thisComputer) {
		return "", errors.New("waysdrop/courier: BaseURL must start with https://")
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("waysdrop/courier: BaseURL must be only an address: no password, ? or #")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// noRedirect gives back the redirect itself: followed, it would carry the key
// to another address.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// NewCourierClient makes a client. It sends nothing. The error says what is
// wrong with a setting, and never repeats the key.
func NewCourierClient(options Options) (*CourierClient, error) {
	if err := checkKey(options.APIKey); err != nil {
		return nil, err
	}
	base := options.BaseURL
	if base == "" {
		base = liveBaseURL
		// Keys of our staging system start with wsc_staging_ and work only there.
		if strings.HasPrefix(options.APIKey, "wsc_staging_") {
			base = stagingBaseURL
		}
	}
	base, err := checkBaseURL(base)
	if err != nil {
		return nil, err
	}
	timeout := options.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	if timeout < 0 {
		return nil, errors.New("waysdrop/courier: Timeout must be above 0")
	}
	retries := defaultRetries
	if options.MaxRetries != nil {
		retries = *options.MaxRetries
	}
	if retries < 0 || retries > mostRetries {
		return nil, errors.New("waysdrop/courier: MaxRetries must be from 0 to 10")
	}
	var hc http.Client
	if options.HTTPClient != nil {
		hc = *options.HTTPClient
	}
	hc.CheckRedirect = noRedirect
	key := options.APIKey
	return &CourierClient{
		key:        secret{reveal: func() string { return key }},
		baseURL:    base,
		http:       &hc,
		timeout:    timeout,
		maxRetries: retries,
		random:     rand.Float64,
	}, nil
}
