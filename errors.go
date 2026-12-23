package waysdrop

import (
	"errors"
	"regexp"
	"strconv"
	"time"
)

// DropCodeUnreachable is the details.reason of RECIPIENT_PHONE_REQUIRED.
const DropCodeUnreachable = "DROP_CODE_UNREACHABLE"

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
	"RECIPIENT_PHONE_REQUIRED":         422,
	"MAPS_UPSTREAM_UNAVAILABLE":        503,
}

// StorefrontErrorStatus lists the details.code values the Storefront routes
// (client.Storefront, API 3.1.0) return, with their HTTP status. Codes shared
// with MultiStopErrorStatus have the same status in both. The API adds codes
// over time: match on these, and fall back on StatusCode for any other. Row
// results of a stock push or a product sync are not errors: read each row's
// Status. STORE_NOT_TRADING (a store that is suspended, inactive or switched
// off) comes back from every catalogue, stock and product-sync call except
// ListStores.
var StorefrontErrorStatus = map[string]int{
	"CONTACT_REQUIRED":                 400,
	"IDEMPOTENCY_KEY_INVALID":          400,
	"IDEMPOTENCY_KEY_REQUIRED":         400,
	"INVALID_CURSOR":                   400,
	"LOGIN_CODE_INVALID":               400,
	"STOPS_INVALID_INPUT":              400,
	"SHOPPER_TOKEN_INVALID":            401,
	"INSUFFICIENT_FUNDS":               402,
	"PASSWORD_LOGIN_REQUIRED":          403,
	"PHONE_REQUIRED":                   403,
	"STORE_NOT_TRADING":                403,
	"BRANCH_NOT_FOUND":                 404,
	"ORDER_NOT_FOUND":                  404,
	"PRICE_OFFER_NOT_FOUND":            404,
	"PRODUCT_NOT_FOUND":                404,
	"QUOTE_NOT_FOUND":                  404,
	"STORE_NOT_FOUND":                  404,
	"IDEMPOTENCY_KEY_REUSED":           409,
	"IDEMPOTENCY_REQUEST_IN_PROGRESS":  409,
	"IDEMPOTENCY_RESPONSE_UNAVAILABLE": 409,
	"INSUFFICIENT_STOCK":               409,
	"PRICE_OFFER_CHANGED":              409,
	"PRICE_OFFER_IN_USE":               409,
	"PRICE_OFFER_UNAVAILABLE":          409,
	"RETURN_FEE_DUE":                   409,
	"RETURN_IN_APP":                    409,
	"RETURN_NOT_ELIGIBLE":              409,
	"RETURN_TERMS_CHANGED":             409,
	"TOTAL_CHANGED":                    409,
	"QUOTE_EXPIRED":                    410,
	"ADDRESS_PIN_MISMATCH":             422,
	"ADDRESS_REQUIRED":                 422,
	"CURRENCY_UNAVAILABLE":             422,
	"DELIVERY_OPTIONS_INVALID":         422,
	"ITEM_REQUIRED":                    422,
	"PAYMENT_UNAVAILABLE":              422,
	"PICKUP_BRANCH_MISMATCH":           422,
	"POD_UNAVAILABLE":                  422,
	// PRICE_OFFER_REFUSED is 409 when the offer has ended or its reply time is over, 400 for a malformed amount, reason or note.
	"PRICE_OFFER_REFUSED":    422,
	"RETURN_URL_NOT_ALLOWED": 422,
	"LOGIN_RATE_LIMITED":     429,
	"PRICE_OFFER_LIMIT":      429,
	"PROMO_RATE_LIMITED":     429,
	"QUOTE_RATE_LIMITED":     429,
	"PAYMENT_START_FAILED":   503,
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
