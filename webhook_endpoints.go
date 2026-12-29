package waysdrop

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"
)

// Webhook setup (/v2/webhooks): tell Waysdrop which address of yours to call
// when something happens, see what was sent, and send it again. Secret key
// only, from your server. To check a webhook you receive, use
// ConstructWebhookEventV2.

// ---------------------------------------------------------------- endpoints

// WebhookEndpointFormat is how an endpoint is sent events (open enum).
type WebhookEndpointFormat string

// WebhookFormatV2 is signed with the endpoint's own secret. WebhookFormatLegacy
// is the old { event, data } format, only on endpoints made from an API key's
// old webhook address. New endpoints are always v2.
const (
	WebhookFormatV2     WebhookEndpointFormat = "v2"
	WebhookFormatLegacy WebhookEndpointFormat = "legacy"
)

// WebhookEndpointStatus is whether an endpoint is sent events (open enum).
type WebhookEndpointStatus string

const (
	WebhookEndpointEnabled  WebhookEndpointStatus = "enabled"
	WebhookEndpointDisabled WebhookEndpointStatus = "disabled"
)

// WebhookEndpointDisabledReason is who switched an endpoint off (open enum).
type WebhookEndpointDisabledReason string

const (
	// WebhookDisabledManual: you did.
	WebhookDisabledManual WebhookEndpointDisabledReason = "manual"
	// WebhookDisabledGone: your address answered 410.
	WebhookDisabledGone WebhookEndpointDisabledReason = "gone"
	// WebhookDisabledFailing: your address accepted nothing for 3 days.
	WebhookDisabledFailing WebhookEndpointDisabledReason = "failing"
)

// WebhookSecretInfo is about a signing secret, never the secret itself.
type WebhookSecretInfo struct {
	// Prefix is its first 10 characters, to tell two secrets apart.
	Prefix    string `json:"prefix"`
	CreatedAt string `json:"createdAt"`
	// PreviousExpiresAt is until when the secret before it still signs; nil when it doesn't.
	PreviousExpiresAt *string `json:"previousExpiresAt"`
}

