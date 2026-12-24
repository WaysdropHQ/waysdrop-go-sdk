package courier

import (
	"encoding/json"
	"fmt"

	waysdrop "github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

// The signature check of a webhook, the same one the whole SDK uses.
type (
	// VerifyWebhookV2Options change the check: ToleranceSeconds (300 when nil) and Now.
	VerifyWebhookV2Options = waysdrop.VerifyWebhookV2Options
	// WebhookSignatureError: the webhook did not come from Waysdrop, or is too
	// old. Answer 400 and do nothing with it. Get it with errors.As.
	WebhookSignatureError = waysdrop.WebhookSignatureError
	// WebhookSignatureErrorReason says why a webhook was refused.
	WebhookSignatureErrorReason = waysdrop.WebhookSignatureErrorReason
	// EventAccount is the Waysdrop account your webhook address belongs to.
	EventAccount = waysdrop.WebhookAccount
)

// WebhookV2SignatureHeader is the request header that carries the signature.
const WebhookV2SignatureHeader = waysdrop.WebhookV2SignatureHeader

// The six reasons a webhook is refused.
const (
	ReasonMissingHeader           = waysdrop.ReasonMissingHeader
	ReasonNoSecrets               = waysdrop.ReasonNoSecrets
	ReasonMalformedHeader         = waysdrop.ReasonMalformedHeader
	ReasonTimestampOutOfTolerance = waysdrop.ReasonTimestampOutOfTolerance
	ReasonSignatureMismatch       = waysdrop.ReasonSignatureMismatch
	ReasonInvalidJSON             = waysdrop.ReasonInvalidJSON
)

// CourierEventType is what happened. The known ones are the Event... constants.
type CourierEventType string

// EventEnvelope is what every event has around its data.
type EventEnvelope struct {
	// ID is "evt_" and a UUID. The same event can come twice, with the same ID:
	// skip one you have handled.
	ID string `json:"id"`
	// Type is what happened.
	Type CourierEventType `json:"type"`
	// APIVersion is the shape of the body.
	APIVersion string `json:"apiVersion"`
	// CreatedAt is when it happened (UTC, ISO 8601).
	CreatedAt string `json:"createdAt"`
	// Livemode is true for a real job and false for a practice job. A "ping"
	// follows the address: true when sent to a live one.
	Livemode bool `json:"livemode"`
	// Account is the Waysdrop account your webhook address belongs to.
	Account EventAccount `json:"account"`
	// Sequence goes up for each job, rider or vehicle (data.object.id). Skip an
	// event lower than the last one you used. It can jump.
	Sequence int64 `json:"sequence"`
}

// Envelope is the event's envelope, without a type switch.
func (e EventEnvelope) Envelope() EventEnvelope { return e }

func (EventEnvelope) courierEvent() {}

// CourierEvent is one event. Switch on its type, and always have a default:
// new types can appear.
//
//	switch e := event.(type) {
//	case *courier.JobRequestedEvent:
//		offers := e.Data.Object.Offers
//	case *courier.JobCancelledEvent:
//		stop(e.Data.Object.ID)
//	default: // *courier.UnknownEvent: do nothing with it
//	}
//
// Events carry ids and states, never customer details: read the job with
// GetJob and work with that.
type CourierEvent interface {
	Envelope() EventEnvelope
	courierEvent()
}

// UnknownEvent is an event this version of the SDK does not know, such as the
// "ping" of the website's test button. Answer it with a 2xx too.
type UnknownEvent struct {
	EventEnvelope
	// Data is the event's data, as it came.
	Data json.RawMessage `json:"data"`
}

// CourierEvents is a list of events.
type CourierEvents []CourierEvent

// UnmarshalJSON reads each event into its type.
func (e *CourierEvents) UnmarshalJSON(raw []byte) error {
	var items []struct {
		EventEnvelope
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return err
	}
	out := make(CourierEvents, len(items))
	for i, item := range items {
		event, err := typedEvent(item.EventEnvelope, item.Data)
		if err != nil {
			return err
		}
		out[i] = event
	}
	*e = out
	return nil
}

func typedEvent(envelope EventEnvelope, data json.RawMessage) (CourierEvent, error) {
	event, err := decodeEvent(envelope, data)
	if err != nil {
		return nil, fmt.Errorf("waysdrop/courier: the %s event does not match this version of the SDK: %w", envelope.Type, err)
	}
	if event == nil {
		return &UnknownEvent{EventEnvelope: envelope, Data: data}, nil
	}
	return event, nil
}

// ConstructCourierEvent checks that a webhook came from Waysdrop, and gives
// you the event. It needs no client and no API key.
//
//   - rawBody: the bytes of the request exactly as they arrived (io.ReadAll of
//     the request's body). A body you decoded and wrote again does not match.
//   - signatureHeader: the Waysdrop-Signature header.
//   - secrets: the secret of this webhook address (whsec_...). While you
//     replace it, pass the new one and the old one; empty ones are skipped.
//   - options: nil, unless you change the 300 seconds or the clock.
//
// A *WebhookSignatureError means it did not come from Waysdrop, or is more
// than 5 minutes old: answer with status 400 and do nothing with it.
func ConstructCourierEvent(rawBody []byte, signatureHeader string, secrets []string, options *VerifyWebhookV2Options) (CourierEvent, error) {
	verified, err := waysdrop.ConstructWebhookEventV2(rawBody, signatureHeader, secrets, options)
	if err != nil {
		return nil, err
	}
	return typedEvent(EventEnvelope{
		ID:         verified.ID,
		Type:       CourierEventType(verified.Type),
		APIVersion: verified.APIVersion,
		CreatedAt:  verified.CreatedAt,
		Livemode:   verified.Livemode,
		Account:    verified.Account,
		Sequence:   verified.Sequence,
	}, verified.Data)
}
