package waysdrop

import (
	"fmt"
	"math/big"
	"regexp"
)

// MoneyWire is money as the API sends it: integer minor units in a string
// (the amount may be negative in other contexts) and an ISO 4217 code.
type MoneyWire struct {
	AmountMinor string `json:"amountMinor"`
	Currency    string `json:"currency"`
}

// MoneyInput is money as the API accepts it (PayOnDelivery.Amount): non-negative minor units.
type MoneyInput struct {
	AmountMinor string `json:"amountMinor"`
	Currency    string `json:"currency"`
}

var (
	wireMinorPattern  = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
	inputMinorPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,17})$`)
	currencyPattern   = regexp.MustCompile(`^[A-Z]{3}$`)
)

// ParseMinorUnits reads the amount of m exactly. It fails when AmountMinor is
// not an integer string ("1.5" and "01" are refused). O(digits).
func ParseMinorUnits(m MoneyWire) (*big.Int, error) {
	if !wireMinorPattern.MatchString(m.AmountMinor) {
		return nil, fmt.Errorf("waysdrop: amountMinor must be an integer string, got %q", m.AmountMinor)
	}
	n, ok := new(big.Int).SetString(m.AmountMinor, 10)
	if !ok {
		return nil, fmt.Errorf("waysdrop: amountMinor must be an integer string, got %q", m.AmountMinor)
	}
	return n, nil
}

// MinorUnits builds a MoneyInput from integer minor units. It fails for a nil,
// negative or 10^18-and-over amount and for a currency that is not three
// upper-case letters. O(digits).
func MinorUnits(amount *big.Int, currency string) (MoneyInput, error) {
	if amount == nil {
		return MoneyInput{}, fmt.Errorf("waysdrop: amount is required")
	}
	text := amount.String()
	if !inputMinorPattern.MatchString(text) {
		return MoneyInput{}, fmt.Errorf("waysdrop: amount must be 0 or a positive integer of at most 18 digits")
	}
	if !currencyPattern.MatchString(currency) {
		return MoneyInput{}, fmt.Errorf("waysdrop: currency must be an ISO 4217 code such as NGN")
	}
	return MoneyInput{AmountMinor: text, Currency: currency}, nil
}

// MinorUnitsInt64 is MinorUnits for an int64 amount.
func MinorUnitsInt64(amount int64, currency string) (MoneyInput, error) {
	return MinorUnits(big.NewInt(amount), currency)
}