// WebhookEndpoint is an address of yours that Waysdrop sends events to.
type WebhookEndpoint struct {
	ID          string  `json:"id"`
	URL         string  `json:"url"`
	Description *string `json:"description"`
	// EnabledEvents are event types, or "*" for every event.
	EnabledEvents []string `json:"enabledEvents"`
	// APIVersion is the version of the event bodies: 2026-11-25.
	APIVersion     string                         `json:"apiVersion"`
	Format         WebhookEndpointFormat          `json:"format"`
	Status         WebhookEndpointStatus          `json:"status"`
	DisabledReason *WebhookEndpointDisabledReason `json:"disabledReason"`
	DisabledAt     *string                        `json:"disabledAt"`
	// Livemode is true on the live API, false on staging.
	Livemode bool `json:"livemode"`
	// APIKeyID is the key a legacy endpoint belongs to; nil on v2.
	APIKeyID *string `json:"apiKeyId"`
	// Secret is nil on a legacy endpoint that has no signing secret.
	Secret *WebhookSecretInfo `json:"secret"`
	// FailingSince is since when every attempt failed; nil after a success.
	FailingSince  *string `json:"failingSince"`
	LastSuccessAt *string `json:"lastSuccessAt"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
}

// CreateWebhookEndpoint is the body of Webhooks.CreateEndpoint.
type CreateWebhookEndpoint struct {
	// URL is https, reachable from the internet, on port 443 or 1024 to 65535,
	// without a user name or password. At most 2048 characters.
	URL string `json:"url"`
	// EnabledEvents are 1 to 40 event types, or "*" for every event, also the
	// ones Waysdrop adds later. ping can't be chosen: it is only sent by
	// Webhooks.Ping.
	EnabledEvents []string `json:"enabledEvents"`
	// Description is a note for your team, at most 280 characters.
	Description string `json:"description,omitempty"`
	// APIVersion left out is the newest version.
	APIVersion string `json:"apiVersion,omitempty"`
}

// UpdateWebhookEndpoint is what to change. A field left empty stays as it is.
type UpdateWebhookEndpoint struct {
	URL         string `json:"url,omitempty"`
	Description string `json:"description,omitempty"`
	// RemoveDescription removes the note. It wins over Description.
	RemoveDescription bool `json:"-"`
	// EnabledEvents replaces the whole list.
	EnabledEvents []string `json:"enabledEvents,omitempty"`
	APIVersion    string   `json:"apiVersion,omitempty"`
	// Format WebhookFormatV2 moves a legacy endpoint to the new format. There
	// is no way back.
	Format WebhookEndpointFormat `json:"format,omitempty"`
	// Status WebhookEndpointDisabled also cancels what was waiting to be sent.
	Status WebhookEndpointStatus `json:"status,omitempty"`
}

// MarshalJSON writes "description": null when RemoveDescription is true.
func (u UpdateWebhookEndpoint) MarshalJSON() ([]byte, error) {
	type plain UpdateWebhookEndpoint
	if !u.RemoveDescription {
		return json.Marshal(plain(u))
	}
	return json.Marshal(struct {
		plain
		Description *string `json:"description"`
	}{plain: plain(u)})
}

// WebhookEndpointCreated is the answer of Webhooks.CreateEndpoint. Printing or
// logging it never shows the secret.
type WebhookEndpointCreated struct {
	Endpoint WebhookEndpoint `json:"endpoint"`
	// Secret (whsec_...) checks the signature. Save it now: it is never shown again.
	Secret string `json:"secret"`
}

// WebhookEndpointUpdated is the answer of Webhooks.UpdateEndpoint. Printing or
// logging it never shows the secret.
type WebhookEndpointUpdated struct {
	Endpoint WebhookEndpoint `json:"endpoint"`
	// Secret is only set when a legacy endpoint without a secret moved to v2. Save it now.
	Secret string `json:"secret,omitempty"`
}

// WebhookEndpointList is the answer of Webhooks.ListEndpoints.
type WebhookEndpointList struct {
	Items []WebhookEndpoint `json:"items"`
}

// WebhookEndpointDeleted is the answer of Webhooks.DeleteEndpoint.
type WebhookEndpointDeleted struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

// RotateWebhookSecretOptions are the options of Webhooks.RotateSecret.
type RotateWebhookSecretOptions struct {
	// ExpiresInSeconds is how long the old secret goes on signing beside the
	// new one, 0 to 604800 (7 days). nil is 86400 (1 day); Ptr(0) stops it at once.
	ExpiresInSeconds *int `json:"expiresInSeconds,omitempty"`
}

// WebhookSecretRotated is the answer of Webhooks.RotateSecret. Printing or
// logging it never shows the secret.
type WebhookSecretRotated struct {
	// Secret is the new secret. Save it now: it is never shown again.
	Secret string `json:"secret"`
	// PreviousExpiresAt is when the old one stops signing; nil when it already has.
	PreviousExpiresAt *string `json:"previousExpiresAt"`
}

// WebhookPingSent is the answer of Webhooks.Ping.
type WebhookPingSent struct {
	EventID string `json:"eventId"`
	// DeliveryID: read it with Webhooks.GetDelivery to see how the ping went.
	DeliveryID string `json:"deliveryId"`
}

// ---------------------------------------------------------------- catalogue

// WebhookEventTypeInfo describes one event type.
type WebhookEventTypeInfo struct {
	Type string `json:"type"`
	// Object is what data.object is in this event.
	Object      string `json:"object"`
	Description string `json:"description"`
}

// WebhookEventCatalogue is the answer of Webhooks.ListEventTypes.
type WebhookEventCatalogue struct {
	APIVersions []string               `json:"apiVersions"`
	Types       []WebhookEventTypeInfo `json:"types"`
}

// ---------------------------------------------------------------- deliveries

// WebhookDeliveryStatus is where a delivery stands (open enum).
type WebhookDeliveryStatus string

const (
	WebhookDeliveryPending   WebhookDeliveryStatus = "pending"
	WebhookDeliverySending   WebhookDeliveryStatus = "sending"
	WebhookDeliverySucceeded WebhookDeliveryStatus = "succeeded"
	// WebhookDeliveryFailed: we stopped trying.
	WebhookDeliveryFailed WebhookDeliveryStatus = "failed"
	// WebhookDeliveryCancelled: the endpoint was switched off or deleted before
	// it could be sent.
	WebhookDeliveryCancelled WebhookDeliveryStatus = "cancelled"
)

// WebhookDeliveryErrorCode is why the last attempt failed (open enum: new
// codes can be added).
type WebhookDeliveryErrorCode string

const (
	WebhookErrorTimeout          WebhookDeliveryErrorCode = "TIMEOUT"
	WebhookErrorConnectionFailed WebhookDeliveryErrorCode = "CONNECTION_FAILED"
	WebhookErrorDNSFailed        WebhookDeliveryErrorCode = "DNS_FAILED"
	WebhookErrorTLSFailed        WebhookDeliveryErrorCode = "TLS_FAILED"
	WebhookErrorURLRefused       WebhookDeliveryErrorCode = "URL_REFUSED"
	// WebhookErrorHTTPStatus: your address answered with an error, see ResponseStatus.
	WebhookErrorHTTPStatus          WebhookDeliveryErrorCode = "HTTP_STATUS"
	WebhookErrorRedirectNotFollowed WebhookDeliveryErrorCode = "REDIRECT_NOT_FOLLOWED"
	WebhookErrorAPIKeyInactive      WebhookDeliveryErrorCode = "API_KEY_INACTIVE"
	WebhookErrorNotALegacyEvent     WebhookDeliveryErrorCode = "NOT_A_LEGACY_EVENT"
	WebhookErrorNotAV2Event         WebhookDeliveryErrorCode = "NOT_A_V2_EVENT"
	WebhookErrorInternal            WebhookDeliveryErrorCode = "INTERNAL_ERROR"
	WebhookErrorEndpointDisabled    WebhookDeliveryErrorCode = "ENDPOINT_DISABLED"
	WebhookErrorMaxAttempts         WebhookDeliveryErrorCode = "MAX_ATTEMPTS"
	WebhookErrorDeadlineExceeded    WebhookDeliveryErrorCode = "DEADLINE_EXCEEDED"
)

// WebhookDelivery is one event on its way to one endpoint, with all its attempts.
type WebhookDelivery struct {
	// ID is the same as the Waysdrop-Delivery-Id header.
	ID         string `json:"id"`
	EndpointID string `json:"endpointId"`
	// EventID (evt_...) is the same as event.id in what you receive.
	EventID string `json:"eventId"`
	// EventType is, on a legacy endpoint, the old name, such as p2p.delivery.created.
	EventType     string                `json:"eventType"`
	Status        WebhookDeliveryStatus `json:"status"`
	Attempts      int                   `json:"attempts"`
	NextAttemptAt *string               `json:"nextAttemptAt"`
	LastAttemptAt *string               `json:"lastAttemptAt"`
	// DeadlineAt is when we stop trying.
	DeadlineAt string `json:"deadlineAt"`
	// ResponseStatus is the HTTP status your address answered with.
	ResponseStatus *int                      `json:"responseStatus"`
	LatencyMs      *int                      `json:"latencyMs"`
	ErrorCode      *WebhookDeliveryErrorCode `json:"errorCode"`
	// ResponseBody is the first 1024 characters of what your address answered.
	ResponseBody *string `json:"responseBody"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    string  `json:"updatedAt"`
}

