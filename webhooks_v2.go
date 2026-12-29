package waysdrop

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Webhooks v2 signature verification. The header is
// "Waysdrop-Signature: t=<unix seconds>,v1=<hex>[,v1=<hex>]" where each v1 is
// lowercase hex HMAC-SHA256(key = your endpoint secret "whsec_…", message =
// t + "." + rawBody). Verify the RAW request body, never a re-serialised one.
// Legacy endpoints (x-waysdrop-signature) keep using VerifySignature.

// WebhookV2SignatureHeader is the request header that carries the v2 signature.
const WebhookV2SignatureHeader = "Waysdrop-Signature"

// WebhookV2DefaultToleranceSeconds is the default allowed clock difference.
const WebhookV2DefaultToleranceSeconds int64 = 300

// WebhookSignatureErrorReason says why a v2 webhook was refused. The same six
// codes in every Waysdrop SDK, listed in the order the checks run.
type WebhookSignatureErrorReason string

const (
	ReasonMissingHeader           WebhookSignatureErrorReason = "MISSING_HEADER"
	ReasonNoSecrets               WebhookSignatureErrorReason = "NO_SECRETS"
	ReasonMalformedHeader         WebhookSignatureErrorReason = "MALFORMED_HEADER"
	ReasonTimestampOutOfTolerance WebhookSignatureErrorReason = "TIMESTAMP_OUT_OF_TOLERANCE"
	ReasonSignatureMismatch       WebhookSignatureErrorReason = "SIGNATURE_MISMATCH"
	ReasonInvalidJSON             WebhookSignatureErrorReason = "INVALID_JSON"
)

var webhookSignatureErrorMessages = map[WebhookSignatureErrorReason]string{
	ReasonMissingHeader:           "The Waysdrop-Signature header is missing or empty",
	ReasonNoSecrets:               "No webhook signing secret is configured",
	ReasonMalformedHeader:         "The Waysdrop-Signature header is malformed",
	ReasonTimestampOutOfTolerance: "The webhook timestamp is outside the allowed tolerance",
	ReasonSignatureMismatch:       "No signature in the header matches the body for any configured secret",
	ReasonInvalidJSON:             "The signed webhook body is not valid JSON",
}

// WebhookSignatureError means a v2 webhook was refused: answer the request
// with 400 (or 401) and do not act on it. Check it with errors.As. The message
// never contains the body, the header or a secret.
type WebhookSignatureError struct {
	Reason WebhookSignatureErrorReason
}

func (e *WebhookSignatureError) Error() string {
	return "waysdrop: " + webhookSignatureErrorMessages[e.Reason]
}

// IsWebhookSignatureError reports whether err is a *WebhookSignatureError with
// this reason.
func IsWebhookSignatureError(err error, reason WebhookSignatureErrorReason) bool {
	var sigErr *WebhookSignatureError
	return errors.As(err, &sigErr) && sigErr.Reason == reason
}

// VerifyWebhookV2Options are optional. The zero value (or nil) is the default
// tolerance and the real clock.
type VerifyWebhookV2Options struct {
	// ToleranceSeconds is the allowed |now - t|, inclusive. Nil means 300.
	// A negative value is an argument error, not a refusal.
	ToleranceSeconds *int64
	// Now returns the current time in unix SECONDS (not milliseconds). For tests.
	Now func() int64
}

const (
	webhookV2MaxHeaderLength = 1024
	webhookV2MaxSignatures   = 8
	webhookV2MaxTimestampLen = 12
	webhookV2SignatureLen    = sha256.Size
)

type webhookV2Header struct {
	timestamp     int64
	timestampText string
	signatures    [][]byte
}

func isASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// decodeV1 returns the 32 bytes of a v1 value that is exactly 64 lowercase hex.
func decodeV1(s string) ([]byte, bool) {
	if len(s) != 2*webhookV2SignatureLen {
		return nil, false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return nil, false
		}
	}
	b, err := hex.DecodeString(s)
	return b, err == nil
}

// parseWebhookV2Header reads t=<1-12 digits>,v1=<64 lowercase hex>[,v1=...].
// Unknown keys (a future v2=) and v1 values that are not 64 lowercase hex are
// skipped; at most the first 8 usable v1 values are kept. Nothing is trimmed.
// A header over 1024 bytes or with any non-ASCII byte, a part without a key, a
// repeated or bad t, no t, or no usable v1 is malformed. O(header length).
func parseWebhookV2Header(header string) (webhookV2Header, error) {
	malformed := &WebhookSignatureError{Reason: ReasonMalformedHeader}
	if len(header) > webhookV2MaxHeaderLength || !isASCII(header) {
		return webhookV2Header{}, malformed
	}
	var out webhookV2Header
	hasT := false
	for _, part := range strings.Split(header, ",") {
		eq := strings.IndexByte(part, '=')
		if eq < 1 {
			return webhookV2Header{}, malformed
		}
		key, value := part[:eq], part[eq+1:]
		switch key {
		case "t":
			if hasT || len(value) > webhookV2MaxTimestampLen || !isASCIIDigits(value) {
				return webhookV2Header{}, malformed
			}
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return webhookV2Header{}, malformed
			}
			hasT, out.timestamp, out.timestampText = true, n, value
		case "v1":
			if len(out.signatures) < webhookV2MaxSignatures {
				if sig, ok := decodeV1(value); ok {
					out.signatures = append(out.signatures, sig)
				}
			}
		}
	}
	if !hasT || len(out.signatures) == 0 {
		return webhookV2Header{}, malformed
	}
	return out, nil
}

