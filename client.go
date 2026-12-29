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
	"strconv"
	"strings"
	"time"
)

var (
	secretKeyPattern = regexp.MustCompile(`^wsp_(live|staging)_[a-f0-9]{64}$`)
	publicKeyPattern = regexp.MustCompile(`^wsp_pub_(live|staging)_[a-f0-9]{64}$`)
)

type Error struct {
	StatusCode int
	Message    string
	Details    map[string]any
	Quota      map[string]any
	Path       string
	// RetryAfter is the Retry-After response header (429, 409
	// IDEMPOTENCY_REQUEST_IN_PROGRESS, 503 SERVICE_BUSY and MAINTENANCE) when it
	// is delta-seconds; 0 otherwise.
	RetryAfter time.Duration
	// FieldErrors is what is wrong with a VALIDATION_FAILED request, one entry
	// per problem. Empty on any other error, and when no
	// single field is to blame (a body that is not JSON): Message says what is.
	FieldErrors []FieldError
	// NextStep is details.nextStep: what to do now, for you and your team. Don't
	// show it to a shopper. "" when none was sent.
	NextStep string
	// CorrelationID is the id of this call. Log it, and send it to Waysdrop
	// support. "" when none was sent.
	CorrelationID string
}

func (e *Error) Error() string {
	return fmt.Sprintf("waysdrop: %s (status %d)", e.Message, e.StatusCode)
}

// Code is the API's machine-readable code from details.code (for example
// PACKAGE_SIZE_REMOVED), or "" when none was sent.
func (e *Error) Code() string {
	code, _ := e.Details["code"].(string)
	return code
}

// Field is details.field, the request field at fault (for example
// dropoffs[2].recipient.phone), or "" when none was sent.
func (e *Error) Field() string {
	field, _ := e.Details["field"].(string)
	return field
}

// Reason is details.reason, a finer machine reason (for example
// DROP_CODE_UNREACHABLE or COURIERS_DIFFER), or "" when none was sent.
func (e *Error) Reason() string {
	reason, _ := e.Details["reason"].(string)
	return reason
}

