package waysdrop

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var apiKeyPattern = regexp.MustCompile(`^wsp_(live|staging)_[a-f0-9]{64}$`)

type Error struct {
	StatusCode int
	Message    string
	Details    map[string]any
	Quota      map[string]any
	Path       string
}

func (e *Error) Error() string {
	return fmt.Sprintf("waysdrop: %s (status %d)", e.Message, e.StatusCode)
}

type Client struct {
	apiKey          string
	baseURL         string
	httpClient      *http.Client
	displayCurrency string
	correlationID   string
}

type Options struct {
	APIKey          string
	BaseURL         string
	Timeout         time.Duration
	DisplayCurrency string
	CorrelationID   string
	HTTPClient      *http.Client
}

func NewClient(opts Options) (*Client, error) {
	if err := ValidateAPIKey(opts.APIKey); err != nil {
		return nil, err
	}
	base := opts.BaseURL
	if base == "" {
		base = InferBaseURL(opts.APIKey)
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: timeout}
	}
	return &Client{
		apiKey:          opts.APIKey,
		baseURL:         strings.TrimRight(base, "/"),
		httpClient:      hc,
		displayCurrency: opts.DisplayCurrency,
		correlationID:   opts.CorrelationID,
	}, nil
}

func ValidateAPIKey(apiKey string) error {
	if !apiKeyPattern.MatchString(apiKey) {
		return errors.New("invalid API key format: expected wsp_live_… or wsp_staging_… with 64 hex chars")
	}
	return nil
}

func InferBaseURL(apiKey string) string {
	if strings.HasPrefix(apiKey, "wsp_staging_") {
		return "https://staging-api.waysdrop.com"
	}
	if strings.HasPrefix(apiKey, "wsp_live_") {
		return "https://api.waysdrop.com"
	}
	return "https://staging-api.waysdrop.com"
}

func (c *Client) ListCountries(search string, limit int) (any, error) {
	return c.get("/api/countries", map[string]string{"search": search, "limit": itoa(limit)})
}

func (c *Client) ListStates(search string, limit int) (any, error) {
	return c.get("/api/states", map[string]string{"search": search, "limit": itoa(limit)})
}

func (c *Client) ListCities(search string, limit int) (any, error) {
	return c.get("/api/cities", map[string]string{"search": search, "limit": itoa(limit)})
}

func (c *Client) GetRoute(origin, destination map[string]any) (any, error) {
	return c.post("/api/route", map[string]any{"origin": origin, "destination": destination}, "")
}

func (c *Client) ListFleetTypes() (any, error) {
	return c.get("/api/fleet-types", nil)
}

func (c *Client) GetPricing(body map[string]any, currency string) (any, error) {
	return c.post("/api/pricing", withCurrency(body, currency, c.displayCurrency), currency)
}

func (c *Client) CreateDeliveryRequest(body map[string]any, currency string) (any, error) {
	return c.post("/api/request", withCurrency(body, currency, c.displayCurrency), currency)
}

func (c *Client) CancelDeliveryRequest(deliveryID string) (any, error) {
	return c.post("/api/request/"+deliveryID+"/cancel", map[string]any{}, "")
}

func (c *Client) CreateOrUpdatePackage(body map[string]any, currency string) (any, error) {
	return c.post("/api/package", withCurrency(body, currency, c.displayCurrency), currency)
}

func (c *Client) DeletePackage(packageID string) error {
	_, err := c.request("DELETE", "/api/package/"+packageID, nil, "", nil)
	return err
}

func (c *Client) ListPackages(currency string) (any, error) {
	return c.get("/api/packages", map[string]string{"currency": pickCurrency(currency, c.displayCurrency)})
}

func (c *Client) GetWallet(currency string) (any, error) {
	return c.get("/api/wallet", map[string]string{"currency": pickCurrency(currency, c.displayCurrency)})
}

