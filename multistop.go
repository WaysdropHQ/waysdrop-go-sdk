package waysdrop

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// ---------------------------------------------------------------- enums

// DeliveryType is the server's delivery type.
type DeliveryType string

const (
	DeliveryTypeP2P    DeliveryType = "P2P"
	DeliveryTypeOrder  DeliveryType = "ORDER"
	DeliveryTypeErrand DeliveryType = "ERRAND"
)

// RouteType is the server's route type.
type RouteType string

const (
	RouteTypeInterCity      RouteType = "INTER_CITY"
	RouteTypeInterState     RouteType = "INTER_STATE"
	RouteTypeInterRegion    RouteType = "INTER_REGION"
	RouteTypeInterCountry   RouteType = "INTER_COUNTRY"
	RouteTypeInterContinent RouteType = "INTER_CONTINENT"
)

// DeliveryStatus is a delivery's status. The API can add values: do not
// reject an unknown one.
type DeliveryStatus string

const (
	DeliveryStatusRequestCreated       DeliveryStatus = "REQUEST_CREATED"
	DeliveryStatusAssigning            DeliveryStatus = "ASSIGNING"
	DeliveryStatusReassigning          DeliveryStatus = "REASSIGNING"
	DeliveryStatusPackageAssigned      DeliveryStatus = "PACKAGE_ASSIGNED"
	DeliveryStatusAwaitingCollection   DeliveryStatus = "AWAITING_COLLECTION"
	DeliveryStatusPackageCollected     DeliveryStatus = "PACKAGE_COLLECTED"
	DeliveryStatusInTransit            DeliveryStatus = "IN_TRANSIT"
	DeliveryStatusDelivered            DeliveryStatus = "DELIVERED"
	DeliveryStatusCancelled            DeliveryStatus = "CANCELLED"
	DeliveryStatusOrderAssigned        DeliveryStatus = "ORDER_ASSIGNED"
	DeliveryStatusOrderConfirmed       DeliveryStatus = "ORDER_CONFIRMED"
	DeliveryStatusOrderCollected       DeliveryStatus = "ORDER_COLLECTED"
	DeliveryStatusAwaitingConfirmation DeliveryStatus = "AWAITING_CONFIRMATION"
)

// AddressPinSource says where a stop address's pin came from.
type AddressPinSource string

const (
	AddressPinConfirmedPin AddressPinSource = "CONFIRMED_PIN"
	AddressPinGPS          AddressPinSource = "GPS"
	AddressPinPlace        AddressPinSource = "PLACE"
	AddressPinGeocode      AddressPinSource = "GEOCODE"
)

// UrgencyType is a delivery's urgency. A missing urgency means STANDARD.
type UrgencyType string

const (
	UrgencyPriority  UrgencyType = "PRIORITY"
	UrgencyStandard  UrgencyType = "STANDARD"
	UrgencyScheduled UrgencyType = "SCHEDULED"
)

// FeePayer says who pays the delivery fee.
type FeePayer string

const (
	FeePayerCreator   FeePayer = "CREATOR"
	FeePayerRecipient FeePayer = "RECIPIENT"
	FeePayerSplit     FeePayer = "SPLIT"
)

// RemitTo says whose wallet receives a pay-on-delivery amount.
type RemitTo string

const (
	RemitToMyWallet      RemitTo = "MY_WALLET"
	RemitToCourierWallet RemitTo = "COURIER_WALLET"
)

// PaymentMethod is how a multi-stop delivery is paid.
type PaymentMethod string

const (
	PaymentMethodWallet   PaymentMethod = "WALLET"
	PaymentMethodCheckout PaymentMethod = "CHECKOUT"
)

// CourierChoiceMode selects how the courier is chosen.
type CourierChoiceMode string

const (
	CourierModeAnyone   CourierChoiceMode = "ANYONE"
	CourierModeSaved    CourierChoiceMode = "SAVED"
	CourierModeCompany  CourierChoiceMode = "COMPANY"
	CourierModeSpecific CourierChoiceMode = "SPECIFIC"
)

// DeliveryEngine says which engine runs a delivery. V2 deliveries have stops.
type DeliveryEngine string

const (
	DeliveryEngineV2     DeliveryEngine = "V2"
	DeliveryEngineLegacy DeliveryEngine = "LEGACY"
)

// DropOutcome says how many drop-offs of a delivered delivery were completed.
type DropOutcome string

