package waysdrop_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

const (
	whID         = "0193b2f4-0000-7000-8000-00000000a001"
	whEndpoints  = "/v2/webhooks/endpoints"
	whDeliveries = "/v2/webhooks/deliveries"
)

// problem is an error body as /v2/* sends it: the wrong fields are beside details.
func problem(status int, code string, details, extra obj) obj {
	all := obj{"code": code}
	for k, v := range details {
		all[k] = v
	}
	body := obj{
		"type": "about:blank", "title": "Title", "status": status, "detail": "Words about " + code + ".",
		"code": code, "statusCode": status, "message": "Words about " + code + ".",
		"correlationId": "call-1", "details": all,
	}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func createBody() waysdrop.CreateWebhookEndpoint {
	return waysdrop.CreateWebhookEndpoint{URL: "https://shop.example/hook", EnabledEvents: []string{"*"}}
}

// sentJSON is the body of a call, or nil when there was none.
func sentJSON(t *testing.T, c recorded) any {
	t.Helper()
	if len(c.Body) == 0 {
		return nil
	}
	var out any
	if err := json.Unmarshal(c.Body, &out); err != nil {
		t.Fatalf("body %q: %v", c.Body, err)
	}
	return out
}

func TestEveryWebhookCallSendsItsMethodPathAndBody(t *testing.T) {
	// One answer that every call can read: each takes the fields it knows.
	s := newStub(t, 200, ok(obj{"id": whID}), nil)
	// The display currency belongs to other calls: it must not show up here.
	w := s.client(t, "NGN").Webhooks
	calls := []struct {
		name   string
		call   func() (any, error)
		method string
		path   string
		body   any
	}{
		{"list event types", func() (any, error) { return w.ListEventTypes() }, "GET", "/v2/webhooks/event-types", nil},
		{"create", func() (any, error) { return w.CreateEndpoint(createBody()) }, "POST", whEndpoints, obj{"url": "https://shop.example/hook", "enabledEvents": []any{"*"}}},
		{"list", func() (any, error) { return w.ListEndpoints() }, "GET", whEndpoints, nil},
		{"get", func() (any, error) { return w.GetEndpoint(whID) }, "GET", whEndpoints + "/" + whID, nil},
		{"update", func() (any, error) {
			return w.UpdateEndpoint(whID, waysdrop.UpdateWebhookEndpoint{Status: waysdrop.WebhookEndpointDisabled})
		}, "PATCH", whEndpoints + "/" + whID, obj{"status": "disabled"}},
		{"delete", func() (any, error) { return w.DeleteEndpoint(whID) }, "DELETE", whEndpoints + "/" + whID, nil},
		{"rotate", func() (any, error) { return w.RotateSecret(whID, nil) }, "POST", whEndpoints + "/" + whID + "/secret/rotate", obj{}},
		{"rotate at once", func() (any, error) {
			return w.RotateSecret(whID, &waysdrop.RotateWebhookSecretOptions{ExpiresInSeconds: waysdrop.Ptr(0)})
		}, "POST", whEndpoints + "/" + whID + "/secret/rotate", obj{"expiresInSeconds": float64(0)}},
		{"ping", func() (any, error) { return w.Ping(whID) }, "POST", whEndpoints + "/" + whID + "/ping", nil},
		{"list deliveries", func() (any, error) { return w.ListDeliveries(whID, nil) }, "GET", whEndpoints + "/" + whID + "/deliveries", nil},
		{"replay", func() (any, error) {
			return w.Replay(whID, waysdrop.ReplayWebhooks{FromText: "a", ToText: "b"})
		}, "POST", whEndpoints + "/" + whID + "/replay", obj{"from": "a", "to": "b"}},
		{"get delivery", func() (any, error) { return w.GetDelivery(whID) }, "GET", whDeliveries + "/" + whID, nil},
		{"resend", func() (any, error) { return w.ResendDelivery(whID) }, "POST", whDeliveries + "/" + whID + "/resend", nil},
	}
	for i, c := range calls {
		if _, err := c.call(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		sent := s.calls[i]
		// The URI has no "?": there is no query.
		if sent.Method != c.method || sent.URI != c.path {
			t.Errorf("%s: %s %s, want %s %s", c.name, sent.Method, sent.URI, c.method, c.path)
		}
		if got := sentJSON(t, sent); !reflect.DeepEqual(got, c.body) {
			t.Errorf("%s: body %s", c.name, sent.Body)
		}
		if sent.Header.Get("api-key") != apiKey || sent.Header.Get("Idempotency-Key") != "" {
			t.Errorf("%s: headers %v", c.name, sent.Header)
		}
	}
	if len(s.calls) != len(calls) {
		t.Errorf("%d calls, want %d", len(s.calls), len(calls))
	}
}

func TestWebhookAnswersAreTheDataAndUnknownValuesDoNotFail(t *testing.T) {
	s := newStub(t, 200, ok(obj{
		"id": "d1", "endpointId": whID, "eventId": "evt_1", "eventType": "new.event", "status": "paused",
		"attempts": 3, "responseStatus": 500, "latencyMs": nil, "errorCode": "SOMETHING_NEW",
		"request": obj{"body": "{}"},
	}), nil)
	d, err := s.client(t, "").Webhooks.GetDelivery("d1")
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "d1" || d.Attempts != 3 || d.Status != "paused" || *d.ErrorCode != "SOMETHING_NEW" ||
		*d.ResponseStatus != 500 || d.LatencyMs != nil || d.NextAttemptAt != nil || *d.Request.Body != "{}" {
		t.Errorf("%+v", d)
	}

	e := newStub(t, 200, ok(obj{
		"id": whID, "format": "v3", "status": "paused", "disabledReason": "moved",
		"secret": obj{"prefix": "whsec_abcd", "createdAt": "c", "previousExpiresAt": nil},
	}), nil)
	got, err := e.client(t, "").Webhooks.GetEndpoint(whID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Format != "v3" || got.Status != "paused" || *got.DisabledReason != "moved" ||
		got.Secret.Prefix != "whsec_abcd" || got.Secret.PreviousExpiresAt != nil || got.Description != nil {
		t.Errorf("%+v", got)
	}
}

func TestARemovedDescriptionIsSentAsNullAndALeftOutOneIsNot(t *testing.T) {
	s := newStub(t, 200, ok(obj{}), nil)
	w := s.client(t, "").Webhooks
	for _, body := range []waysdrop.UpdateWebhookEndpoint{
		{RemoveDescription: true},
		{RemoveDescription: true, Description: "loses"},
		{},
	} {
		if _, err := w.UpdateEndpoint(whID, body); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []string{`{"description":null}`, `{"description":null}`, `{}`} {
		if got := string(s.calls[i].Body); got != want {
			t.Errorf("call %d: %s, want %s", i, got, want)
		}
	}
}

func TestListDeliveriesSendsOnlyTheFiltersItWasGiven(t *testing.T) {
	s := newStub(t, 200, ok(obj{"items": []any{}, "page": obj{"limit": 50, "nextCursor": nil}}), nil)
	w := s.client(t, "NGN").Webhooks
	for _, params := range []*waysdrop.ListWebhookDeliveriesParams{
		{Limit: 50, Cursor: "a+/=", Status: waysdrop.WebhookDeliveryFailed, EventType: "delivery.collected"},
		{Status: waysdrop.WebhookDeliveryFailed},
	} {
		if _, err := w.ListDeliveries(whID, params); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []url.Values{
		{"limit": {"50"}, "cursor": {"a+/="}, "status": {"failed"}, "eventType": {"delivery.collected"}},
		{"status": {"failed"}},
	} {
		got, err := url.ParseRequestURI(s.calls[i].URI)
		if err != nil || !reflect.DeepEqual(got.Query(), want) {
			t.Errorf("%s, want %v", s.calls[i].URI, want)
		}
	}
}

func TestReplayTakesTimesAndSendsNextFromBackAsItCame(t *testing.T) {
	const nextFrom = "2026-12-20T10:00:00.123Z"
	s := newStub(t, 200, ok(obj{"queued": 500, "nextFrom": nextFrom}), nil)
	w := s.client(t, "").Webhooks
	to := time.Date(2026, 12, 21, 1, 0, 0, 0, time.FixedZone("WAT", 3600))
	body := waysdrop.ReplayWebhooks{
		From: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), To: to,
		Types: []string{"order.created"}, Scope: waysdrop.WebhookReplayUndelivered,
	}
	queued, err := w.Replay(whID, body)
	if err != nil || queued.Queued != 500 {
		t.Fatalf("%+v %v", queued, err)
	}
	body.From, body.FromText = time.Time{}, *queued.NextFrom
	if _, err := w.Replay(whID, body); err != nil {
		t.Fatal(err)
	}
	for i, from := range []string{"2026-12-20T00:00:00.000Z", nextFrom} {
		want := obj{"from": from, "to": "2026-12-21T00:00:00.000Z", "types": []any{"order.created"}, "scope": "undelivered"}
		if s.calls[i].URI != whEndpoints+"/"+whID+"/replay" || !reflect.DeepEqual(sentJSON(t, s.calls[i]), any(want)) {
			t.Errorf("%s %s", s.calls[i].URI, s.calls[i].Body)
		}
	}
}

func TestReplayWithNeitherOrBothOfAPairSendsNothing(t *testing.T) {
	s := newStub(t, 200, ok(obj{}), nil)
	w := s.client(t, "").Webhooks
	now := time.Now()
	for _, c := range []struct {
		body waysdrop.ReplayWebhooks
		want string
	}{
		{waysdrop.ReplayWebhooks{To: now}, "waysdrop: set From or FromText, not both"},
		{waysdrop.ReplayWebhooks{From: now, FromText: "x", To: now}, "waysdrop: set From or FromText, not both"},
		{waysdrop.ReplayWebhooks{From: now}, "waysdrop: set To or ToText, not both"},
		{waysdrop.ReplayWebhooks{From: now, To: now, ToText: "x"}, "waysdrop: set To or ToText, not both"},
	} {
		if _, err := w.Replay(whID, c.body); err == nil || err.Error() != c.want {
			t.Errorf("%v, want %s", err, c.want)
		}
	}
	if len(s.calls) != 0 {
		t.Errorf("%d calls", len(s.calls))
	}
}

func TestEveryWebhookCodeComesThroughWithItsStatus(t *testing.T) {
	if len(waysdrop.WebhookErrorStatus) != 20 {
		t.Errorf("%d webhook codes", len(waysdrop.WebhookErrorStatus))
	}
	for code, status := range waysdrop.WebhookErrorStatus {
		s := newStub(t, status, problem(status, code, nil, nil), nil)
		_, err := s.client(t, "").Webhooks.GetEndpoint(whID)
		e := apiErrorOf(t, err)
		if !waysdrop.IsCode(err, code) || e.StatusCode != status || e.Message != "Words about "+code+"." ||
			e.CorrelationID != "call-1" || len(s.calls) != 1 {
			t.Errorf("%s: %+v", code, e)
		}
	}
}

func TestAWrongFieldARefusedKeyAndAUsedUpQuotaAreReadable(t *testing.T) {
	quota := obj{"limit": float64(100), "remaining": float64(0), "resetAt": "2026-12-30T00:00:00.000Z", "resetIn": float64(60)}
	fail := func(status int, body obj) *waysdrop.Error {
		s := newStub(t, status, body, nil)
		_, err := s.client(t, "").Webhooks.CreateEndpoint(createBody())
		return apiErrorOf(t, err)
	}

	wrong := fail(400, problem(400, "VALIDATION_FAILED", nil, obj{"errors": []any{obj{"field": "url", "message": "url should not be empty"}}}))
	want := []waysdrop.FieldError{{Field: "url", Message: "url should not be empty"}}
	if !reflect.DeepEqual(wrong.FieldErrors, want) {
		t.Errorf("%+v", wrong.FieldErrors)
	}
	refused := fail(403, problem(403, "FORBIDDEN", obj{"reason": "API_KEY_STORE_SUSPENDED", "nextStep": "Contact support."}, nil))
	if refused.Reason() != "API_KEY_STORE_SUSPENDED" || refused.NextStep != "Contact support." || len(refused.FieldErrors) != 0 {
		t.Errorf("%+v", refused)
	}
	used := fail(429, problem(429, "RATE_LIMITED", obj{"reason": "QUOTA_EXCEEDED", "quota": quota}, nil))
	if !reflect.DeepEqual(used.Quota, map[string]any(quota)) {
		t.Errorf("%+v", used.Quota)
	}
}

func TestAnIDThatWouldReachAnotherRouteSendsNothing(t *testing.T) {
	s := newStub(t, 200, ok(obj{}), nil)
	w := s.client(t, "").Webhooks
	for _, id := range []string{"", ".", ".."} {
		for name, call := range map[string]func() error{
			"get":        func() error { _, err := w.GetEndpoint(id); return err },
			"update":     func() error { _, err := w.UpdateEndpoint(id, waysdrop.UpdateWebhookEndpoint{}); return err },
			"delete":     func() error { _, err := w.DeleteEndpoint(id); return err },
			"rotate":     func() error { _, err := w.RotateSecret(id, nil); return err },
			"ping":       func() error { _, err := w.Ping(id); return err },
			"deliveries": func() error { _, err := w.ListDeliveries(id, nil); return err },
			"replay": func() error {
				_, err := w.Replay(id, waysdrop.ReplayWebhooks{FromText: "a", ToText: "b"})
				return err
			},
			"delivery": func() error { _, err := w.GetDelivery(id); return err },
			"resend":   func() error { _, err := w.ResendDelivery(id); return err },
		} {
			if err := call(); err == nil {
				t.Errorf("%s %q was sent", name, id)
			}
		}
	}
	if len(s.calls) != 0 {
		t.Errorf("%d calls", len(s.calls))
	}
}

func TestPrintingAWebhookAnswerNeverShowsTheSecret(t *testing.T) {
	const secret = "whsec_EXAMPLESECRET"
	s := newStub(t, http.StatusOK, ok(obj{"endpoint": obj{"id": whID}, "secret": secret, "previousExpiresAt": nil}), nil)
	w := s.client(t, "").Webhooks
	created, err := w.CreateEndpoint(createBody())
	if err != nil {
		t.Fatal(err)
	}
	updated, err := w.UpdateEndpoint(whID, waysdrop.UpdateWebhookEndpoint{Format: waysdrop.WebhookFormatV2})
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := w.RotateSecret(whID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if created.Secret != secret || updated.Secret != secret || rotated.Secret != secret {
		t.Fatal(errors.New("the secret was not read"))
	}
	leaks(t, "WebhookEndpointCreated", created, secret)
	leaks(t, "WebhookEndpointUpdated", updated, secret)
	leaks(t, "WebhookSecretRotated", rotated, secret)
	// You save it, so JSON keeps it.
	for _, answer := range []any{created, updated, rotated} {
		if got := jsonOf(t, answer)["secret"]; got != secret {
			t.Errorf("%T: JSON secret %v", answer, got)
		}
	}
}
