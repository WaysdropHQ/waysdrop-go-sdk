package courier

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// call is one call, before it is sent.
type call struct {
	// operation is the operationId, for errors.
	operation string
	method    string
	// path is after /api/courier, with {} for each of ids.
	path  string
	ids   []string
	query url.Values
	json  any
	form  *upload
	// keyed: the API takes an Idempotency-Key for it.
	keyed bool
}

// request is a call ready to be sent, the same bytes on every try.
type request struct {
	operation, method, url string
	body                   []byte
	contentType            string
	correlationID          string
	idempotencyKey         string
	timeout                time.Duration
}

var (
	idPattern             = regexp.MustCompile(`\A[A-Za-z0-9_-]+\z`)
	idempotencyKeyPattern = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,255}\z`)
	correlationPattern    = regexp.MustCompile(`\A[\x21-\x7e]+\z`)
	retryAfterPattern     = regexp.MustCompile(`\A[0-9]{1,6}\z`)
)

// maxAnswer is far above the largest page: more is not from the courier API.
const maxAnswer = 32 << 20

// read is send for a call that changes nothing, or takes no Idempotency-Key.
func read[T any](ctx context.Context, c *CourierClient, cl call, options []RequestOption) (T, error) {
	return send[T](ctx, c, cl, asWrite(options))
}

// send sends a call, again when that is safe, and gives the answer's data.
func send[T any](ctx context.Context, c *CourierClient, cl call, options []WriteOption) (T, error) {
	var out T
	prepared, err := c.prepare(ctx, cl, options)
	if err != nil {
		return out, err
	}
	for retries := 0; ; retries++ {
		data, status, err := c.try(ctx, prepared)
		if err == nil {
			if json.Unmarshal(data, &out) != nil {
				failed := ownError(CodeUnexpectedResponse, "The answer does not match what this version of the SDK expects.", cl.operation, prepared.idempotencyKey)
				failed.StatusCode = status
				var zero T
				return zero, failed
			}
			return out, nil
		}
		var failed *CourierError
		if !errors.As(err, &failed) || retries >= c.maxRetries {
			return out, err
		}
		wait, again := retryWait(failed, retries, c.random())
		if !again {
			return out, err
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return out, ctx.Err()
		case <-timer.C:
		}
	}
}

// prepare checks the arguments and makes the URL, the key and the body once.
func (c *CourierClient) prepare(ctx context.Context, cl call, options []WriteOption) (*request, error) {
	if ctx == nil {
		return nil, argumentError("the context is nil")
	}
	path := cl.path
	for _, id := range cl.ids {
		// An empty id would reach another route, and ".." would climb out of this one.
		if !idPattern.MatchString(id) {
			return nil, argumentError("the id is missing or is not an id from the courier API. Is it a rider who has not accepted the invitation yet? Then ID is nil")
		}
		path = strings.Replace(path, "{}", id, 1)
	}
	var chosen callOptions
	for _, option := range options {
		if option != nil {
			option.apply(&chosen)
		}
	}
	r := &request{operation: cl.operation, method: cl.method, timeout: c.timeout, correlationID: chosen.correlationID}
	if chosen.timeout != nil {
		if *chosen.timeout <= 0 {
			return nil, argumentError("WithTimeout needs a time above 0")
		}
		r.timeout = *chosen.timeout
	}
	if r.correlationID != "" && !correlationPattern.MatchString(r.correlationID) {
		return nil, argumentError("the correlation id must be plain text without spaces. A UUID is best")
	}
	if cl.keyed {
		if chosen.idempotencyKey != nil {
			r.idempotencyKey = *chosen.idempotencyKey
		} else {
			key, err := newUUID()
			if err != nil {
				return nil, err
			}
			r.idempotencyKey = key
		}
		if !idempotencyKeyPattern.MatchString(r.idempotencyKey) {
			return nil, argumentError("the idempotency key must be 1-255 characters of letters, digits and _ . : -")
		}
	}
	r.url = c.baseURL + "/api/courier" + path
	if query := cl.query.Encode(); query != "" {
		r.url += "?" + query
	}
	switch {
	case cl.form != nil:
		body, contentType, err := cl.form.encode(ctx, cl.operation)
		if err != nil {
			return nil, err
		}
		r.body, r.contentType = body, contentType
	case cl.json != nil:
		body, err := json.Marshal(cl.json)
		if err != nil {
			return nil, fmt.Errorf("waysdrop/courier: the body cannot be written as JSON: %w", err)
		}
		r.body, r.contentType = body, "application/json"
	}
	return r, ctx.Err()
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// try sends the request once. It gives the answer's data and status, the
// context's error when the caller stopped, or a *CourierError.
func (c *CourierClient) try(ctx context.Context, r *request) (json.RawMessage, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	limited, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	var body io.Reader
	if r.body != nil {
		body = bytes.NewReader(r.body)
	}
	req, err := http.NewRequestWithContext(limited, r.method, r.url, body)
	if err != nil {
		return nil, 0, argumentError("the call cannot be made into a request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("api-key", c.key.reveal())
	if r.correlationID != "" {
		req.Header.Set("X-Correlation-Id", r.correlationID)
	}
	if r.idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", r.idempotencyKey)
	}
	if r.contentType != "" {
		req.Header.Set("Content-Type", r.contentType)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, 0, noAnswer(ctx, limited, err, r)
	}
	defer res.Body.Close()
	text, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return nil, 0, noAnswer(ctx, limited, err, r)
	}
	data, failed := open(res, text, r)
	if failed != nil {
		return nil, res.StatusCode, failed
	}
	return data, res.StatusCode, nil
}

// noAnswer is the error for a call that got no whole answer. It repeats
// nothing of the network error, whose text may hold the request.
func noAnswer(ctx, limited context.Context, err error, r *request) error {
	if stopped := ctx.Err(); stopped != nil {
		return stopped
	}
	var timeout net.Error
	if limited.Err() != nil || errors.Is(err, os.ErrDeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
		return ownError(CodeRequestTimedOut, "No answer in time.", r.operation, r.idempotencyKey)
	}
	return ownError(CodeConnectionFailed, "Could not reach Waysdrop"+networkCode(err)+".", r.operation, r.idempotencyKey)
}

// networkCode names a network failure with one of a few fixed words, or none.
func networkCode(err error) string {
	var dns *net.DNSError
	switch {
	case errors.As(err, &dns):
		return " (ENOTFOUND)"
	case errors.Is(err, syscall.ECONNREFUSED):
		return " (ECONNREFUSED)"
	case errors.Is(err, syscall.ECONNRESET):
		return " (ECONNRESET)"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return " (CUT_OFF)"
	}
	return ""
}

// open gives the data of a success answer, or the error the answer stands for.
func open(res *http.Response, text []byte, r *request) (json.RawMessage, *CourierError) {
	var body map[string]json.RawMessage
	if len(text) > maxAnswer || json.Unmarshal(text, &body) != nil {
		body = nil
	}
	success := res.StatusCode >= 200 && res.StatusCode < 300
	if data, ok := body["data"]; success && ok {
		return data, nil
	}
	var details map[string]json.RawMessage
	var code CourierErrorCode
	if !success && json.Unmarshal(body["details"], &details) == nil {
		_ = json.Unmarshal(details["code"], &code)
	}
	wait := retryAfter(res.Header.Get("Retry-After"))
	correlationID := res.Header.Get("X-Correlation-Id")
	if code == "" {
		// Its text is not repeated: we don't know who wrote it.
		message := "The answer (status " + strconv.Itoa(res.StatusCode) + ") is not from the courier API."
		if res.StatusCode >= 300 && res.StatusCode < 400 {
			message = "The answer is a redirect (status " + strconv.Itoa(res.StatusCode) + "). It is not followed, because your key would go along."
		}
		failed := ownError(CodeUnexpectedResponse, message, r.operation, r.idempotencyKey)
		failed.StatusCode, failed.CorrelationID, failed.RetryAfterSeconds = res.StatusCode, correlationID, wait
		return nil, failed
	}
	failed := &CourierError{
		Code:              code,
		Message:           "This did not work.",
		NextStep:          "See the error's code in the documentation.",
		StatusCode:        res.StatusCode,
		Details:           readDetails(details),
		CorrelationID:     correlationID,
		RetryAfterSeconds: wait,
		IdempotencyKey:    r.idempotencyKey,
		Operation:         r.operation,
	}
	textInto(body["message"], &failed.Message)
	textInto(body["correlationId"], &failed.CorrelationID)
	textInto(details["nextStep"], &failed.NextStep)
	if failed.RetryAfterSeconds == nil {
		failed.RetryAfterSeconds = failed.Details.RetryAfterSeconds
	}
	return nil, failed
}

// textInto replaces *into when raw is a text that is not empty.
func textInto(raw json.RawMessage, into *string) {
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		*into = s
	}
}

// retryAfter reads a delta-seconds Retry-After; HTTP dates are ignored.
func retryAfter(header string) *int {
	header = strings.TrimSpace(header)
	if !retryAfterPattern.MatchString(header) {
		return nil
	}
	seconds, err := strconv.Atoi(header)
	if err != nil {
		return nil
	}
	return &seconds
}

const (
	// longestWait is the most we wait between two tries. A longer Retry-After is yours to plan.
	longestWait = 60.0
	// firstWait is the first wait when Waysdrop named none.
	firstWait = 0.5
)

// sentAgain are the codes after which the same call may be sent once more.
var sentAgain = map[CourierErrorCode]bool{
	CodeConnectionFailed:             true,
	CodeRequestTimedOut:              true,
	CodeServiceBusy:                  true,
	CodeInternalError:                true,
	CodeIdempotencyRequestInProgress: true,
}

// retryWait is how long to wait before the same call is sent again; false when
// it must not be. Sent again: no answer, no answer in time, 429, a server that
// failed or was busy, and our own first try that is still being handled. The
// key makes that safe. Never by status alone: CODE_UNAVAILABLE needs a new
// code from the receiver, and the old one would count as a wrong guess.
//
// The wait is Retry-After (or half a second), doubled for each retry before
// this one, plus random (below 1) seconds so that servers don't come back
// together.
func retryWait(e *CourierError, retriesDone int, random float64) (time.Duration, bool) {
	// With these statuses and no code of ours, something in front of the API answered.
	gateway := e.Code == CodeUnexpectedResponse && (e.StatusCode == 500 || (e.StatusCode >= 502 && e.StatusCode <= 504))
	if !sentAgain[e.Code] && e.StatusCode != http.StatusTooManyRequests && !gateway {
		return 0, false
	}
	first := firstWait
	if e.RetryAfterSeconds != nil {
		first = float64(*e.RetryAfterSeconds)
	}
	if first > longestWait {
		return 0, false
	}
	seconds := math.Min(first*math.Pow(2, float64(retriesDone)), longestWait) + random
	return time.Duration(seconds * float64(time.Second)), true
}