const (
	DropOutcomeAll  DropOutcome = "ALL"
	DropOutcomeSome DropOutcome = "SOME"
	DropOutcomeNone DropOutcome = "NONE"
)

// Open enums: the server can add values, so none of these is validated on decode.
type (
	DeliveryStopKind         string
	DeliveryStopStatus       string
	DeliveryStopFailedReason string
	PriceLineCode            string
	QuoteCourierMatching     string
	HostedCheckoutProcessor  string
	WalletChannel            string
)

const (
	DeliveryStopKindPickup   DeliveryStopKind = "PICKUP"
	DeliveryStopKindDropoff  DeliveryStopKind = "DROPOFF"
	DeliveryStopKindReturn   DeliveryStopKind = "RETURN"
	DeliveryStopKindHandover DeliveryStopKind = "HANDOVER"

	DeliveryStopStatusPending   DeliveryStopStatus = "PENDING"
	DeliveryStopStatusEnRoute   DeliveryStopStatus = "EN_ROUTE"
	DeliveryStopStatusArrived   DeliveryStopStatus = "ARRIVED"
	DeliveryStopStatusCompleted DeliveryStopStatus = "COMPLETED"
	DeliveryStopStatusFailed    DeliveryStopStatus = "FAILED"
	DeliveryStopStatusSkipped   DeliveryStopStatus = "SKIPPED"
	DeliveryStopStatusCancelled DeliveryStopStatus = "CANCELLED"

	FailedReasonRecipientUnreachable DeliveryStopFailedReason = "RECIPIENT_UNREACHABLE"
	FailedReasonAddressNotFound      DeliveryStopFailedReason = "ADDRESS_NOT_FOUND"
	FailedReasonRecipientRefused     DeliveryStopFailedReason = "RECIPIENT_REFUSED"
	FailedReasonAccessDenied         DeliveryStopFailedReason = "ACCESS_DENIED"
	FailedReasonUnsafe               DeliveryStopFailedReason = "UNSAFE"
	FailedReasonOther                DeliveryStopFailedReason = "OTHER"

	PriceLineDistance        PriceLineCode = "DISTANCE"
	PriceLineExtraStops      PriceLineCode = "EXTRA_STOPS"
	PriceLineWeight          PriceLineCode = "WEIGHT"
	PriceLineSurcharge       PriceLineCode = "SURCHARGE"
	PriceLinePromo           PriceLineCode = "PROMO"
	PriceLinePackageHandling PriceLineCode = "PACKAGE_HANDLING"
	PriceLinePriority        PriceLineCode = "PRIORITY"

	CourierMatchingAnyone                  QuoteCourierMatching = "ANYONE"
	CourierMatchingSpecific                QuoteCourierMatching = "SPECIFIC"
	CourierMatchingMerchantSpecialCouriers QuoteCourierMatching = "MERCHANT_SPECIAL_COURIERS"

	ProcessorPaystack HostedCheckoutProcessor = "PAYSTACK"
	ProcessorNomba    HostedCheckoutProcessor = "NOMBA"
	ProcessorStripe   HostedCheckoutProcessor = "STRIPE"

	WalletChannelMerchant WalletChannel = "MERCHANT"
	WalletChannelPrimary  WalletChannel = "PRIMARY"
)

// Ptr returns a pointer to v, for the optional request fields (RequireDeliveryProofCode, Lat, ...).
func Ptr[T any](v T) *T { return &v }

// ---------------------------------------------------------------- request types

// StopAddressInput is one stop's address. Every field is optional; unset ones are omitted.
type StopAddressInput struct {
	ID                   string           `json:"id,omitempty"` // a saved address of the account (uuid)
	Address              string           `json:"address,omitempty"`
	Floor                string           `json:"floor,omitempty"`
	Lat                  *float64         `json:"lat,omitempty"` // -90..90
	Lon                  *float64         `json:"lon,omitempty"` // -180..180 (lon, not lng)
	GooglePlaceID        string           `json:"googlePlaceId,omitempty"`
	PinSource            AddressPinSource `json:"pinSource,omitempty"`
	GpsAccuracyM         *int             `json:"gpsAccuracyM,omitempty"` // 0..5000
	GpsFixAt             string           `json:"gpsFixAt,omitempty"`     // ISO 8601
	Landmark             *string          `json:"landmark,omitempty"`
	DeliveryInstructions *string          `json:"deliveryInstructions,omitempty"`
	ContactName          string           `json:"contactName,omitempty"`
	ContactPhone         string           `json:"contactPhone,omitempty"` // international, "+234..."
	ContactEmail         string           `json:"contactEmail,omitempty"`
	AdditionalNote       string           `json:"additionalNote,omitempty"`
}

