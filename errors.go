package waysdrop

import (
	"errors"
	"regexp"
	"strconv"
	"time"
)

// DropCodeUnreachable is the details.reason of RECIPIENT_PHONE_REQUIRED.
const DropCodeUnreachable = "DROP_CODE_UNREACHABLE"

// correlationHeader carries the id of a call, in both directions.
const correlationHeader = "X-Correlation-Id"

// FieldError is one problem of a VALIDATION_FAILED.
type FieldError struct {
	// Field is the path from the top of the body, query or URL: items.0.quantity.
	Field string `json:"field"`
	// Message is what the field must be, in English.
	Message string `json:"message"`
}

// fieldErrorsOf reads the list of wrong fields, without anything that is not a field and
// a message. It never fails: a bad entry must not lose the error. O(n).
func fieldErrorsOf(value any) []FieldError {
	entries, _ := value.([]any)
	out := make([]FieldError, 0, len(entries))
	for _, entry := range entries {
		object, _ := entry.(map[string]any)
		field, hasField := object["field"].(string)
		message, hasMessage := object["message"].(string)
		if hasField && hasMessage {
			out = append(out, FieldError{Field: field, Message: message})
		}
	}
	return out
}

// CommonErrorStatus lists the details.code values any /api/* call can return,
// with their HTTP status: the request can't be read, the key is refused, a
// limit is reached, or Waysdrop is busy. (*Error).NextStep says what to do
// about a refused key, a limit, SERVICE_BUSY and MAINTENANCE. The SDK does not
// retry: when you send again, never do it for a 400, 413 or 415. On
// client.Webhooks these codes are in (*Error).Reason instead: see
// WebhookErrorStatus.
var CommonErrorStatus = map[string]int{
	// A field is wrong: see (*Error).FieldErrors.
	"VALIDATION_FAILED":         400,
	"API_KEY_MISSING":           401,
	"API_KEY_WRONG_HEADER":      401,
	"API_KEY_MALFORMED":         401,
	"API_KEY_WRONG_TYPE":        401,
	"API_KEY_INVALID":           401,
	"API_KEY_WRONG_ENVIRONMENT": 401,
	"API_KEY_IP_NOT_ALLOWED":    401,
	"API_BILLING_UNPAID":        402,
	"API_KEY_INACTIVE":          403,
	"API_KEY_EXPIRED":           403,
	// Waysdrop suspended a store of this account: contact support. The same key
	// works again afterwards.
	"API_KEY_STORE_SUSPENDED":    403,
	"API_KEY_ORIGIN_NOT_ALLOWED": 403,
	// 401 on a route that takes no public key at all.
	"API_KEY_PUBLIC_NOT_ALLOWED": 403,
	"API_KEY_ROUTE_NOT_ALLOWED":  403,
	"SECRET_KEY_IN_BROWSER":      403,
	// JSON over 5 MB. Sending it again does not help.
	"PAYLOAD_TOO_LARGE": 413,
	// A character set or encoding we don't take. Sending it again does not help.
	"UNSUPPORTED_MEDIA_TYPE": 415,
	"QUOTA_EXCEEDED":         429,
	"RATE_LIMITED":           429,
	// Maintenance, or read-only for calls that change something. Nothing was
	// done: send it again after (*Error).RetryAfter, with the same idempotency key.
	"MAINTENANCE": 503,
	// The problem is on our side. Keep the key and the shopper token, and try
	// again with the same idempotency key.
	"SERVICE_BUSY": 503,
}

// DeliveryRequestErrorStatus lists the codes only CreateDeliveryRequest returns.
var DeliveryRequestErrorStatus = map[string]int{
	"PAYMENT_METHOD_NOT_SUPPORTED": 422,
	"DELIVERY_TYPE_NOT_SUPPORTED":  422,
}

// PaymentErrorStatus lists the codes of CreatePaymentCheckout.
var PaymentErrorStatus = map[string]int{
	// No payment page for this amount or country. Nothing was charged.
	"PAYMENT_UNAVAILABLE": 422,
	// Too much for one payment: details.maximum.charge is the most the payer
	// can pay now.
	"TOP_UP_OVER_MAXIMUM": 422,
}

// CancelDeliveryErrorStatus lists the codes of CancelDeliveryRequest.
var CancelDeliveryErrorStatus = map[string]int{
	// The courier has collected it, or it has ended.
	"DELIVERY_NOT_CANCELLABLE": 409,
}