// WebhookDeliveryRequest is what was sent.
type WebhookDeliveryRequest struct {
	// Body is the exact text we sent; nil before the first attempt.
	Body *string `json:"body"`
}

// WebhookDeliveryDetail is a delivery with what was sent.
type WebhookDeliveryDetail struct {
	WebhookDelivery
	Request WebhookDeliveryRequest `json:"request"`
}

// ListWebhookDeliveriesParams filters Webhooks.ListDeliveries. Zero values are left out.
type ListWebhookDeliveriesParams struct {
	// Limit is 1 to 50. Default 20.
	Limit int
	// Cursor is Page.NextCursor of the page before.
	Cursor    string
	Status    WebhookDeliveryStatus
	EventType string
}

// WebhookDeliveryPageInfo is where a page of deliveries stands.
type WebhookDeliveryPageInfo struct {
	Limit int `json:"limit"`
	// NextCursor is nil on the last page.
	NextCursor *string `json:"nextCursor"`
}

// WebhookDeliveryPage is deliveries, newest first.
type WebhookDeliveryPage struct {
	Items []WebhookDelivery       `json:"items"`
	Page  WebhookDeliveryPageInfo `json:"page"`
}

// WebhookReplayScope is which events Webhooks.Replay sends again.
type WebhookReplayScope string

const (
	// WebhookReplayAll (default): also what your address already accepted.
	WebhookReplayAll WebhookReplayScope = "all"
	// WebhookReplayUndelivered: what it never accepted, or was never sent.
	WebhookReplayUndelivered WebhookReplayScope = "undelivered"
	// WebhookReplayFailed: only what we tried to send and could not.
	WebhookReplayFailed WebhookReplayScope = "failed"
)