// StopContact is who to reach at a stop.
type StopContact struct {
	Name  string `json:"name,omitempty"`
	Phone string `json:"phone,omitempty"`
}

// RecipientContact is a drop-off's recipient. ShareTracking defaults to true when nil.
type RecipientContact struct {
	Name          string `json:"name,omitempty"`
	Phone         string `json:"phone,omitempty"`
	ShareTracking *bool  `json:"shareTracking,omitempty"`
}

// PickupPackageInput names a saved package (PackageID) with your own Ref.
type PickupPackageInput struct {
	Ref       string `json:"ref"` // ^[A-Za-z0-9_-]{1,40}$, unique in the request
	PackageID string `json:"packageId"`
}

// PickupInput is one pickup (1..10 per request) with its packages (1..20).
type PickupInput struct {
	Ref         string               `json:"ref"`
	Address     StopAddressInput     `json:"address"`
	Contact     *StopContact         `json:"contact,omitempty"`
	Packages    []PickupPackageInput `json:"packages"`
	WindowStart string               `json:"windowStart,omitempty"`
	WindowEnd   string               `json:"windowEnd,omitempty"`
}

// DropoffPayOnDeliveryInput collects the goods price from the recipient.
type DropoffPayOnDeliveryInput struct {
	Amount  MoneyInput `json:"amount"` // goods price only, in the quote currency
	RemitTo RemitTo    `json:"remitTo,omitempty"`
}

// DeliverySlotInput is a scheduled slot.
type DeliverySlotInput struct {
	Date   string `json:"date"`   // YYYY-MM-DD
	Window string `json:"window"` // "09:00 - 12:00"
}

// CourierChoice picks the courier. Build it with CourierAnyone, CourierSaved,
// CourierCompany or CourierSpecific; MarshalJSON writes only the mode's own
// key and errors when a required id is missing.
type CourierChoice struct {
	Mode              CourierChoiceMode
	CourierProfileIDs []string // SAVED: 1..10 uuids, optional
	CompanyProfileID  string   // COMPANY: required
	CourierProfileID  string   // SPECIFIC: required
}

// CourierAnyone lets any courier take the delivery.
func CourierAnyone() CourierChoice { return CourierChoice{Mode: CourierModeAnyone} }

// CourierSaved restricts the delivery to your saved couriers (or to these ones).
func CourierSaved(ids ...string) CourierChoice {
	return CourierChoice{Mode: CourierModeSaved, CourierProfileIDs: ids}
}

// CourierCompany restricts the delivery to one courier company.
func CourierCompany(id string) CourierChoice {
	return CourierChoice{Mode: CourierModeCompany, CompanyProfileID: id}
}

// CourierSpecific sends the delivery to one courier.
func CourierSpecific(id string) CourierChoice {
	return CourierChoice{Mode: CourierModeSpecific, CourierProfileID: id}
}

// MarshalJSON writes {"mode": ...} plus only that mode's key.
func (c CourierChoice) MarshalJSON() ([]byte, error) {
	switch c.Mode {
	case CourierModeAnyone:
		return json.Marshal(struct {
			Mode CourierChoiceMode `json:"mode"`
		}{c.Mode})
	case CourierModeSaved:
		return json.Marshal(struct {
			Mode              CourierChoiceMode `json:"mode"`
			CourierProfileIDs []string          `json:"courierProfileIds,omitempty"`
		}{c.Mode, c.CourierProfileIDs})
	case CourierModeCompany:
		if c.CompanyProfileID == "" {
			return nil, errors.New("waysdrop: courier mode COMPANY needs CompanyProfileID")
		}
		return json.Marshal(struct {
			Mode             CourierChoiceMode `json:"mode"`
			CompanyProfileID string            `json:"companyProfileId"`
		}{c.Mode, c.CompanyProfileID})
	case CourierModeSpecific:
		if c.CourierProfileID == "" {
			return nil, errors.New("waysdrop: courier mode SPECIFIC needs CourierProfileID")
		}
		return json.Marshal(struct {
			Mode             CourierChoiceMode `json:"mode"`
			CourierProfileID string            `json:"courierProfileId"`
		}{c.Mode, c.CourierProfileID})
	default:
		return nil, fmt.Errorf("waysdrop: unknown courier mode %q", c.Mode)
	}
}