// WebhookErrorStatus lists the codes of client.Webhooks, with their HTTP
// status. The general ones come first. For a refused key or a limit
// (*Error).Reason says exactly what is wrong, with a code of CommonErrorStatus
// such as API_KEY_EXPIRED.
var WebhookErrorStatus = map[string]int{
	// An id is not a UUID, or the body can't be read.
	"BAD_REQUEST":    400,
	"INVALID_CURSOR": 400,
	// A field is wrong: see (*Error).FieldErrors.
	"VALIDATION_FAILED": 400,
	// The key is missing, wrong or a public one: see (*Error).Reason.
	"UNAUTHENTICATED": 401,
	// Unpaid API usage: top up your merchant wallet.
	"HTTP_402": 402,
	// The key can't be used now: see (*Error).Reason.
	"FORBIDDEN":                  403,
	"RATE_LIMITED":               429,
	"INTERNAL_ERROR":             500,
	"SERVICE_UNAVAILABLE":        503,
	"WEBHOOK_DELIVERY_NOT_FOUND": 404,
	"WEBHOOK_ENDPOINT_NOT_FOUND": 404,
	// It is being sent right now: look at it again in a moment.
	"WEBHOOK_DELIVERY_IN_FLIGHT": 409,
	// Switch the endpoint on first: UpdateEndpoint with Status WebhookEndpointEnabled.
	"WEBHOOK_ENDPOINT_DISABLED": 409,
	// You have details.max endpoints: delete one first.
	"WEBHOOK_ENDPOINT_LIMIT": 409,
	// Only an endpoint that is legacy already can be sent Format WebhookFormatLegacy.
	"WEBHOOK_FORMAT_LEGACY_ONLY": 409,
	// A legacy endpoint is always sent every event. Move it to v2 to choose.
	"WEBHOOK_LEGACY_EVENTS_FIXED": 409,
	// details.types names the ones we don't know.
	"WEBHOOK_EVENT_TYPE_UNKNOWN": 422,
	// From must be before To, at most 7 days before it and 28 days ago.
	"WEBHOOK_REPLAY_RANGE_INVALID": 422,
	// We can't send to this address: (*Error).Reason says why, such as NOT_HTTPS.
	"WEBHOOK_URL_INVALID": 422,
	// 5 pings a minute per endpoint.
	"WEBHOOK_PING_RATE_LIMITED": 429,
}

// CollectionLinkErrorStatus lists the codes of ResendCollectionLink.
var CollectionLinkErrorStatus = map[string]int{
	// Not one of your deliveries.
	"DELIVERY_NOT_FOUND": 404,
	// No courier has taken it yet: the link is sent by itself once one does.
	"COLLECTION_NOT_READY": 409,
	// Nothing to send. (*Error).Reason is FINISHED (the pickup is done or
	// closed), NO_LINK_USED (no code, or confirmed in the app) or NO_CONTACT (no
	// phone number or email at the pickup).
	"COLLECTION_LINK_NOT_NEEDED": 409,
	// 1 a minute and 5 a day per pickup. (*Error).RetryAfter is the wait.
	"COLLECTION_LINK_LIMIT": 429,
}

// MultiStopErrorStatus lists the details.code values the multi-stop routes
// return (API 3.0.0) with their HTTP status. The API adds codes over time:
// match on these, and fall back on StatusCode for any other.
var MultiStopErrorStatus = map[string]int{
	"STOPS_INVALID_INPUT":              400,
	"DELIVERY_PRICING_BLOCKED":         400,
	"IDEMPOTENCY_KEY_REQUIRED":         400,
	"IDEMPOTENCY_KEY_INVALID":          400,
	"INSUFFICIENT_FUNDS":               402,
	"API_KEY_SCOPE_REQUIRED":           403,
	"QUOTE_NOT_FOUND":                  404,
	"QUOTE_CONSUMED":                   409,
	"QUOTE_STALE":                      409,
	"CHECKOUT_LINK_UNAVAILABLE":        409,
	"IDEMPOTENCY_KEY_REUSED":           409,
	"IDEMPOTENCY_REQUEST_IN_PROGRESS":  409,
	"IDEMPOTENCY_RESPONSE_UNAVAILABLE": 409,
	"QUOTE_EXPIRED":                    410,
	"TOO_MANY_STOPS":                   422,
	"PACKAGE_REFS_INVALID":             422,
	"PACKAGE_NOT_FOUND":                422,
	"ADDRESS_NOT_FOUND":                422,
	"ADDRESS_OUT_OF_SERVICE_AREA":      422,
	"ADDRESS_PIN_MISMATCH":             422,
	"TIME_WINDOW_INFEASIBLE":           422,
	"ROUTE_UNREACHABLE":                422,
	"CAPACITY_EXCEEDED":                422,
	"PRICING_UNAVAILABLE":              422,
	"PACKAGE_TOO_HEAVY_FOR_TYPE":       422,
	"PACKAGE_TYPE_VEHICLE_NOT_ALLOWED": 422,
	"PACKAGE_TYPES_INCOMPATIBLE":       422,
	"NO_EQUIPPED_COURIERS":             422,
	"POD_UNAVAILABLE":                  422,
	"PAYMENT_METHOD_UNAVAILABLE":       422,
	// We don't know this currency. Nothing was created or charged.
	"CURRENCY_UNAVAILABLE": 422,
	// No payment page for this amount or country. Nothing was created or charged.
	"PAYMENT_UNAVAILABLE":       422,
	"RECIPIENT_PHONE_REQUIRED":  422,
	"MAPS_UPSTREAM_UNAVAILABLE": 503,
}

