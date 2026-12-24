package courier_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier"
)

const (
	jobID   = "0193b2f4-0000-7000-8000-00000000d001"
	stopID  = "0193b2f4-0000-7000-8000-00000000c001"
	riderID = "0193b2f4-0000-7000-8000-00000000a101"
)

var now = []string{"Retry-After", "0"}

func asCourierError(err error, into **courier.CourierError) bool { return errors.As(err, into) }

func accept(client *courier.CourierClient, options ...courier.WriteOption) (courier.AcceptJobResult, error) {
	return client.AcceptJob(context.Background(), jobID, courier.AcceptJobRequest{RiderID: riderID}, options...)
}

func me(client *courier.CourierClient, options ...courier.RequestOption) (courier.CourierAccount, error) {
	return client.GetCourierAccount(context.Background(), options...)
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// ------------------------------------------------------------- the client

func TestTheKeyChoosesTheAddressAndBaseURLReplacesIt(t *testing.T) {
	var hosts []string
	transport := roundTrip(func(r *http.Request) (*http.Response, error) {
		hosts = append(hosts, r.URL.Scheme+"://"+r.URL.Host)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":{}}`))}, nil
	})
	for _, c := range [][2]string{{"test", ""}, {"live", ""}, {"staging", ""}, {"test", "https://other.example.com/"}} {
		client, err := courier.NewCourierClient(courier.Options{
			APIKey:     "wsc_" + c[0] + "_" + strings.Repeat("0", 64),
			BaseURL:    c[1],
			HTTPClient: &http.Client{Transport: transport},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := me(client); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"https://api.waysdrop.com", "https://api.waysdrop.com", "https://staging-api.waysdrop.com", "https://other.example.com"}
	if !slices.Equal(hosts, want) {
		t.Fatal(hosts)
	}
}

func TestWrongKeysAndSettingsAreRefusedWithoutTheKey(t *testing.T) {
	for key, words := range map[string]string{
		"":                              "missing",
		"wsp_live_secretsecret":         "merchant key",
		"wsc_test_secretsecret\n":       "not a courier key",
		"Bearer wsc_test_secretsecret":  "not a courier key",
		"wsc_test_secretsecret secret!": "not a courier key",
	} {
		_, err := courier.NewCourierClient(courier.Options{APIKey: key})
		if err == nil || !strings.Contains(err.Error(), words) || strings.Contains(err.Error(), "secretsecret") {
			t.Errorf("%q: %v", words, err)
		}
	}
	for _, base := range []string{"http://api.example.com", "ftp://x.example.com", "api.example.com", "https://a:b@x.example.com", "https://x.example.com?a=1", "https:x"} {
		if _, err := courier.NewCourierClient(courier.Options{APIKey: testKey, BaseURL: base}); err == nil {
			t.Error("accepted", base)
		}
	}
	for _, base := range []string{"http://localhost:3000", "http://127.0.0.1:1", "http://[::1]:1"} {
		if _, err := courier.NewCourierClient(courier.Options{APIKey: testKey, BaseURL: base}); err != nil {
			t.Error(err)
		}
	}
	for _, bad := range []courier.Options{{Timeout: -1}, {MaxRetries: courier.Ptr(-1)}, {MaxRetries: courier.Ptr(11)}} {
		bad.APIKey = testKey
		if _, err := courier.NewCourierClient(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestTheKeyIsNeverShown(t *testing.T) {
	leaky := roundTrip(func(r *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("failed: %v", r.Header)
	})
	options := courier.Options{APIKey: testKey, MaxRetries: courier.Ptr(0), HTTPClient: &http.Client{Transport: leaky}}
	client, err := courier.NewCourierClient(options)
	if err != nil {
		t.Fatal(err)
	}
	_, callError := me(client)
	failed(t, callError)
	type holder struct {
		C *courier.CourierClient
		c courier.CourierClient
		O courier.Options
	}
	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("x", "client", client, "options", options)
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("x", "client", client, "options", courier.Options{APIKey: testKey})
	text := logged.String()
	for _, thing := range []any{client, *client, options, &options, callError, holder{C: client, c: *client, O: options}} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			text += fmt.Sprintf(verb, thing)
		}
		encoded, _ := json.Marshal(thing)
		text += string(encoded)
	}
	// %x and %d of a text would hide it from a plain search.
	for _, shape := range []string{testKey, fmt.Sprintf("%x", testKey), testKey[9:]} {
		if strings.Contains(text, shape) {
			t.Fatal("the key is shown")
		}
	}
	if !strings.Contains(fmt.Sprint(options), "[redacted]") || !strings.Contains(fmt.Sprint(client), "[redacted]") {
		t.Fatal("not marked as redacted")
	}
}

func TestAnIDThatWouldReachAnotherAddressIsRefused(t *testing.T) {
	server := newStub(t, always(ok(map[string]any{})))
	client := newClient(t, server)
	for _, id := range []string{"", "..", ".", "a/b", "a?b", "a#b", "%2e%2e", "a\n"} {
		if _, err := client.GetJob(context.Background(), id); err == nil {
			t.Error("accepted", id)
		}
		if _, err := client.CompleteStop(context.Background(), id, courier.CompleteStopRequest{}); err == nil {
			t.Error("accepted", id)
		}
	}
	if _, err := client.GetPickupCode(context.Background(), stopID, courier.GetPickupCodeQuery{}); err == nil {
		t.Error("accepted no riderId")
	}
	if n := len(server.all()); n != 0 {
		t.Fatal(n, "requests sent")
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	other := newStub(t, always(ok(map[string]any{})))
	for _, status := range []int{301, 302, 303, 307, 308} {
		server := newStub(t, always(reply{status: status, headers: map[string]string{"Location": other.url + "/x?token=PRIVATE"}, body: ""}))
		mine := &http.Client{}
		client := newClient(t, server, func(o *courier.Options) { o.HTTPClient = mine })
		_, err := accept(client)
		e := failed(t, err)
		if e.Code != courier.CodeUnexpectedResponse || e.StatusCode != status || !strings.Contains(e.Message, "redirect") || strings.Contains(fmt.Sprintf("%+v", e), "PRIVATE") {
			t.Error(status, e)
		}
		if len(server.all()) != 1 || mine.CheckRedirect != nil {
			t.Error("sent again, or the caller's client was changed")
		}
	}
	if len(other.all()) != 0 {
		t.Fatal("the redirect was followed")
	}
}

// ----------------------------------------------------------------- errors

func TestAnErrorOfTheAPIHasAllItsParts(t *testing.T) {
	server := newStub(t, always(apiError(422, courier.CodeCodeInvalid, map[string]any{"attemptsLeft": 3, "brandNew": "x", "riderId": nil, "max": "not a number"})))
	client := newClient(t, server)
	_, err := client.CompleteStop(context.Background(), stopID,
		courier.CompleteStopRequest{RiderID: riderID, Location: courier.RiderLocation{Lat: 1, Lon: 2}, Code: "0000"},
		courier.WithIdempotencyKey("k-1"))
	e := failed(t, fmt.Errorf("wrapped: %w", err))
	got := []any{e.Operation, e.Code, e.StatusCode, e.Message, e.NextStep, e.CorrelationID, e.IdempotencyKey, e.RetryAfterSeconds}
	want := []any{"completeStop", courier.CodeCodeInvalid, 422, "Words about CODE_INVALID.", "What to do about CODE_INVALID.", supportID, "k-1", (*int)(nil)}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	if e.Details.AttemptsLeft == nil || *e.Details.AttemptsLeft != 3 || e.Details.All["brandNew"] != "x" || e.Details.Max != nil {
		t.Fatalf("%+v", e.Details)
	}
	if !courier.IsCode(err, courier.CodeCodeInvalid) || courier.IsCode(err, courier.CodeCodeLocked) || courier.IsCode(errors.New("x"), courier.CodeCodeInvalid) {
		t.Fatal("IsCode")
	}
	if e.Error() != "waysdrop/courier: completeStop: Words about CODE_INVALID. (CODE_INVALID, status 422)" || len(server.all()) != 1 {
		t.Fatal(e.Error())
	}
}

func TestANewCodeAndAWaitFromTheDetails(t *testing.T) {
	client := newClient(t, newStub(t, inTurn(
		apiError(418, "SOMETHING_NEW", nil),
		apiError(423, courier.CodeCodeLocked, map[string]any{"retryAfterSeconds": 600}),
	)))
	_, err := me(client)
	first := failed(t, err)
	if first.Code != "SOMETHING_NEW" || first.StatusCode != 418 || first.IdempotencyKey != "" {
		t.Fatal(first)
	}
	_, err = me(client)
	if second := failed(t, err); second.RetryAfterSeconds == nil || *second.RetryAfterSeconds != 600 {
		t.Fatal(second)
	}
}

func TestAnAnswerThatIsNotFromTheAPIIsOneClearError(t *testing.T) {
	html := "<html>SECRET PAGE</html>"
	cases := []reply{
		{status: 502, body: html, headers: map[string]string{"X-Correlation-Id": "abc-12345", "Retry-After": "90"}},
		{status: 200, body: html},
		{status: 200, body: "null"},
		{status: 200, body: ""},
		{status: 200, body: `{"success":true}`},
		{status: 204, body: ""},
		{status: 404, body: map[string]any{"message": "SECRET PAGE"}},
		{status: 500, body: `"SECRET PAGE"`},
		{status: 400, body: map[string]any{"details": "SECRET PAGE"}},
		{status: 200, body: `{"data":"SECRET PAGE"}`}, // data of another shape
	}
	client := newClient(t, newStub(t, inTurn(cases...)), func(o *courier.Options) { o.MaxRetries = courier.Ptr(0) })
	for i, c := range cases {
		_, err := me(client)
		e := failed(t, err)
		if e.Code != courier.CodeUnexpectedResponse || e.StatusCode != c.status || strings.Contains(fmt.Sprintf("%+v %v", e, e), "SECRET PAGE") {
			t.Error(i, e)
		}
		if i == 0 && (e.CorrelationID != "abc-12345" || *e.RetryAfterSeconds != 90) {
			t.Error(e.CorrelationID)
		}
	}
}

func TestValuesANewerAPISendsAreGivenAsTheyAre(t *testing.T) {
	client := newClient(t, newStub(t, inTurn(
		ok(map[string]any{"object": "job", "id": jobID, "status": "TELEPORTED", "actions": []string{"BEAM_UP"}, "extra": map[string]any{"new": true}}),
		ok(map[string]any{"object": "parcel", "id": jobID}),
		ok(map[string]any{"items": []any{map[string]any{"id": "evt_1", "type": "job.teleported", "data": map[string]any{"object": map[string]any{"id": "x"}}}}}),
	)))
	answer, err := client.GetJob(context.Background(), jobID)
	if err != nil || answer.Job == nil || answer.Job.Status != "TELEPORTED" || answer.Job.Actions[0] != "BEAM_UP" || answer.Request != nil {
		t.Fatal(err, answer)
	}
	answer, err = client.GetJob(context.Background(), jobID)
	if err != nil || answer.Job != nil || answer.Request != nil || answer.Object != "parcel" || !bytes.Contains(answer.Raw, []byte(jobID)) {
		t.Fatal(err, answer)
	}
	events, err := client.ListPracticeEvents(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if unknown, is := events.Items[0].(*courier.UnknownEvent); !is || unknown.Type != "job.teleported" || len(unknown.Data) == 0 {
		t.Fatalf("%#v", events.Items[0])
	}
}

// ---------------------------------------------------- retries, idempotency

func TestAWriteIsSentAgainWithTheSameKeyAndBody(t *testing.T) {
	server := newStub(t, inTurn(
		reply{drop: true},
		apiError(503, courier.CodeServiceBusy, nil, now...),
		ok(map[string]any{"status": "ASSIGNED"}),
	))
	result, err := accept(newClient(t, server))
	if err != nil || result.Status != courier.AcceptJobResultStatusAssigned {
		t.Fatal(err, result)
	}
	requests := server.all()
	if len(requests) != 3 {
		t.Fatal(len(requests))
	}
	key := requests[0].header.Get("Idempotency-Key")
	for _, r := range requests {
		if r.header.Get("Idempotency-Key") != key || !bytes.Equal(r.body, requests[0].body) {
			t.Fatal("not the same")
		}
	}
	if len(key) != 36 || key[14] != '4' {
		t.Fatal("not a UUID:", key)
	}
}

func TestEachActionGetsItsOwnKeyAndAGivenKeyIsUsed(t *testing.T) {
	server := newStub(t, always(ok(map[string]any{})))
	client := newClient(t, server)
	for _, options := range [][]courier.WriteOption{nil, nil, {courier.WithIdempotencyKey("accept:42"), courier.WithCorrelationID("my-call-0001")}} {
		if _, err := accept(client, options...); err != nil {
			t.Fatal(err)
		}
	}
	requests := server.all()
	a, b, c := requests[0].header.Get("Idempotency-Key"), requests[1].header.Get("Idempotency-Key"), requests[2].header.Get("Idempotency-Key")
	if a == b || c != "accept:42" || requests[2].header.Get("X-Correlation-Id") != "my-call-0001" {
		t.Fatal(a, b, c)
	}
	for _, bad := range []courier.WriteOption{
		courier.WithIdempotencyKey(""), courier.WithIdempotencyKey("has space"), courier.WithIdempotencyKey(strings.Repeat("x", 256)),
		courier.WithIdempotencyKey("line\nbreak"), courier.WithIdempotencyKey("key\n"), courier.WithCorrelationID("a\nb"), courier.WithTimeout(0),
	} {
		var e *courier.CourierError
		if _, err := accept(client, bad); err == nil || errors.As(err, &e) {
			t.Error("not an argument error:", err)
		}
	}
	if len(server.all()) != 3 {
		t.Fatal("a refused call was sent")
	}
}

func TestTheRetryTable(t *testing.T) {
	for _, c := range []struct {
		status int
		code   courier.CourierErrorCode
		again  bool
	}{
		{0, courier.CodeConnectionFailed, true}, {0, courier.CodeRequestTimedOut, true},
		{429, courier.CodeRateLimited, true}, {429, courier.CodeUnexpectedResponse, true},
		{503, courier.CodeServiceBusy, true}, {500, courier.CodeInternalError, true},
		{409, courier.CodeIdempotencyRequestInProgress, true},
		{500, courier.CodeUnexpectedResponse, true}, {502, courier.CodeUnexpectedResponse, true},
		{503, courier.CodeUnexpectedResponse, true}, {504, courier.CodeUnexpectedResponse, true},
		{501, courier.CodeUnexpectedResponse, false}, {200, courier.CodeUnexpectedResponse, false}, {307, courier.CodeUnexpectedResponse, false},
		{503, courier.CodeCodeUnavailable, false}, {409, courier.CodeCodeUnavailable, false}, {503, "SOMETHING_NEW", false},
		{400, courier.CodeValidationFailed, false}, {401, courier.CodeAPIKeyInvalid, false}, {403, courier.CodeAPIKeyScopeRequired, false},
		{404, courier.CodeOfferNotFound, false}, {409, courier.CodeAlreadyAssigned, false}, {409, courier.CodeIdempotencyKeyReused, false},
		{422, courier.CodeTooFarFromStop, false}, {423, courier.CodeCodeLocked, false}, {413, courier.CodeUploadTooLarge, false},
	} {
		_, again := courier.RetryWait(&courier.CourierError{Code: c.code, StatusCode: c.status}, 0, 0)
		if again != c.again {
			t.Error(c.status, c.code, again)
		}
	}
}

func TestTheWait(t *testing.T) {
	for _, c := range []struct {
		after   *int
		retries int
		random  float64
		want    time.Duration
		again   bool
	}{
		{nil, 0, 0, 500 * time.Millisecond, true},
		{nil, 1, 0, time.Second, true},
		{courier.Ptr(0), 3, 0, 0, true},
		{courier.Ptr(10), 0, 0.25, 10250 * time.Millisecond, true},
		{courier.Ptr(10), 1, 0, 20 * time.Second, true},
		{courier.Ptr(40), 1, 0, 60 * time.Second, true},
		{courier.Ptr(60), 9, 0.5, 60500 * time.Millisecond, true},
		{courier.Ptr(61), 0, 0, 0, false},
	} {
		wait, again := courier.RetryWait(&courier.CourierError{Code: courier.CodeRateLimited, StatusCode: 429, RetryAfterSeconds: c.after}, c.retries, c.random)
		if wait != c.want || again != c.again {
			t.Error(c, wait, again)
		}
	}
}

func TestItStopsAfterMaxRetriesAndKeepsTheKey(t *testing.T) {
	for _, retries := range []*int{nil, courier.Ptr(0), courier.Ptr(4)} {
		server := newStub(t, always(apiError(429, courier.CodeRateLimited, map[string]any{"limit": "calls"}, now...)))
		_, err := accept(newClient(t, server, func(o *courier.Options) { o.MaxRetries = retries }))
		e := failed(t, err)
		want := 3
		if retries != nil {
			want = *retries + 1
		}
		if requests := server.all(); len(requests) != want || e.Details.Limit != "calls" || e.IdempotencyKey != requests[0].header.Get("Idempotency-Key") {
			t.Fatal(len(requests), want)
		}
	}
	// Positions have no Idempotency-Key, and are sent again all the same.
	server := newStub(t, inTurn(apiError(429, courier.CodeRateLimited, nil, now...), ok(map[string]any{})))
	if _, err := newClient(t, server).SendRiderLocations(context.Background(), courier.RiderLocationsRequest{}); err != nil || len(server.all()) != 2 {
		t.Fatal(err)
	}
	if server.all()[1].header.Get("Idempotency-Key") != "" {
		t.Fatal("a key on positions")
	}
}

func TestRetryAfterIsWaitedOut(t *testing.T) {
	server := newStub(t, inTurn(apiError(429, courier.CodeRateLimited, nil, "Retry-After", "1"), ok(map[string]any{})))
	client := newClient(t, server)
	start := time.Now()
	if _, err := me(client); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(start); waited < time.Second {
		t.Fatal(waited)
	}
}

func TestNoAnswerInTimeAndNoConnection(t *testing.T) {
	server := newStub(t, inTurn(reply{hang: true}, reply{drop: true}))
	client := newClient(t, server, func(o *courier.Options) { o.MaxRetries = courier.Ptr(0) })
	_, err := accept(client, courier.WithTimeout(50*time.Millisecond))
	late := failed(t, err)
	if late.Code != courier.CodeRequestTimedOut || late.StatusCode != 0 || late.IdempotencyKey != server.all()[0].header.Get("Idempotency-Key") || !strings.Contains(late.NextStep, "IdempotencyKey") {
		t.Fatal(late)
	}
	_, err = me(client)
	if lost := failed(t, err); lost.Code != courier.CodeConnectionFailed || strings.Contains(lost.NextStep, "IdempotencyKey") || strings.Contains(lost.Message, "http") {
		t.Fatal(lost)
	}
	refused, _ := courier.NewCourierClient(courier.Options{APIKey: testKey, BaseURL: "http://127.0.0.1:1", MaxRetries: courier.Ptr(0)})
	_, err = me(refused)
	if e := failed(t, err); e.Message != "Could not reach Waysdrop (ECONNREFUSED)." {
		t.Fatal(e.Message)
	}
	// The limit of the client, when the call names none.
	slow := newClient(t, newStub(t, always(reply{hang: true})), func(o *courier.Options) {
		o.Timeout, o.MaxRetries = 50*time.Millisecond, courier.Ptr(0)
	})
	if _, err = me(slow); !courier.IsCode(err, courier.CodeRequestTimedOut) {
		t.Fatal(err)
	}
}

func TestTheContextStopsTheCallAndTheWaitBetweenTries(t *testing.T) {
	before := runtime.NumGoroutine()
	server := newStub(t, inTurn(reply{hang: true}, apiError(429, courier.CodeRateLimited, nil, "Retry-After", "30")))
	transport := &http.Transport{}
	client := newClient(t, server, func(o *courier.Options) { o.HTTPClient = &http.Client{Transport: transport} })
	for i := 1; i <= 2; i++ { // during a call, then during a wait
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(60*time.Millisecond, cancel)
		start := time.Now()
		_, err := client.GetJob(ctx, jobID)
		if !errors.Is(err, context.Canceled) || time.Since(start) > 5*time.Second || len(server.all()) != i {
			t.Fatal(i, err, len(server.all()))
		}
	}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.GetJob(done, jobID); !errors.Is(err, context.Canceled) || len(server.all()) != 2 {
		t.Fatal(err)
	}
	short, cancelShort := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancelShort()
	if _, err := client.GetJob(short, jobID); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	// No goroutine of ours or of the connection is left.
	transport.CloseIdleConnections()
	for deadline := time.Now().Add(3 * time.Second); runtime.NumGoroutine() > before+3; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("goroutines left:", runtime.NumGoroutine()-before)
		}
	}
}

// ------------------------------------------------------------------ lists

func pageOf(cursor string, ids ...string) reply {
	items := []any{}
	for _, id := range ids {
		items = append(items, map[string]any{"id": id})
	}
	var next any
	if cursor != "" {
		next = cursor
	}
	return ok(map[string]any{"items": items, "page": map[string]any{"limit": 2, "nextCursor": next}})
}

func byCursor(request seen, _ int) reply {
	switch {
	case strings.Contains(request.rawQuery, "cursor=c2"):
		return pageOf("c3")
	case strings.Contains(request.rawQuery, "cursor=c3"):
		return pageOf("", "3")
	}
	return pageOf("c2", "1", "2")
}

func collect(list *courier.List[courier.Job]) (ids []string) {
	for list.Next() {
		ids = append(ids, list.Item().ID)
	}
	return ids
}

func TestAListGivesEveryItemWithTheSameFilters(t *testing.T) {
	server := newStub(t, byCursor)
	query := &courier.ListJobsQuery{State: courier.ListJobsQueryStatePast, Limit: 2}
	list := newClient(t, server).ListJobs(context.Background(), query)
	query.Limit = 50 // changed afterwards: the list keeps what it was given
	if len(server.all()) != 0 {
		t.Fatal("sent before use")
	}
	if ids := collect(list); !slices.Equal(ids, []string{"1", "2", "3"}) || list.Err() != nil || list.Next() {
		t.Fatal(ids, list.Err())
	}
	var queries []string
	for _, r := range server.all() {
		queries = append(queries, r.rawQuery)
	}
	want := []string{"limit=2&state=PAST", "cursor=c2&limit=2&state=PAST", "cursor=c3&limit=2&state=PAST"}
	if !slices.Equal(queries, want) {
		t.Fatal(queries)
	}
}

func TestAListGivesOnePageAndStopsEarly(t *testing.T) {
	server := newStub(t, byCursor)
	client := newClient(t, server)
	list := client.ListJobs(context.Background(), nil)
	page, err := list.Page()
	if err != nil || len(page.Items) != 2 || *page.Page.NextCursor != "c2" || server.all()[0].rawQuery != "" {
		t.Fatal(err, page)
	}
	if !list.Next() || list.Item().ID != "1" || len(server.all()) != 1 {
		t.Fatal("the first page was asked for twice")
	}
	third, err := client.ListJobs(context.Background(), &courier.ListJobsQuery{Cursor: "c3"}).Page()
	if err != nil || third.Items[0].ID != "3" || third.Page.NextCursor != nil {
		t.Fatal(err, third)
	}
}

func TestAListThatFailsSaysSoOnAnyPage(t *testing.T) {
	client := newClient(t, newStub(t, func(request seen, i int) reply {
		if i == 1 {
			return apiError(400, courier.CodeInvalidCursor, nil)
		}
		return byCursor(request, i)
	}))
	list := client.ListJobs(context.Background(), nil)
	if ids := collect(list); !slices.Equal(ids, []string{"1", "2"}) || !courier.IsCode(list.Err(), courier.CodeInvalidCursor) || list.Next() {
		t.Fatal(ids, list.Err())
	}
}

// ------------------------------------------------------------------ files

func TestAFileIsSentAgainWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private-name.jpg")
	data := []byte{0xff, 0xd8, 0xff, 0, 1, 2}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	server := newStub(t, func(_ seen, i int) reply {
		if i%2 == 1 {
			return ok(map[string]any{"imageUrl": "https://x"})
		}
		return apiError(503, courier.CodeServiceBusy, nil, now...)
	})
	client := newClient(t, server)
	files := []courier.CourierFile{courier.FileBytes(data), courier.FileReader(bytes.NewReader(data)), courier.FilePath(path)}
	for _, file := range files {
		if _, err := client.UploadVehiclePhoto(context.Background(), courier.UploadVehiclePhotoRequest{File: file}); err != nil {
			t.Fatal(err)
		}
	}
	requests := server.all()
	if len(requests) != 2*len(files) {
		t.Fatal(len(requests))
	}
	for i, r := range requests {
		if !bytes.Contains(r.body, data) || !bytes.Contains(r.body, []byte(`filename="image"`)) || bytes.Contains(r.body, []byte("private-name")) || !bytes.Equal(r.body, requests[i&^1].body) {
			t.Fatalf("request %d: %q", i, r.body)
		}
	}
}

type endless struct{ reads int }

func (e *endless) Read(p []byte) (int, error) {
	e.reads += len(p)
	return len(p), nil
}

func TestAFileTooBigMissingOrWrongIsNotSent(t *testing.T) {
	server := newStub(t, always(ok(map[string]any{})))
	client := newClient(t, server)
	upload := func(ctx context.Context, file courier.CourierFile) error {
		_, err := client.UploadVehiclePhoto(ctx, courier.UploadVehiclePhotoRequest{File: file})
		return err
	}
	stream := &endless{}
	for _, file := range []courier.CourierFile{courier.FileReader(stream), courier.FileBytes(make([]byte, 9<<20+1))} {
		e := failed(t, upload(context.Background(), file))
		if e.Code != courier.CodeUploadTooLarge || e.StatusCode != 0 || e.Operation != "uploadVehiclePhoto" {
			t.Fatal(e)
		}
	}
	if stream.reads != 9<<20+1 {
		t.Fatal("read", stream.reads)
	}
	if err := upload(context.Background(), courier.FilePath("/no/such/file.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	for _, file := range []courier.CourierFile{{}, courier.FileReader(nil), courier.FilePath("")} {
		if err := upload(context.Background(), file); err == nil || !strings.Contains(err.Error(), "File is missing") {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	slow := roundTripReader(func(p []byte) (int, error) { time.Sleep(5 * time.Millisecond); return 1, nil })
	if err := upload(ctx, courier.FileReader(slow)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if len(server.all()) != 0 {
		t.Fatal("sent")
	}
	if err := upload(context.Background(), courier.FileBytes(make([]byte, 9<<20))); err != nil {
		t.Fatal("9 MB exactly:", err)
	}
}

type roundTripReader func([]byte) (int, error)

func (f roundTripReader) Read(p []byte) (int, error) { return f(p) }

// ------------------------------------------------------------- what is sent

func TestAnOptionalIDCanBeSetOrCleared(t *testing.T) {
	server := newStub(t, always(ok(map[string]any{})))
	client := newClient(t, server)
	for _, body := range []courier.UpdateVehicleRequest{
		{Colour: courier.Ptr("")},
		{RiderID: courier.SetID(riderID)},
		{RiderID: courier.ClearID()},
	} {
		if _, err := client.UpdateVehicle(context.Background(), jobID, body); err != nil {
			t.Fatal(err)
		}
	}
	var bodies []string
	for _, r := range server.all() {
		bodies = append(bodies, string(r.body))
	}
	want := []string{`{"colour":""}`, `{"riderId":"` + riderID + `"}`, `{"riderId":null}`}
	if !slices.Equal(bodies, want) {
		t.Fatal(bodies)
	}
}