// checkTiming enforces: SCHEDULED always with a slot, the others never.
func checkTiming(urgency UrgencyType, slot *DeliverySlotInput) error {
	switch {
	case urgency == UrgencyScheduled && slot == nil:
		return errors.New("waysdrop: urgency SCHEDULED needs a Slot")
	case urgency != UrgencyScheduled && slot != nil:
		return errors.New("waysdrop: Slot is only allowed with urgency SCHEDULED")
	case urgency != "" && urgency != UrgencyPriority && urgency != UrgencyStandard && urgency != UrgencyScheduled:
		return fmt.Errorf("waysdrop: unknown urgency %q", urgency)
	}
	return nil
}

// DropoffInput is one drop-off (1..20 per request). Urgency and Slot are the
// delivery timing: Slot goes with SCHEDULED and with nothing else.
type DropoffInput struct {
	Address       StopAddressInput           `json:"address"`
	Recipient     *RecipientContact          `json:"recipient,omitempty"`
	PackageRefs   []string                   `json:"packageRefs"` // 1..20
	PayOnDelivery *DropoffPayOnDeliveryInput `json:"payOnDelivery,omitempty"`
	WindowStart   string                     `json:"windowStart,omitempty"`
	WindowEnd     string                     `json:"windowEnd,omitempty"`
	FleetTypeID   string                     `json:"fleetTypeId,omitempty"`
	Courier       *CourierChoice             `json:"courier,omitempty"`
	Urgency       UrgencyType                `json:"urgency,omitempty"`
	Slot          *DeliverySlotInput         `json:"slot,omitempty"`
}

// MarshalJSON refuses a SCHEDULED drop-off without a slot and a slot without SCHEDULED.
func (d DropoffInput) MarshalJSON() ([]byte, error) {
	if err := checkTiming(d.Urgency, d.Slot); err != nil {
		return nil, err
	}
	type plain DropoffInput
	return json.Marshal(plain(d))
}

// DeliveryStopsRequest is the body of the quote route, and the stops of a create
// that is not made from a quote.
type DeliveryStopsRequest struct {
	Pickups     []PickupInput      `json:"pickups"`  // 1..10
	Dropoffs    []DropoffInput     `json:"dropoffs"` // 1..20; pickups + dropoffs <= 21
	KeepOrder   *bool              `json:"keepOrder,omitempty"`
	FleetTypeID string             `json:"fleetTypeId,omitempty"`
	TimeZone    string             `json:"timeZone,omitempty"` // IANA, e.g. Africa/Lagos
	FeePayer    FeePayer           `json:"feePayer,omitempty"`
	Courier     *CourierChoice     `json:"courier,omitempty"`
	Urgency     UrgencyType        `json:"urgency,omitempty"`
	Slot        *DeliverySlotInput `json:"slot,omitempty"`
}

// MarshalJSON refuses a SCHEDULED delivery without a slot and a slot without SCHEDULED.
func (d DeliveryStopsRequest) MarshalJSON() ([]byte, error) {
	if err := checkTiming(d.Urgency, d.Slot); err != nil {
		return nil, err
	}
	type plain DeliveryStopsRequest
	return json.Marshal(plain(d))
}

// MultiStopPaymentInput is how the create is paid. Build it with WalletPayment
// or CheckoutPayment: WALLET may carry WalletCurrency and never CallbackURL;
// CHECKOUT never carries WalletCurrency and may carry CallbackURL. Leave
// CallbackURL out: CheckoutPayment("") is the normal use.
type MultiStopPaymentInput struct {
	Method         PaymentMethod
	WalletCurrency string // WALLET only; ^[A-Z]{3}$
	CallbackURL    string // CHECKOUT only. Leave it out. Only pages of Waysdrop itself are accepted (400 otherwise).
}

// WalletPayment pays from the wallet; walletCurrency may be "".
func WalletPayment(walletCurrency string) MultiStopPaymentInput {
	return MultiStopPaymentInput{Method: PaymentMethodWallet, WalletCurrency: walletCurrency}
}

// CheckoutPayment pays through the hosted checkout: CheckoutPayment("") is the
// normal use. Leave callbackURL out. Only pages of Waysdrop itself are accepted
// (400 otherwise).
func CheckoutPayment(callbackURL string) MultiStopPaymentInput {
	return MultiStopPaymentInput{Method: PaymentMethodCheckout, CallbackURL: callbackURL}
}