// StorefrontErrorStatus lists the details.code values the Storefront routes
// (client.Storefront, API 3.1.0) return, with their HTTP status. Codes shared
// with MultiStopErrorStatus have the same status in both, except
// PRICING_UNAVAILABLE: 422 on deliveries, 503 here. A code with a second status
// says so, so read (*Error).StatusCode. The codes any call can return are in
// CommonErrorStatus. The API adds codes over time: match on these, and fall
// back on StatusCode for any other. Row results of a stock push or a product
// sync are not errors: read each row's Status.
//
// STORE_NOT_TRADING (a store that is suspended, inactive or switched off) does
// not stop Catalogue.ListStores, Shoppers.Me, Shoppers.SignOut, Orders.Get,
// Orders.List, Returns or reading price offers.
var StorefrontErrorStatus = map[string]int{
	"CONTACT_REQUIRED":         400,
	"IDEMPOTENCY_KEY_INVALID":  400,
	"IDEMPOTENCY_KEY_REQUIRED": 400,
	"INVALID_CURSOR":           400,
	// Choose another date or slot. 409 on an order whose slot ends before the store opens.
	"INVALID_DELIVERY_SLOT": 400,
	// The variant or the add-ons are not right for the product.
	"INVALID_OPTIONS":    400,
	"LOGIN_CODE_INVALID": 400,
	// Take the code (details.promoCode) out. 409 when it stopped working while the order was placed.
	"PROMO_INVALID":       400,
	"STOPS_INVALID_INPUT": 400,
	// The token has ended: sign the shopper in again. On SignOut, treat it as signed out.
	"SHOPPER_TOKEN_INVALID": 401,
	"INSUFFICIENT_FUNDS":    402,
	// The next five: Waysdrop refuses this account a sign-in on your site. Don't send another code.
	"ACCOUNT_BANNED": 403,
	// details.restorableUntil is set when the account can still be brought back.
	"ACCOUNT_CLOSED":          403,
	"ACCOUNT_UNAVAILABLE":     403,
	"IDENTITY_BLOCKED":        403,
	"PASSWORD_LOGIN_REQUIRED": 403,
	"PHONE_REQUIRED":          403,
	"STORE_NOT_TRADING":       403,
	"BRANCH_NOT_FOUND":        404,
	"ORDER_NOT_FOUND":         404,
	"PRICE_OFFER_NOT_FOUND":   404,
	"PRODUCT_NOT_FOUND":       404,
	"QUOTE_NOT_FOUND":         404,
	"STORE_NOT_FOUND":         404,
	// A flash deal in the bag has ended, is over the shopper's limit, or has sold out: quote again.
	"FLASH_ENDED":                      409,
	"FLASH_LIMIT_REACHED":              409,
	"FLASH_SOLD_OUT":                   409,
	"IDEMPOTENCY_KEY_REUSED":           409,
	"IDEMPOTENCY_REQUEST_IN_PROGRESS":  409,
	"IDEMPOTENCY_RESPONSE_UNAVAILABLE": 409,
	// details.stores names the short lines and what is left.
	"INSUFFICIENT_STOCK": 409,
	// The shopper owns or works for this store.
	"OWN_STORE_PURCHASE":      409,
	"PRICE_OFFER_CHANGED":     409,
	"PRICE_OFFER_IN_USE":      409,
	"PRICE_OFFER_UNAVAILABLE": 409,
	// An item or variant is not on sale, or has no price, now: quote again without it.
	"PRODUCT_UNAVAILABLE": 409,
	// Two of the codes can't be used together.
	"PROMO_CONFLICT":       409,
	"RETURN_FEE_DUE":       409,
	"RETURN_IN_APP":        409,
	"RETURN_NOT_ELIGIBLE":  409,
	"RETURN_TERMS_CHANGED": 409,
	// The seller takes no orders now: quote again.
	"STORE_UNAVAILABLE": 409,
	"TOTAL_CHANGED":     409,
	// A failed order retried after more than 2 hours: quote again and use a new idempotency key.
	"CHECKOUT_SESSION_EXPIRED": 410,
	"QUOTE_EXPIRED":            410,
	// We could not find the address in an area we serve: check it, or use another one.
	"ADDRESS_NOT_FOUND": 422,
	// We don't serve the country of the address, or the shopper's own when there
	// is none. Trying again doesn't help.
	"ADDRESS_OUT_OF_SERVICE_AREA": 422,
	"ADDRESS_PIN_MISMATCH":        422,
	"ADDRESS_REQUIRED":            422,
	// The items are sold by more than 10 branches: split them into separate orders.
	"CHECKOUT_STORE_LIMIT":     422,
	"CURRENCY_UNAVAILABLE":     422,
	"DELIVERY_OPTIONS_INVALID": 422,
	// We can't deliver this bag to this address.
	"DELIVERY_UNAVAILABLE": 422,
	"ITEM_REQUIRED":        422,
	// Return quote: an item is too heavy to be sent back with us.
	"PACKAGE_TOO_HEAVY_FOR_TYPE": 422,
	"PAYMENT_UNAVAILABLE":        422,
	// Sign-in: we don't text numbers of this country. Let the shopper sign in with an email.
	"PHONE_COUNTRY_UNAVAILABLE": 422,
	"PICKUP_BRANCH_MISMATCH":    422,
	// This store's orders can't be collected: use StorefrontDeliveryNow or StorefrontScheduledDelivery.
	"PICKUP_UNAVAILABLE": 422,
	// 409 when it was switched off since the quote.
	"POD_UNAVAILABLE": 422,
	// PRICE_OFFER_REFUSED is 409 when the offer has ended or its reply time is over, 400 for a malformed amount, reason or note.
	"PRICE_OFFER_REFUSED":    422,
	"RETURN_URL_NOT_ALLOWED": 422,
	// Return quote: no road joins the shopper and the store.
	"ROUTE_UNREACHABLE": 422,
	// The address is farther than the store delivers.
	"STORE_OUT_OF_RANGE": 422,
	"LOGIN_RATE_LIMITED": 429,
	// details.limit says which limit. TOO_MANY_LIVE has no wait: an open offer
	// must be answered or withdrawn first.
	"PRICE_OFFER_LIMIT":  429,
	"PROMO_RATE_LIMITED": 429,
	"QUOTE_RATE_LIMITED": 429,
	// The address could not be looked up: try again.
	"MAPS_UPSTREAM_UNAVAILABLE": 503,
	"PAYMENT_START_FAILED":      503,
	// No price or exchange rate right now: try again in a moment. 422 on
	// deliveries and return quotes: the route can't be priced.
	"PRICING_UNAVAILABLE": 503,
}