// absDiff is |a - b| as a uint64, which cannot overflow for any int64 pair.
func absDiff(a, b int64) uint64 {
	if a >= b {
		return uint64(a) - uint64(b)
	}
	return uint64(b) - uint64(a)
}

// VerifyWebhookV2 verifies the Waysdrop-Signature header of a v2 webhook
// against the RAW request body. It returns nil only when a v1 signature
// matches one of secrets and t is within tolerance; otherwise a
// *WebhookSignatureError (use errors.As). Pass every live secret during a
// rotation (current and previous); empty entries are skipped. Invalid options
// (a negative tolerance) return a plain error, never nil.
//
// Every secret is compared with every v1 signature in constant time with no
// early exit. O(S*V + S*len(rawBody)) for S secrets and V <= 8 signatures.
func VerifyWebhookV2(rawBody []byte, header string, secrets []string, opts *VerifyWebhookV2Options) error {
	if header == "" {
		return &WebhookSignatureError{Reason: ReasonMissingHeader}
	}
	usable := make([]string, 0, len(secrets))
	for _, s := range secrets {
		if s != "" {
			usable = append(usable, s)
		}
	}
	if len(usable) == 0 {
		return &WebhookSignatureError{Reason: ReasonNoSecrets}
	}
	parsed, err := parseWebhookV2Header(header)
	if err != nil {
		return err
	}

	tolerance := WebhookV2DefaultToleranceSeconds
	now := time.Now().Unix()
	if opts != nil {
		if opts.ToleranceSeconds != nil {
			tolerance = *opts.ToleranceSeconds
		}
		if opts.Now != nil {
			now = opts.Now()
		}
	}
	if tolerance < 0 {
		return errors.New("waysdrop: ToleranceSeconds must be >= 0")
	}
	if absDiff(now, parsed.timestamp) > uint64(tolerance) {
		return &WebhookSignatureError{Reason: ReasonTimestampOutOfTolerance}
	}

	// The MAC covers the t digits exactly as sent, not a re-formatted integer.
	prefix := []byte(parsed.timestampText + ".")
	matched := false
	for _, secret := range usable {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(prefix)
		mac.Write(rawBody)
		expected := mac.Sum(nil)
		for _, sig := range parsed.signatures {
			if hmac.Equal(expected, sig) {
				matched = true
			}
		}
	}
	if !matched {
		return &WebhookSignatureError{Reason: ReasonSignatureMismatch}
	}
	return nil
}

// WebhookEventV2 is a verified v2 event. Data holds the event's own JSON
// ({"object": {...}, "previous": {...}}); read data.object.object to see its
// kind and decode it into your own type (Storefront events:
// ParseStorefrontWebhookEvent). Type is not checked against a list: Waysdrop
// adds types over time, so keep a default branch when you switch on it.
// Dedupe on ID; drop an event whose Sequence is lower than one already applied
// for the same data.object.object + data.object.id.
//
// total (order.*) and amount (payment.*) are in US dollars. charge is what the
// shopper paid, or got back on a refund, in their currency; it can be null on an
// old order.
type WebhookEventV2 struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	APIVersion string          `json:"apiVersion"`
	CreatedAt  string          `json:"createdAt"`
	Livemode   bool            `json:"livemode"`
	Account    WebhookAccount  `json:"account"`
	Sequence   int64           `json:"sequence"`
	Data       json.RawMessage `json:"data"`
}

// WebhookAccount is the account an event belongs to.
type WebhookAccount struct {
	ID string `json:"id"`
}

// DeliveryMethod is who brings a delivery: data.object.method of a delivery.*
// event. With DeliveryMethodStore the store brings the order itself: courier is
// null and delivery.assigned is not sent. It is null on a store order not
// accepted yet, one the shopper collects, or one from before this field: decode
// it into a *DeliveryMethod. The list can grow.
type DeliveryMethod string

// The DeliveryMethod values known today.
const (
	DeliveryMethodCourier   DeliveryMethod = "courier"
	DeliveryMethodWarehouse DeliveryMethod = "warehouse"
	DeliveryMethodStore     DeliveryMethod = "store"
)

// ConstructWebhookEventV2 verifies the signature (as VerifyWebhookV2), then
// parses the body as a WebhookEventV2. A signed body that is not JSON is
// ReasonInvalidJSON. Signature is always checked first.
func ConstructWebhookEventV2(rawBody []byte, header string, secrets []string, opts *VerifyWebhookV2Options) (*WebhookEventV2, error) {
	if err := VerifyWebhookV2(rawBody, header, secrets, opts); err != nil {
		return nil, err
	}
	// encoding/json replaces invalid UTF-8 instead of failing, so check it first.
	var event WebhookEventV2
	if !utf8.Valid(rawBody) || json.Unmarshal(rawBody, &event) != nil {
		return nil, &WebhookSignatureError{Reason: ReasonInvalidJSON}
	}
	return &event, nil
}