type Client struct {
	apiKey          secretKey
	baseURL         string
	httpClient      *http.Client
	displayCurrency string
	correlationID   string

	// Storefront is the Storefront API (/api/stores): sell your own stores on your own site.
	Storefront *StorefrontAPI
	// Webhooks sets up where Waysdrop sends events (/v2/webhooks). Secret key only.
	Webhooks *WebhooksAPI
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
	if err := checkBaseURL("BaseURL", strings.TrimRight(base, "/")); err != nil {
		return nil, err
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	c := &Client{
		apiKey:          newSecretKey(opts.APIKey),
		baseURL:         strings.TrimRight(base, "/"),
		httpClient:      safeHTTPClient(opts.HTTPClient, timeout),
		displayCurrency: opts.DisplayCurrency,
		correlationID:   opts.CorrelationID,
	}
	c.Storefront = newStorefrontAPI(c)
	c.Webhooks = &WebhooksAPI{c}
	return c, nil
}

func ValidateAPIKey(apiKey string) error {
	if !secretKeyPattern.MatchString(apiKey) && !publicKeyPattern.MatchString(apiKey) {
		return errors.New("invalid API key format: expected wsp_live_/wsp_staging_ or wsp_pub_live_/wsp_pub_staging_ with 64 hex chars")
	}
	return nil
}

func InferKeyType(apiKey string) (string, error) {
	if publicKeyPattern.MatchString(apiKey) {
		return "public", nil
	}
	if secretKeyPattern.MatchString(apiKey) {
		return "secret", nil
	}
	return "", errors.New("invalid API key format")
}

func InferBaseURL(apiKey string) string {
	if strings.Contains(apiKey, "_staging_") {
		return "https://staging-api.waysdrop.com"
	}
	if strings.Contains(apiKey, "_live_") {
		return "https://api.waysdrop.com"
	}
	return "https://staging-api.waysdrop.com"
}

func decodeValue[T any](raw any) (T, error) {
	var out T
	if raw == nil {
		return out, errors.New("empty response")
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, err
	}
	return out, nil
}

func (c *Client) ListCountries(search string, limit int) ([]CountryLocation, error) {
	raw, err := c.get("/api/countries", map[string]string{"search": search, "limit": itoa(limit)})
	if err != nil {
		return nil, err
	}
	return decodeValue[[]CountryLocation](raw)
}

func (c *Client) ListStates(search string, limit int) ([]StateLocation, error) {
	raw, err := c.get("/api/states", map[string]string{"search": search, "limit": itoa(limit)})
	if err != nil {
		return nil, err
	}
	return decodeValue[[]StateLocation](raw)
}

func (c *Client) ListCities(search string, limit int) ([]CityLocation, error) {
	raw, err := c.get("/api/cities", map[string]string{"search": search, "limit": itoa(limit)})
	if err != nil {
		return nil, err
	}
	return decodeValue[[]CityLocation](raw)
}

func (c *Client) GetRoute(origin, destination map[string]any) (RouteDataResponse, error) {
	raw, err := c.post("/api/route", map[string]any{"origin": origin, "destination": destination}, "")
	if err != nil {
		return RouteDataResponse{}, err
	}
	return decodeValue[RouteDataResponse](raw)
}

func (c *Client) ListFleetTypes() ([]FleetType, error) {
	raw, err := c.get("/api/fleet-types", nil)
	if err != nil {
		return nil, err
	}
	return decodeValue[[]FleetType](raw)
}

func (c *Client) GetPricing(body map[string]any, currency string) (PricingResponse, error) {
	raw, err := c.post("/api/pricing", withCurrency(body, currency, c.displayCurrency), currency)
	if err != nil {
		return PricingResponse{}, err
	}
	return decodeValue[PricingResponse](raw)
}

// CreateDeliveryRequest creates a delivery (POST /api/request). Every call
// creates one: use CreateDeliveryRequestWithOptions to make a retry safe.
func (c *Client) CreateDeliveryRequest(body map[string]any, currency string) (CreateDeliveryResponse, error) {
	return c.CreateDeliveryRequestWithOptions(body, CreateDeliveryRequestOptions{Currency: currency})
}

// CreateDeliveryRequestOptions are the per-call options of CreateDeliveryRequestWithOptions.
type CreateDeliveryRequestOptions struct {
	// IdempotencyKey makes a retry safe: ^[A-Za-z0-9_.:-]{1,255}$. Use a new
	// key for each delivery, and the same key with the same body on every retry
	// of it. You then get the first delivery back and are charged once. The same
	// key with another body is a 409 IDEMPOTENCY_KEY_REUSED: nothing is created
	// or charged. "" sends none, and every call creates a delivery.
	IdempotencyKey string
	// Currency is the display currency of the response; defaults to the client's.
	Currency string
}

// CreateDeliveryRequestWithOptions is CreateDeliveryRequest with an optional
// idempotency key: a repeat with the same key and body returns the first
// delivery and charges nothing again. The same key with another body is a 409
// IDEMPOTENCY_KEY_REUSED: nothing is created or charged. A malformed key fails
// before any request.
func (c *Client) CreateDeliveryRequestWithOptions(body map[string]any, opts CreateDeliveryRequestOptions) (CreateDeliveryResponse, error) {
	var headers map[string]string
	if opts.IdempotencyKey != "" {
		if !idempotencyKeyPattern.MatchString(opts.IdempotencyKey) {
			return CreateDeliveryResponse{}, errors.New("waysdrop: IdempotencyKey must match ^[A-Za-z0-9_.:-]{1,255}$")
		}
		headers = map[string]string{idempotencyHeader: opts.IdempotencyKey}
	}
	query := map[string]string{"currency": pickCurrency(opts.Currency, c.displayCurrency)}
	var reqBody any
	if b := withCurrency(body, opts.Currency, c.displayCurrency); b != nil {
		reqBody = b
	}
	raw, err := c.request("POST", "/api/request", reqBody, opts.Currency, query, headers)
	if err != nil {
		return CreateDeliveryResponse{}, err
	}
	return decodeValue[CreateDeliveryResponse](raw)
}

func (c *Client) CancelDeliveryRequest(deliveryID string) (CancelDeliveryResponse, error) {
	raw, err := c.post("/api/request/"+url.PathEscape(deliveryID)+"/cancel", map[string]any{}, "")
	if err != nil {
		return CancelDeliveryResponse{}, err
	}
	return decodeValue[CancelDeliveryResponse](raw)
}

// ResendCollectionLink sends the pickup contact a new link to confirm the
// courier's code (POST /api/deliveries/{deliveryId}/collection-link); the old
// link stops working. For your own deliveries, with a secret key. Each
// successful call is billed.
//
// At most 1 a minute and 5 a day per pickup: past that it is 429
// COLLECTION_LINK_LIMIT, and (*Error).RetryAfter is the wait.
// CollectionLinkErrorStatus lists the other codes.
func (c *Client) ResendCollectionLink(deliveryID string) (ResendCollectionLinkResponse, error) {
	raw, err := c.request("POST", "/api/deliveries/"+url.PathEscape(deliveryID)+"/collection-link", nil, "", nil, nil)
	if err != nil {
		return ResendCollectionLinkResponse{}, err
	}
	return decodeValue[ResendCollectionLinkResponse](raw)
}

func (c *Client) CreateOrUpdatePackage(body map[string]any, currency string) (DeliveryPackage, error) {
	raw, err := c.post("/api/package", withCurrency(body, currency, c.displayCurrency), currency)
	if err != nil {
		return DeliveryPackage{}, err
	}
	return decodeValue[DeliveryPackage](raw)
}

func (c *Client) DeletePackage(packageID string) error {
	_, err := c.request("DELETE", "/api/package/"+url.PathEscape(packageID), nil, "", nil, nil)
	return err
}

func (c *Client) ListPackages(currency string) ([]DeliveryPackage, error) {
	raw, err := c.get("/api/packages", map[string]string{"currency": pickCurrency(currency, c.displayCurrency)})
	if err != nil {
		return nil, err
	}
	return decodeValue[[]DeliveryPackage](raw)
}

func (c *Client) GetWallet(currency string) (MerchantWallet, error) {
	raw, err := c.get("/api/wallet", map[string]string{"currency": pickCurrency(currency, c.displayCurrency)})
	if err != nil {
		return MerchantWallet{}, err
	}
	return decodeValue[MerchantWallet](raw)
}

func (c *Client) CreatePaymentCheckout(body map[string]any, currency string) (PaymentCheckoutResponse, error) {
	raw, err := c.post("/api/payments/checkout", withCurrency(body, currency, c.displayCurrency), currency)
	if err != nil {
		return PaymentCheckoutResponse{}, err
	}
	return decodeValue[PaymentCheckoutResponse](raw)
}

func (c *Client) GetAccount() (AccountSummary, error) {
	raw, err := c.get("/api/account", nil)
	if err != nil {
		return AccountSummary{}, err
	}
	return decodeValue[AccountSummary](raw)
}

func (c *Client) GetExchangeRate(from, to string) (ExchangeRateResponse, error) {
	raw, err := c.get("/api/exchange-rate", map[string]string{"from": from, "to": to})
	if err != nil {
		return ExchangeRateResponse{}, err
	}
	return decodeValue[ExchangeRateResponse](raw)
}

// ConvertCurrency is an estimate to show people. Never use it to charge or to
// pay out.
func (c *Client) ConvertCurrency(amount float64, from, to string) (ConvertCurrencyResponse, error) {
	raw, err := c.get("/api/convert", map[string]string{
		"amount": strconv.FormatFloat(amount, 'f', -1, 64),
		"from":   from,
		"to":     to,
	})
	if err != nil {
		return ConvertCurrencyResponse{}, err
	}
	return decodeValue[ConvertCurrencyResponse](raw)
}

func (c *Client) ListDeliveries(params map[string]string) (ListDeliveriesResponse, error) {
	raw, err := c.get("/api/deliveries", params)
	if err != nil {
		return ListDeliveriesResponse{}, err
	}
	return decodeValue[ListDeliveriesResponse](raw)
}

func (c *Client) GetDelivery(deliveryID, currency string) (DeliveryDetail, error) {
	raw, err := c.get("/api/deliveries/"+url.PathEscape(deliveryID), map[string]string{"currency": pickCurrency(currency, c.displayCurrency)})
	if err != nil {
		return DeliveryDetail{}, err
	}
	return decodeValue[DeliveryDetail](raw)
}

func (c *Client) GetPaymentByExternalReference(externalReference string) (map[string]any, error) {
	path := "/api/payments/by-external-reference/" + url.PathEscape(externalReference)
	raw, err := c.get(path, nil)
	if err != nil {
		return nil, err
	}
	return decodeValue[map[string]any](raw)
}

func (c *Client) get(path string, query map[string]string) (any, error) {
	return c.request("GET", path, nil, "", query, nil)
}

func (c *Client) post(path string, body map[string]any, currency string) (any, error) {
	q := map[string]string{}
	if cur := pickCurrency(currency, c.displayCurrency); cur != "" {
		q["currency"] = cur
	}
	// A nil map must stay "no body", not become a typed-nil `any` that marshals to null.
	var reqBody any
	if body != nil {
		reqBody = body
	}
	return c.request("POST", path, reqBody, currency, q, nil)
}

// request sends one call. extraHeaders are set before api-key and Accept, so a
// caller can never override auth.
func (c *Client) request(method, path string, body any, currency string, query map[string]string, extraHeaders map[string]string) (any, error) {
	if err := checkPath(path); err != nil {
		return nil, err
	}
	u, err := url.Parse(c.baseURL + path)
	if err != nil {
		return nil, errors.New("waysdrop: the call's address cannot be read. Check BaseURL")
	}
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
	var contentType string
	switch b := body.(type) {
	case nil:
	case formBody:
		reqBody, contentType = bytes.NewReader(b.data), b.contentType
	default:
		data, err := json.Marshal(b)
		if err != nil {
			return nil, err
		}
		reqBody, contentType = bytes.NewReader(data), "application/json"
	}

	req, err := http.NewRequest(method, u.String(), reqBody)
	if err != nil {
		return nil, err
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	req.Header.Set("api-key", c.apiKey.reveal())
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.correlationID != "" {
		req.Header.Set(correlationHeader, c.correlationID)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, notOurs(resp)
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil || (len(raw) > 0 && !json.Valid(raw)) {
		return nil, notOurs(resp)
	}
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
		nextStep, _ := details["nextStep"].(string)
		callID, _ := parsed["correlationId"].(string)
		if callID == "" {
			callID = resp.Header.Get(correlationHeader)
		}
		// /api/* and /v2/* put the quota and the wrong fields in different places.
		quota, _ := parsed["quota"].(map[string]any)
		if quota == nil {
			quota, _ = details["quota"].(map[string]any)
		}
		fieldErrors := details["errors"]
		if fieldErrors == nil {
			fieldErrors = parsed["errors"]
		}
		pathVal, _ := parsed["path"].(string)
		return nil, newAPIError(&Error{
			StatusCode:    statusCode,
			Message:       msg,
			Details:       details,
			Quota:         quota,
			Path:          pathVal,
			RetryAfter:    parseRetryAfter(resp.Header.Get("Retry-After")),
			FieldErrors:   fieldErrorsOf(fieldErrors),
			NextStep:      nextStep,
			CorrelationID: callID,
		})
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

func ParseWebhook(rawBody []byte) (WebhookEnvelope, error) {
	var payload WebhookEnvelope
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return WebhookEnvelope{}, err
	}
	if payload.Event == "" || payload.Data == nil {
		return WebhookEnvelope{}, errors.New("invalid webhook payload: expected { event, data }")
	}
	return payload, nil
}

// ParseWebhookLegacy returns event and data separately for older integrations.
func ParseWebhookLegacy(rawBody []byte) (string, map[string]any, error) {
	envelope, err := ParseWebhook(rawBody)
	if err != nil {
		return "", nil, err
	}
	return envelope.Event, envelope.Data, nil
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