const recipientPhoneRequiredCode = "RECIPIENT_PHONE_REQUIRED"

// defaultRecipientPhoneField is the field reported when the API names none.
const defaultRecipientPhoneField = "dropoffs.recipient.phone"

var (
	dropoffIndexPattern = regexp.MustCompile(`^dropoffs\[(\d+)\]`)
	retryAfterPattern   = regexp.MustCompile(`^[0-9]{1,6}$`)
)

// errorBase is *Error under another name. Embedding *Error directly would name
// the field "Error", which shadows the promoted Error() method and so leaves
// the type unable to implement the error interface; the alias keeps every
// *Error field and method promoted.
type errorBase = Error

// RecipientPhoneRequiredError is the 422 RECIPIENT_PHONE_REQUIRED error: a
// drop-off that is completed only with its delivery code has no phone to send
// the code to. Add recipient.phone to that drop-off, or create with
// RequireDeliveryProofCode false when no drop-off has PayOnDelivery. Nothing
// was charged. errors.As works for both this type and *Error.
type RecipientPhoneRequiredError struct {
	*errorBase
	// DropoffIndex is the index into your dropoffs, or -1 when the field names none.
	DropoffIndex int
}

// Field is the request field at fault; dropoffs.recipient.phone when the API sent none.
func (e *RecipientPhoneRequiredError) Field() string {
	if f := e.errorBase.Field(); f != "" {
		return f
	}
	return defaultRecipientPhoneField
}

// Unwrap returns the embedded *Error so errors.As(err, &*Error) still matches.
func (e *RecipientPhoneRequiredError) Unwrap() error { return e.errorBase }

// newAPIError returns the typed error for e's code, else e itself. O(1).
func newAPIError(e *Error) error {
	if e.Code() != recipientPhoneRequiredCode {
		return e
	}
	rpr := &RecipientPhoneRequiredError{errorBase: e, DropoffIndex: -1}
	if m := dropoffIndexPattern.FindStringSubmatch(rpr.Field()); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			rpr.DropoffIndex = n
		}
	}
	return rpr
}

// parseRetryAfter reads Retry-After as delta-seconds (1 to 6 digits); an
// HTTP-date or anything else gives 0.
func parseRetryAfter(header string) time.Duration {
	if !retryAfterPattern.MatchString(header) {
		return 0
	}
	n, err := strconv.Atoi(header)
	if err != nil {
		return 0
	}
	return time.Duration(n) * time.Second
}

// IsCode reports whether err is an API error with this details.code.
func IsCode(err error, code string) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Code() == code
}