// CreateMultiStopDelivery is the body of the create route: EITHER a quote
// (QuoteID) OR the stops (Stops), plus the payment and options. Build it with
// NewCreateFromQuote or NewCreateFromStops; MarshalJSON errors when both or
// neither source is set.
type CreateMultiStopDelivery struct {
	QuoteID string
	Stops   *DeliveryStopsRequest
	Payment MultiStopPaymentInput

	ExternalReference          string // max 128, unique per account
	Note                       string // max 128
	RequireCollectionProofCode *bool  // default true
	RequireDeliveryProofCode   *bool  // default true; ignored when any drop has PayOnDelivery
	NotifyRecipients           *bool  // default true
}

// NewCreateFromQuote books a quote at the price it was given.
func NewCreateFromQuote(quoteID string, payment MultiStopPaymentInput) CreateMultiStopDelivery {
	return CreateMultiStopDelivery{QuoteID: quoteID, Payment: payment}
}

// NewCreateFromStops prices and books the stops now.
func NewCreateFromStops(stops DeliveryStopsRequest, payment MultiStopPaymentInput) CreateMultiStopDelivery {
	return CreateMultiStopDelivery{Stops: &stops, Payment: payment}
}

type paymentWire struct {
	Method         PaymentMethod `json:"method"`
	WalletCurrency string        `json:"walletCurrency,omitempty"`
}

// MarshalJSON writes quoteId or the stops' keys at the top level, then
// payment {method, walletCurrency?}, a top-level callbackUrl for CHECKOUT, and the options.
func (c CreateMultiStopDelivery) MarshalJSON() ([]byte, error) {
	var top map[string]json.RawMessage
	switch {
	case c.QuoteID != "" && c.Stops != nil:
		return nil, errors.New("waysdrop: set QuoteID or Stops, not both")
	case c.QuoteID == "" && c.Stops == nil:
		return nil, errors.New("waysdrop: set QuoteID or Stops")
	case c.Stops != nil:
		b, err := json.Marshal(c.Stops)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &top); err != nil {
			return nil, err
		}
	default:
		top = map[string]json.RawMessage{}
		q, _ := json.Marshal(c.QuoteID)
		top["quoteId"] = q
	}

	pay := paymentWire{Method: c.Payment.Method}
	switch c.Payment.Method {
	case PaymentMethodWallet:
		if c.Payment.CallbackURL != "" {
			return nil, errors.New("waysdrop: CallbackURL is only for CHECKOUT payments")
		}
		pay.WalletCurrency = c.Payment.WalletCurrency
	case PaymentMethodCheckout:
		if c.Payment.WalletCurrency != "" {
			return nil, errors.New("waysdrop: WalletCurrency is only for WALLET payments")
		}
		if c.Payment.CallbackURL != "" {
			cb, _ := json.Marshal(c.Payment.CallbackURL)
			top["callbackUrl"] = cb
		}
	default:
		return nil, fmt.Errorf("waysdrop: payment method must be WALLET or CHECKOUT, got %q", c.Payment.Method)
	}
	pb, err := json.Marshal(pay)
	if err != nil {
		return nil, err
	}
	top["payment"] = pb

	opts := struct {
		ExternalReference          string `json:"externalReference,omitempty"`
		Note                       string `json:"note,omitempty"`
		RequireCollectionProofCode *bool  `json:"requireCollectionProofCode,omitempty"`
		RequireDeliveryProofCode   *bool  `json:"requireDeliveryProofCode,omitempty"`
		NotifyRecipients           *bool  `json:"notifyRecipients,omitempty"`
	}{c.ExternalReference, c.Note, c.RequireCollectionProofCode, c.RequireDeliveryProofCode, c.NotifyRecipients}
	ob, err := json.Marshal(opts)
	if err != nil {
		return nil, err
	}
	var optMap map[string]json.RawMessage
	if err := json.Unmarshal(ob, &optMap); err != nil {
		return nil, err
	}
	for k, v := range optMap {
		top[k] = v
	}
	return json.Marshal(top)
}

// CreateMultiStopDeliveryOptions are the per-call options of CreateMultiStopDelivery.
type CreateMultiStopDeliveryOptions struct {
	// IdempotencyKey is required: ^[A-Za-z0-9_.:-]{1,255}$. Use a new key for
	// each booking, and the same key with the same body on every retry of it.
	// The same key with another body is a 409 IDEMPOTENCY_KEY_REUSED: use a new
	// key for a new booking.
	IdempotencyKey string
	// Currency is the display currency of the response; defaults to the client's.
	Currency string
}