// ReplayWebhooks is the body of Webhooks.Replay.
type ReplayWebhooks struct {
	// From is from this time on, at most 28 days ago.
	From time.Time
	// FromText is From as ISO 8601 text, sent as given: give it a NextFrom. Set
	// one of the two.
	FromText string
	// To is up to, not including, this time: at most 7 days after From.
	To time.Time
	// ToText is To as ISO 8601 text, sent as given. Set one of the two.
	ToText string
	// Types are at most 40. Left out: everything the endpoint is sent.
	Types []string
	Scope WebhookReplayScope
}

// WebhookReplayQueued is the answer of Webhooks.Replay.
type WebhookReplayQueued struct {
	// Queued is how many events are on their way again.
	Queued int `json:"queued"`
	// NextFrom: there is more, call again with this as FromText. nil when done.
	NextFrom *string `json:"nextFrom"`
}

// ---------------------------------------------------------------- secrets

// Format prints the answer without the secret, whatever the verb. Its JSON
// keeps the secret, so that you can save it.
func (r WebhookEndpointCreated) Format(f fmt.State, verb rune) {
	type createdView WebhookEndpointCreated
	view := createdView(r)
	view.Secret = hide(view.Secret)
	fmt.Fprintf(f, fmt.FormatString(f, verb), view)
}

// LogValue keeps the secret out of log/slog, whose JSON handler does not use Format.
func (r WebhookEndpointCreated) LogValue() slog.Value {
	return slog.StringValue(fmt.Sprintf("%+v", r))
}

// Format prints the answer without the secret, whatever the verb.
func (r WebhookEndpointUpdated) Format(f fmt.State, verb rune) {
	type updatedView WebhookEndpointUpdated
	view := updatedView(r)
	view.Secret = hide(view.Secret)
	fmt.Fprintf(f, fmt.FormatString(f, verb), view)
}

// LogValue keeps the secret out of log/slog.
func (r WebhookEndpointUpdated) LogValue() slog.Value {
	return slog.StringValue(fmt.Sprintf("%+v", r))
}

// Format prints the answer without the secret, whatever the verb.
func (r WebhookSecretRotated) Format(f fmt.State, verb rune) {
	type rotatedView WebhookSecretRotated
	view := rotatedView(r)
	view.Secret = hide(view.Secret)
	fmt.Fprintf(f, fmt.FormatString(f, verb), view)
}

// LogValue keeps the secret out of log/slog.
func (r WebhookSecretRotated) LogValue() slog.Value {
	return slog.StringValue(fmt.Sprintf("%+v", r))
}

// ---------------------------------------------------------------- API

// WebhooksAPI is client.Webhooks: set up where Waysdrop sends events. Secret
// key only. None of it is billed, nothing is retried, and these calls never
// take the client's display currency.
type WebhooksAPI struct{ c *Client }

const webhookEndpointsPath = "/v2/webhooks/endpoints"

func webhookEndpointPath(endpointID, rest string) string {
	return webhookEndpointsPath + "/" + url.PathEscape(endpointID) + rest
}

func webhookDeliveryPath(deliveryID, rest string) string {
	return "/v2/webhooks/deliveries/" + url.PathEscape(deliveryID) + rest
}

// ListEventTypes is every event type an endpoint can be sent, with what it means.
func (w *WebhooksAPI) ListEventTypes() (WebhookEventCatalogue, error) {
	return storefrontSend[WebhookEventCatalogue](w.c, "GET", "/v2/webhooks/event-types", nil, nil)
}

// CreateEndpoint adds an address. Save Secret at once: it is shown only here.
// Not safe to repeat: a second call makes a second endpoint, so after a lost
// answer look in ListEndpoints first. At most 16 per account.
func (w *WebhooksAPI) CreateEndpoint(body CreateWebhookEndpoint) (WebhookEndpointCreated, error) {
	return storefrontSend[WebhookEndpointCreated](w.c, "POST", webhookEndpointsPath, body, nil)
}

// ListEndpoints is all your endpoints, newest first. There are no pages.
func (w *WebhooksAPI) ListEndpoints() (WebhookEndpointList, error) {
	return storefrontSend[WebhookEndpointList](w.c, "GET", webhookEndpointsPath, nil, nil)
}

// GetEndpoint is one endpoint.
func (w *WebhooksAPI) GetEndpoint(endpointID string) (WebhookEndpoint, error) {
	return storefrontSend[WebhookEndpoint](w.c, "GET", webhookEndpointPath(endpointID, ""), nil, nil)
}

