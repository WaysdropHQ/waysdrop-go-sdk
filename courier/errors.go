package courier

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// CourierErrorCode is the stable name of a problem. The API's codes are the
// Code... constants; new ones can appear.
type CourierErrorCode string

// Codes of the SDK itself, for when there is no answer of the API.
const (
	// CodeConnectionFailed: Waysdrop could not be reached, or the connection
	// was cut off.
	CodeConnectionFailed CourierErrorCode = "CONNECTION_FAILED"
	// CodeRequestTimedOut: no answer within the time limit of one try.
	CodeRequestTimedOut CourierErrorCode = "REQUEST_TIMED_OUT"
	// CodeUnexpectedResponse: an answer that is not from the courier API, for
	// example a proxy's error page or a redirect.
	CodeUnexpectedResponse CourierErrorCode = "UNEXPECTED_RESPONSE"
)

// CourierErrorCodeInfo says what a code of the API means and what to do.
type CourierErrorCodeInfo struct {
	// Status is the HTTP status the code comes with.
	Status int
	// Meaning is what happened.
	Meaning string
	// NextStep is what to do about it.
	NextStep string
}

var ownNextStep = map[CourierErrorCode]string{
	CodeConnectionFailed:   "Check your network, then make the call again.",
	CodeRequestTimedOut:    "Make the call again, or give it a longer time limit (courier.WithTimeout).",
	CodeUnexpectedResponse: "Check BaseURL and any proxy in between. If they are right, try again later.",
}

// CourierErrorDetails is more about an error, for your code. Which fields are
// set depends on the Code: see the comment on each code.
type CourierErrorDetails struct {
	// Errors: VALIDATION_FAILED, one entry for each bad field.
	Errors []FieldError
	// Field: STOPS_INVALID_INPUT, the bad field.
	Field string
	// Reason is a finer reason, for example a RiderIneligibleReason with
	// RIDER_NOT_ELIGIBLE.
	Reason string
	// Refusal: STOP_TRANSITION_CONFLICT, why a drop-off can't be failed yet.
	Refusal StopFailRefusal
	// CanFailAt: STOP_TRANSITION_CONFLICT, when the stop can be failed.
	CanFailAt string
	// GraceEndsAt: STOP_TRANSITION_CONFLICT, when the last wait ends.
	GraceEndsAt string
	// AttemptsLeft: CODE_INVALID, tries left. Nil when no code was sent.
	AttemptsLeft *int
	// RetryAfterSeconds: CODE_LOCKED, RATE_LIMITED and SERVICE_BUSY, how long to wait.
	RetryAfterSeconds *int
	// DistanceM: TOO_FAR_FROM_STOP, how far the rider is, in metres.
	DistanceM *float64
	// RiderID: JOB_RIDER_CHANGED, who has the job now. It can be empty: read the job.
	RiderID string
	// Scope: API_KEY_SCOPE_REQUIRED, the permission the key lacks.
	Scope CourierScope
	// KeyScopes: API_KEY_SCOPE_REQUIRED, the permissions the key has.
	KeyScopes []CourierScope
	// Limit: RATE_LIMITED, which limit.
	Limit string
	// Max: RATE_LIMITED, the most it allows.
	Max *int
	// All is every field of the answer's details, also those this version does
	// not know. Nil when there was no answer of the API.
	All map[string]any
}

// readDetails fills the fields one by one: a value of an unexpected kind
// leaves its field empty, and never loses the error.
func readDetails(raw map[string]json.RawMessage) CourierErrorDetails {
	var d CourierErrorDetails
	d.All = make(map[string]any, len(raw))
	for name, value := range raw {
		var v any
		if json.Unmarshal(value, &v) == nil {
			d.All[name] = v
		}
	}
	readField(raw, "errors", &d.Errors)
	readField(raw, "field", &d.Field)
	readField(raw, "reason", &d.Reason)
	readField(raw, "refusal", &d.Refusal)
	readField(raw, "canFailAt", &d.CanFailAt)
	readField(raw, "graceEndsAt", &d.GraceEndsAt)
	readField(raw, "attemptsLeft", &d.AttemptsLeft)
	readField(raw, "retryAfterSeconds", &d.RetryAfterSeconds)
	readField(raw, "distanceM", &d.DistanceM)
	readField(raw, "riderId", &d.RiderID)
	readField(raw, "scope", &d.Scope)
	readField(raw, "keyScopes", &d.KeyScopes)
	readField(raw, "limit", &d.Limit)
	readField(raw, "max", &d.Max)
	return d
}

// readField sets *into when the field has the expected kind. Unmarshalling into it
// directly would leave a zero behind for a value of another kind.
func readField[T any](raw map[string]json.RawMessage, name string, into *T) {
	var value T
	if text, ok := raw[name]; ok && json.Unmarshal(text, &value) == nil {
		*into = value
	}
}

// CourierError is a call that did not work. Get it with errors.As and switch
// on Code, never on Message; for a code you don't know, go by StatusCode.
//
//	var failed *courier.CourierError
//	if errors.As(err, &failed) {
//		log.Println(failed.Code, failed.NextStep, failed.CorrelationID)
//	}
//
// It never contains your API key. A mistake in the call itself, such as an
// empty id, is a plain error instead, before anything is sent. A call stopped
// by its context gives the context's error.
type CourierError struct {
	// Code is the stable name of the problem. New ones can appear.
	Code CourierErrorCode
	// Message is what went wrong, for people.
	Message string
	// NextStep is what to do now, in a sentence for you and your team.
	NextStep string
	// StatusCode is the HTTP status. 0 when there was no answer.
	StatusCode int
	// Details is more about it, for your code.
	Details CourierErrorDetails
	// CorrelationID is the id of this call. Log it, and send it to Waysdrop
	// support. Empty when there was no answer.
	CorrelationID string
	// RetryAfterSeconds is how long to wait before you try again. Nil when
	// Waysdrop didn't say.
	RetryAfterSeconds *int
	// IdempotencyKey is the key this write was sent with, also when the client
	// made it. Send it again to repeat the same action safely. Empty for a call
	// that has none.
	IdempotencyKey string
	// Operation is the API operation you called, such as acceptJob (the method AcceptJob).
	Operation string
}

// Error is the operation, the message, the code and the status.
func (e *CourierError) Error() string {
	var b strings.Builder
	b.WriteString("waysdrop/courier: " + e.Operation + ": " + e.Message + " (" + string(e.Code))
	if e.StatusCode != 0 {
		b.WriteString(", status " + strconv.Itoa(e.StatusCode))
	}
	b.WriteString(")")
	return b.String()
}

// IsCode reports whether err is a *CourierError with this code.
func IsCode(err error, code CourierErrorCode) bool {
	var failed *CourierError
	return errors.As(err, &failed) && failed.Code == code
}

// ownError is an error with one of the SDK's own codes.
func ownError(code CourierErrorCode, message, operation, idempotencyKey string) *CourierError {
	next := ownNextStep[code]
	if idempotencyKey != "" {
		next += " The action may have happened: pass this error's IdempotencyKey to courier.WithIdempotencyKey and nothing happens twice."
	}
	return &CourierError{Code: code, Message: message, NextStep: next, Operation: operation, IdempotencyKey: idempotencyKey}
}

// argumentError is a mistake in the call: nothing was sent.
func argumentError(message string) error { return errors.New("waysdrop/courier: " + message) }
