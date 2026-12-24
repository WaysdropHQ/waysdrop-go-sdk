package courier

import (
	"fmt"
	"log/slog"
)

// The types that carry a code are printed without it. Their JSON is unchanged.
// This file is written by hand: generated_types.go is made from the contract.

// hide is a secret as it is printed: never shown. An unset one still shows as empty.
func hide(value string) string {
	if value == "" {
		return ""
	}
	return redacted
}

// Format prints the pickup code without its digits and QR text, whatever the verb.
func (p PickupCode) Format(f fmt.State, verb rune) {
	type pickupCodeView PickupCode
	view := pickupCodeView(p)
	view.Code, view.QRText = hide(view.Code), hide(view.QRText)
	fmt.Fprintf(f, fmt.FormatString(f, verb), view)
}

// LogValue keeps the code out of log/slog, whose JSON handler does not use Format.
func (p PickupCode) LogValue() slog.Value {
	return slog.StringValue(fmt.Sprintf("%+v", p))
}

// Format prints the request without the receiver's code, whatever the verb.
func (r CompleteStopRequest) Format(f fmt.State, verb rune) {
	type completeStopView CompleteStopRequest
	view := completeStopView(r)
	view.Code = hide(view.Code)
	fmt.Fprintf(f, fmt.FormatString(f, verb), view)
}

// LogValue keeps the receiver's code out of log/slog.
func (r CompleteStopRequest) LogValue() slog.Value {
	return slog.StringValue(fmt.Sprintf("%+v", r))
}