// ---------------------------------------------------------------- quote response

// QuoteStopAddress is a quoted stop's address. The quote uses lng; delivery reads use lon.
type QuoteStopAddress struct {
	AddressLine1 string  `json:"addressLine1"`
	Floor        string  `json:"floor,omitempty"`
	Lat          float64 `json:"lat"`
	Lng          float64 `json:"lng"`
	Landmark     string  `json:"landmark,omitempty"`
}

// QuoteStop is one stop of the plan, in one struct for all kinds: PickupRefs
// and FeeShare are set on DROPOFF stops (PickupRefs also on RETURN). An unknown
// kind keeps the base fields.
type QuoteStop struct {
	Ref         string           `json:"ref"`      // "p0","p1",... (pickups[i]) or "d0","d1",... (dropoffs[i])
	Position    int              `json:"position"` // visiting order
	Kind        DeliveryStopKind `json:"kind"`
	Status      string           `json:"status"`
	InputRef    string           `json:"inputRef,omitempty"`
	Address     QuoteStopAddress `json:"address"`
	WindowStart string           `json:"windowStart,omitempty"`
	WindowEnd   string           `json:"windowEnd,omitempty"`
	ServiceS    int              `json:"serviceS"`
	PackageIDs  []string         `json:"packageIds"`
	PickupRefs  []string         `json:"pickupRefs,omitempty"`
	FeeShare    *MoneyWire       `json:"feeShare,omitempty"`
}

// QuoteLeg is one leg between two stops.
type QuoteLeg struct {
	Seq       int    `json:"seq"`
	FromRef   string `json:"fromRef"`
	ToRef     string `json:"toRef"`
	DistanceM int    `json:"distanceM"`
	DurationS int    `json:"durationS"`
	Source    string `json:"source"`
}

// QuotePlan is the route plan.
type QuotePlan struct {
	Version           int         `json:"version"`
	Algorithm         string      `json:"algorithm"`
	Stops             []QuoteStop `json:"stops"`
	Legs              []QuoteLeg  `json:"legs"`
	TotalDistanceM    int         `json:"totalDistanceM"`
	EtaS              int         `json:"etaS"`
	Degraded          bool        `json:"degraded"`
	OptimizedSavingsM *int        `json:"optimizedSavingsM,omitempty"`
}

// PriceLine is one line of the price.
type PriceLine struct {
	Code   PriceLineCode `json:"code"`
	Label  string        `json:"label"`
	Amount MoneyWire     `json:"amount"`
}

// QuoteSlot is the scheduled slot of a quote.
type QuoteSlot struct {
	Date     string `json:"date"`
	Window   string `json:"window"`
	TimeZone string `json:"timeZone,omitempty"`
}

// StopShare is one drop-off's share of the total.
type StopShare struct {
	Ref    string    `json:"ref"`
	Amount MoneyWire `json:"amount"`
}

// QuoteCourier is who the quote matches.
type QuoteCourier struct {
	Matching          QuoteCourierMatching `json:"matching"`
	CourierProfileIDs []string             `json:"courierProfileIds"`
}

// QuoteFeePayer splits the fee between the creator and the recipient.
type QuoteFeePayer struct {
	Payer        FeePayer  `json:"payer"`
	CreatorDue   MoneyWire `json:"creatorDue"`
	RecipientDue MoneyWire `json:"recipientDue"`
}

// MultiStopQuote is the response of QuoteMultiStopDelivery.
type MultiStopQuote struct {
	QuoteID      string        `json:"quoteId"`
	ExpiresAt    string        `json:"expiresAt"`
	Currency     string        `json:"currency"`
	RouteType    RouteType     `json:"routeType"`
	FleetTypeID  *string       `json:"fleetTypeId"`
	Urgency      *UrgencyType  `json:"urgency"` // nil = STANDARD
	Slot         *QuoteSlot    `json:"slot"`
	Plan         QuotePlan     `json:"plan"`
	PriceLines   []PriceLine   `json:"priceLines"`
	Total        MoneyWire     `json:"total"`
	PerStopShare []StopShare   `json:"perStopShare"` // sums to Total
	Courier      QuoteCourier  `json:"courier"`
	FeePayer     QuoteFeePayer `json:"feePayer"`
}