// UpdateEndpoint changes the fields you set. RemoveDescription removes the note.
func (w *WebhooksAPI) UpdateEndpoint(endpointID string, body UpdateWebhookEndpoint) (WebhookEndpointUpdated, error) {
	return storefrontSend[WebhookEndpointUpdated](w.c, "PATCH", webhookEndpointPath(endpointID, ""), body, nil)
}

// DeleteEndpoint deletes it for good. A second time is a 404 WEBHOOK_ENDPOINT_NOT_FOUND.
func (w *WebhooksAPI) DeleteEndpoint(endpointID string) (WebhookEndpointDeleted, error) {
	return storefrontSend[WebhookEndpointDeleted](w.c, "DELETE", webhookEndpointPath(endpointID, ""), nil, nil)
}

// RotateSecret makes a new signing secret, shown only here. The old one goes on
// signing for a day, or opts.ExpiresInSeconds: check with both until then. opts
// may be nil.
func (w *WebhooksAPI) RotateSecret(endpointID string, opts *RotateWebhookSecretOptions) (WebhookSecretRotated, error) {
	// The route wants an object, also an empty one.
	var body any = struct{}{}
	if opts != nil {
		body = *opts
	}
	return storefrontSend[WebhookSecretRotated](w.c, "POST", webhookEndpointPath(endpointID, "/secret/rotate"), body, nil)
}

// Ping sends a test event of type ping. At most 5 a minute per endpoint.
func (w *WebhooksAPI) Ping(endpointID string) (WebhookPingSent, error) {
	return storefrontSend[WebhookPingSent](w.c, "POST", webhookEndpointPath(endpointID, "/ping"), nil, nil)
}

// ListDeliveries is what was sent to an endpoint, or is waiting. params may be nil.
func (w *WebhooksAPI) ListDeliveries(endpointID string, params *ListWebhookDeliveriesParams) (WebhookDeliveryPage, error) {
	v := url.Values{}
	if params != nil {
		addPage(v, params.Limit, params.Cursor)
		if params.Status != "" {
			v.Set("status", string(params.Status))
		}
		if params.EventType != "" {
			v.Set("eventType", params.EventType)
		}
	}
	return storefrontSend[WebhookDeliveryPage](w.c, "GET", withQuery(webhookEndpointPath(endpointID, "/deliveries"), v), nil, nil)
}

// Replay sends past events again, for example after your server was down. At
// most 500 a call: while NextFrom is not nil, call again with it as FromText.
// Your address can get an event it already has: skip those by event.ID. Set
// From or FromText, and To or ToText: neither or both of a pair is an error
// before anything is sent.
func (w *WebhooksAPI) Replay(endpointID string, body ReplayWebhooks) (WebhookReplayQueued, error) {
	from, err := replayTime("From", body.From, body.FromText)
	if err != nil {
		return WebhookReplayQueued{}, err
	}
	to, err := replayTime("To", body.To, body.ToText)
	if err != nil {
		return WebhookReplayQueued{}, err
	}
	wire := struct {
		From  string             `json:"from"`
		To    string             `json:"to"`
		Types []string           `json:"types,omitempty"`
		Scope WebhookReplayScope `json:"scope,omitempty"`
	}{from, to, body.Types, body.Scope}
	return storefrontSend[WebhookReplayQueued](w.c, "POST", webhookEndpointPath(endpointID, "/replay"), wire, nil)
}

// replayTime is the one of a time and its text that was set, as sent.
func replayTime(name string, at time.Time, text string) (string, error) {
	if at.IsZero() == (text == "") {
		return "", errors.New("waysdrop: set " + name + " or " + name + "Text, not both")
	}
	if text != "" {
		return text, nil
	}
	return isoUTC(at), nil
}

// GetDelivery is one delivery, with the exact body we sent. Accepted ones are kept 28 days.
func (w *WebhooksAPI) GetDelivery(deliveryID string) (WebhookDeliveryDetail, error) {
	return storefrontSend[WebhookDeliveryDetail](w.c, "GET", webhookDeliveryPath(deliveryID, ""), nil, nil)
}

// ResendDelivery sends one delivery again now, whatever became of it before.
func (w *WebhooksAPI) ResendDelivery(deliveryID string) (WebhookDelivery, error) {
	return storefrontSend[WebhookDelivery](w.c, "POST", webhookDeliveryPath(deliveryID, "/resend"), nil, nil)
}