func (c *Client) CreatePaymentCheckout(body map[string]any, currency string) (any, error) {
	return c.post("/api/payments/checkout", withCurrency(body, currency, c.displayCurrency), currency)
}

func (c *Client) GetAccount() (any, error) {
	return c.get("/api/account", nil)
}

func (c *Client) GetExchangeRate(from, to string) (any, error) {
	return c.get("/api/exchange-rate", map[string]string{"from": from, "to": to})
}

func (c *Client) ConvertCurrency(amount float64, from, to string) (any, error) {
	return c.get("/api/convert", map[string]string{
		"amount": fmt.Sprintf("%v", amount),
		"from":   from,
		"to":     to,
	})
}

func (c *Client) ListDeliveries(params map[string]string) (any, error) {
	return c.get("/api/deliveries", params)
}

func (c *Client) GetDelivery(deliveryID, currency string) (any, error) {
	return c.get("/api/deliveries/"+deliveryID, map[string]string{"currency": pickCurrency(currency, c.displayCurrency)})
}

func (c *Client) get(path string, query map[string]string) (any, error) {
	return c.request("GET", path, nil, "", query)
}

func (c *Client) post(path string, body map[string]any, currency string) (any, error) {
	q := map[string]string{}
	if cur := pickCurrency(currency, c.displayCurrency); cur != "" {
		q["currency"] = cur
	}
	return c.request("POST", path, body, currency, q)
}

func (c *Client) request(method, path string, body map[string]any, currency string, query map[string]string) (any, error) {
	u, _ := url.Parse(c.baseURL + path)
	if len(query) > 0 {
		q := u.Query()
		for k, v := range query {
			if v != "" {
				q.Set(k, v)
			}
		}
		u.RawQuery = q.Encode()
	}

	var reqBody io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, u.String(), reqBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("api-key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.correlationID != "" {
		req.Header.Set("X-Correlation-Id", c.correlationID)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}

	raw, _ := io.ReadAll(resp.Body)
	var parsed map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &parsed)
	}

	if resp.StatusCode >= 400 {
		msg, _ := parsed["message"].(string)
		if msg == "" {
			msg = resp.Status
		}
		statusCode := resp.StatusCode
		if sc, ok := parsed["statusCode"].(float64); ok {
			statusCode = int(sc)
		}
		details, _ := parsed["details"].(map[string]any)
		quota, _ := parsed["quota"].(map[string]any)
		pathVal, _ := parsed["path"].(string)
		return nil, &Error{StatusCode: statusCode, Message: msg, Details: details, Quota: quota, Path: pathVal}
	}

	if success, ok := parsed["success"].(bool); ok && success {
		return parsed["data"], nil
	}
	var out any
	_ = json.Unmarshal(raw, &out)
	return out, nil
}

func VerifySignature(rawBody []byte, signatureHeader, apiKey string) bool {
	if signatureHeader == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(apiKey))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signatureHeader))
}

func ParseWebhook(rawBody []byte) (event string, data map[string]any, err error) {
	var payload struct {
		Event string         `json:"event"`
		Data  map[string]any `json:"data"`
	}
	if err = json.Unmarshal(rawBody, &payload); err != nil {
		return "", nil, err
	}
	if payload.Event == "" || payload.Data == nil {
		return "", nil, errors.New("invalid webhook payload: expected { event, data }")
	}
	return payload.Event, payload.Data, nil
}

func withCurrency(body map[string]any, currency, defaultCurrency string) map[string]any {
	cur := pickCurrency(currency, defaultCurrency)
	if cur == "" {
		return body
	}
	if _, ok := body["currency"]; ok {
		return body
	}
	out := make(map[string]any, len(body)+1)
	for k, v := range body {
		out[k] = v
	}
	out["currency"] = cur
	return out
}

func pickCurrency(currency, defaultCurrency string) string {
	if currency != "" {
		return currency
	}
	return defaultCurrency
}

func itoa(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d", n)
}