// ---------------------------------------------------------------- delivery reads and the create result

// DeliveryStopAddress is a stop's address on a delivery read. Every key is optional.
type DeliveryStopAddress struct {
	ID           string   `json:"id,omitempty"`
	Label        *string  `json:"label,omitempty"`
	AddressLine1 string   `json:"addressLine1,omitempty"`
	AddressLine2 *string  `json:"addressLine2,omitempty"`
	Floor        *string  `json:"floor,omitempty"`
	City         *string  `json:"city,omitempty"`
	State        *string  `json:"state,omitempty"`
	Region       *string  `json:"region,omitempty"`
	Country      *string  `json:"country,omitempty"`
	CountryCode  *string  `json:"countryCode,omitempty"`
	ZipCode      *string  `json:"zipCode,omitempty"`
	Lat          *float64 `json:"lat,omitempty"`
	Lon          *float64 `json:"lon,omitempty"`
	ContactName  *string  `json:"contactName,omitempty"`
	ContactPhone *string  `json:"contactPhone,omitempty"`
	ContactEmail *string  `json:"contactEmail,omitempty"`
	Note         *string  `json:"note,omitempty"`
}

// DeliveryStop is one stop of a V2 delivery (also data.object of delivery.stop.*
// v2 webhooks). Sequence is the stop number, not the visiting order: the array order is.
type DeliveryStop struct {
	Object       string                    `json:"object"`
	ID           string                    `json:"id"`
	DeliveryID   string                    `json:"deliveryId"`
	TrackingID   *string                   `json:"trackingId"`
	Sequence     int                       `json:"sequence"`
	Kind         DeliveryStopKind          `json:"kind"`
	Status       DeliveryStopStatus        `json:"status"`
	Address      *DeliveryStopAddress      `json:"address"`
	ArrivedAt    *string                   `json:"arrivedAt"`
	CompletedAt  *string                   `json:"completedAt"`
	FailedReason *DeliveryStopFailedReason `json:"failedReason"`
}

// IsV2 reports whether d is a V2 delivery, which has Stops, PlanVersion and Outcome.
func (d DeliveryDetail) IsV2() bool { return d.Engine == DeliveryEngineV2 }

// DisplayMoneyListP2P is the p2pDelivery summary of a list row.
type DisplayMoneyListP2P struct {
	ID                string       `json:"id"`
	TotalValue        string       `json:"totalValue"`
	TotalValueDisplay DisplayMoney `json:"totalValueDisplay"`
}

// DeliveryListItem is a row of ListDeliveries.
type DeliveryListItem struct {
	ID                 string               `json:"id"`
	TrackingID         *string              `json:"trackingId"`
	Status             DeliveryStatus       `json:"status"`
	Type               DeliveryType         `json:"type"`
	CreatedAt          string               `json:"createdAt"`
	DeliveryFee        string               `json:"deliveryFee"`
	DeliveryFeeDisplay DisplayMoney         `json:"deliveryFeeDisplay"`
	P2PDelivery        *DisplayMoneyListP2P `json:"p2pDelivery"`
	Engine             DeliveryEngine       `json:"engine"`
	StopCount          int                  `json:"stopCount"`
}

// WalletDebitFx is the exchange rate a wallet debit used.
type WalletDebitFx struct {
	RateUsdToLocal *string `json:"rateUsdToLocal"`
	// Deprecated: Waysdrop's own name for where the rate came from. It is still
	// sent; don't use it.
	Source     *string `json:"source"`
	CapturedAt *string `json:"capturedAt"`
}

// WalletDebit is one wallet debit and what it covers.
type WalletDebit struct {
	Amount MoneyWire     `json:"amount"`
	Covers MoneyWire     `json:"covers"`
	Fx     WalletDebitFx `json:"fx"`
}

// HostedCheckoutSession is the hosted checkout of a PENDING payment. Every key
// is optional; the keys are snake_case as the API sends them.
type HostedCheckoutSession struct {
	Reference        string                  `json:"reference,omitempty"`
	CheckoutURL      string                  `json:"checkout_url,omitempty"`
	AuthorizationURL string                  `json:"authorization_url,omitempty"`
	AccessCode       string                  `json:"access_code,omitempty"`
	Processor        HostedCheckoutProcessor `json:"processor,omitempty"`
	ChargeCurrency   string                  `json:"charge_currency,omitempty"`
	ChargeAmount     *float64                `json:"charge_amount,omitempty"` // display only
	AmountUsd        *float64                `json:"amount_usd,omitempty"`
}

// PackageValuePayment is the goods value paid with the delivery.
type PackageValuePayment struct {
	Amount MoneyWire     `json:"amount"`
	Debits []WalletDebit `json:"debits"`
}

// MultiStopPaymentStatus is PAID or PENDING.
type MultiStopPaymentStatus string

const (
	MultiStopPaymentPaid    MultiStopPaymentStatus = "PAID"
	MultiStopPaymentPending MultiStopPaymentStatus = "PENDING"
)

// MultiStopPayment is the creator's payment. Only Status is always present: a
// replay after 24 h returns only Status (and Debits). WalletChannel is set on
// PAID; CheckoutURL and HostedCheckout on PENDING.
type MultiStopPayment struct {
	Status         MultiStopPaymentStatus `json:"status"`
	Reference      string                 `json:"reference,omitempty"`
	Payer          FeePayer               `json:"payer,omitempty"`
	Due            *MoneyWire             `json:"due,omitempty"`
	PackageValue   *PackageValuePayment   `json:"packageValue,omitempty"`
	Debits         []WalletDebit          `json:"debits,omitempty"`
	WalletChannel  WalletChannel          `json:"walletChannel,omitempty"`
	CheckoutURL    *string                `json:"checkoutUrl,omitempty"`
	HostedCheckout *HostedCheckoutSession `json:"hostedCheckout,omitempty"`
}

// RecipientPaymentStatus is the status of the recipient's part of the fee.
type RecipientPaymentStatus string

const (
	RecipientPaymentPending RecipientPaymentStatus = "PENDING"
	RecipientPaymentPaid    RecipientPaymentStatus = "PAID"
	RecipientPaymentExpired RecipientPaymentStatus = "EXPIRED"
	RecipientPaymentFailed  RecipientPaymentStatus = "FAILED"
)

// RecipientPayment is the recipient's part of the fee (feePayer RECIPIENT or SPLIT).
type RecipientPayment struct {
	Status      RecipientPaymentStatus `json:"status"`
	Amount      MoneyWire              `json:"amount"`
	CheckoutURL *string                `json:"checkoutUrl"`
}

// MultiStopDeliveryResult is the response of CreateMultiStopDelivery. Payment
// and Recipient are nil when ExternalReference matched a delivery you already made.
type MultiStopDeliveryResult struct {
	Engine    DeliveryEngine    `json:"engine"`
	Delivery  DeliveryDetail    `json:"delivery"`
	Payment   *MultiStopPayment `json:"payment"`
	Recipient *RecipientPayment `json:"recipient"`
}

// ---------------------------------------------------------------- methods

var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,255}$`)

// QuoteMultiStopDelivery prices the stops (POST /api/deliveries/quote). Free; no
// idempotency key, and no currency in the query or the body. Secret key only.
func (c *Client) QuoteMultiStopDelivery(body DeliveryStopsRequest) (MultiStopQuote, error) {
	raw, err := c.request("POST", "/api/deliveries/quote", body, "", nil, nil)
	if err != nil {
		return MultiStopQuote{}, err
	}
	return decodeValue[MultiStopQuote](raw)
}

// CreateMultiStopDelivery books a quote or the stops (POST /api/deliveries).
// opts.IdempotencyKey is required and checked before any request. The body
// never carries a currency; opts.Currency (else the client's display currency)
// goes in the query.
//
// The key makes a retry safe: send the same key and the same body, and you get
// the first delivery back and are charged once. The same key with another body
// is a 409 IDEMPOTENCY_KEY_REUSED: use a new key for a new booking.
func (c *Client) CreateMultiStopDelivery(body CreateMultiStopDelivery, opts CreateMultiStopDeliveryOptions) (MultiStopDeliveryResult, error) {
	if !idempotencyKeyPattern.MatchString(opts.IdempotencyKey) {
		return MultiStopDeliveryResult{}, errors.New("waysdrop: IdempotencyKey must match ^[A-Za-z0-9_.:-]{1,255}$")
	}
	query := map[string]string{"currency": pickCurrency(opts.Currency, c.displayCurrency)}
	raw, err := c.request("POST", "/api/deliveries", body, "", query, map[string]string{"Idempotency-Key": opts.IdempotencyKey})
	if err != nil {
		return MultiStopDeliveryResult{}, err
	}
	return decodeValue[MultiStopDeliveryResult](raw)
}
