package waysdrop

type DisplayMoneyLocal struct {
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
	Symbol   string  `json:"symbol,omitempty"`
	// IsStale is true when the exchange rate is older than it should be.
	IsStale bool `json:"isStale,omitempty"`
	// FromSnapshot is true when the amount comes from the rate saved at the time.
	FromSnapshot bool `json:"fromSnapshot,omitempty"`
}

type DisplayMoney struct {
	USD   float64            `json:"usd"`
	Local *DisplayMoneyLocal `json:"local,omitempty"`
}

type DistanceInfo struct {
	DistanceKm float64 `json:"distanceKm"`
	EtaSeconds float64 `json:"etaSeconds"`
}

type GeoLocation struct {
	ID            string  `json:"id,omitempty"`
	AddressLine1  string  `json:"addressLine1,omitempty"`
	LgaOrCity     string  `json:"lgaOrCity,omitempty"`
	State         string  `json:"state,omitempty"`
	Country       string  `json:"country,omitempty"`
	CountryCode   string  `json:"countryCode,omitempty"`
	Lat           float64 `json:"lat,omitempty"`
	Lon           float64 `json:"lon,omitempty"`
	GooglePlaceID string  `json:"googlePlaceId,omitempty"`
}

type CountryLocation struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Country     string `json:"country"`
	CountryCode string `json:"countryCode"`
}

type StateLocation struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	State       string `json:"state"`
	Country     string `json:"country"`
	CountryCode string `json:"countryCode"`
}

type CityLocation struct {
	LocationID  string  `json:"locationId,omitempty"`
	Value       string  `json:"value"`
	Country     string  `json:"country"`
	CountryCode string  `json:"countryCode"`
	Lat         float64 `json:"lat,omitempty"`
	Lon         float64 `json:"lon,omitempty"`
	LgaOrCity   string  `json:"lgaOrCity,omitempty"`
	State       string  `json:"state,omitempty"`
}

type FleetType struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Icon        *string `json:"icon,omitempty"`
	Description *string `json:"description,omitempty"`
}

type RouteDataResponse struct {
	Distance    DistanceInfo `json:"distance"`
	RouteType   string       `json:"routeType"`
	Origin      GeoLocation  `json:"origin"`
	Destination GeoLocation  `json:"destination"`
}

type PricingResponse struct {
	Distance  DistanceInfo           `json:"distance"`
	RouteType string                 `json:"routeType"`
	Costs     map[string]interface{} `json:"costs"`
}

// PackageWeightUnit is a package weight unit: 1 t = 1000 kg; 1 l counts as 0.98 kg.
type PackageWeightUnit string

const (
	PackageWeightKg    PackageWeightUnit = "kg"
	PackageWeightGram  PackageWeightUnit = "g"
	PackageWeightPound PackageWeightUnit = "lb"
	PackageWeightTonne PackageWeightUnit = "t"
	PackageWeightLitre PackageWeightUnit = "l"
)

// PackageWeightInput is one unit's weight as stated, for the "weight" key of a
// CreateOrUpdatePackage body (required on create). Value is a decimal string
// above 0 with at most 5 decimal places. Package size was removed in API 3.0.0:
// a body carrying "size" is 400 PACKAGE_SIZE_REMOVED.
type PackageWeightInput struct {
	Value string            `json:"value"`
	Unit  PackageWeightUnit `json:"unit"`
}

// PackageWeightDetail is the weight as entered; kg (an estimate) when no unit was stored.
type PackageWeightDetail struct {
	Kg      string `json:"kg"`
	Display struct {
		Value string            `json:"value"`
		Unit  PackageWeightUnit `json:"unit"`
	} `json:"display"`
}

type DeliveryPackage struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Quantity     int                  `json:"quantity"`
	Weight       interface{}          `json:"weight"` // stored kg
	WeightDetail *PackageWeightDetail `json:"weightDetail,omitempty"`
	Value        interface{}          `json:"value"`
	ValueDisplay *DisplayMoney        `json:"valueDisplay,omitempty"`
}

type DeliverySummary struct {
	ID          string       `json:"id"`
	TrackingID  string       `json:"trackingId"`
	Status      string       `json:"status"`
	Type        string       `json:"type,omitempty"`
	RouteType   string       `json:"routeType,omitempty"`
	DeliveryFee interface{}  `json:"deliveryFee,omitempty"`
	Origin      *GeoLocation `json:"origin,omitempty"`
	Destination *GeoLocation `json:"destination,omitempty"`
}

type DeliveryDetail struct {
	DeliverySummary
	DeliverySteps []map[string]interface{} `json:"deliverySteps,omitempty"`
	Proofs        []map[string]interface{} `json:"proofs,omitempty"`
	FleetType     *FleetType               `json:"fleetType,omitempty"`
	P2PDelivery   map[string]interface{}   `json:"p2pDelivery,omitempty"`
	Courier       map[string]interface{}   `json:"courier,omitempty"`
	// Engine is V2 or LEGACY (see IsV2). Stops (visiting order), PlanVersion
	// and Outcome are set only on V2 deliveries.
	Engine      DeliveryEngine `json:"engine,omitempty"`
	Stops       []DeliveryStop `json:"stops,omitempty"`
	PlanVersion *int           `json:"planVersion,omitempty"`
	Outcome     *DropOutcome   `json:"outcome,omitempty"`
}

// DeliveryRequestPaymentStatus says where your part of the payment stands (open enum).
type DeliveryRequestPaymentStatus string

const (
	// DeliveryRequestPaid: you paid, or you owe nothing (the recipient pays it all).
	DeliveryRequestPaid DeliveryRequestPaymentStatus = "PAID"
	// DeliveryRequestPending: the CHECKOUT is not paid yet.
	DeliveryRequestPending DeliveryRequestPaymentStatus = "PENDING"
)

// DeliveryRequestDebit is what was taken from one wallet: Amount in the
// wallet's currency, Covers in the delivery's.
type DeliveryRequestDebit struct {
	Amount MoneyWire `json:"amount"`
	Covers MoneyWire `json:"covers"`
}

// DeliveryRequestPackageValue is the package value taken with the fee (payPackageValue).
type DeliveryRequestPackageValue struct {
	Amount MoneyWire              `json:"amount"`
	Debits []DeliveryRequestDebit `json:"debits"`
}

// DeliveryRequestPayment is your part of the payment of a
// CreateDeliveryRequest. A retry with the same IdempotencyKey can leave out
// every field but Status.
type DeliveryRequestPayment struct {
	Status DeliveryRequestPaymentStatus `json:"status"`
	// Method is how the delivery was paid. "" on a retry when you owed nothing.
	Method PaymentMethod `json:"method,omitempty"`
	// WalletChannel is MERCHANT when money was taken from your merchant wallet.
	WalletChannel string `json:"walletChannel,omitempty"`
	// Reference is as in the payment.* webhooks. "" when you owe nothing.
	Reference string `json:"reference,omitempty"`
	// Due is your part of the delivery fee; 0 when the recipient pays it all.
	Due *MoneyWire `json:"due,omitempty"`
	// Debits is what was taken from each wallet (WALLET).
	Debits       []DeliveryRequestDebit       `json:"debits,omitempty"`
	PackageValue *DeliveryRequestPackageValue `json:"packageValue,omitempty"`
}

// DeliveryRequestQuote is the price of the delivery. Total is the whole fee,
// whoever pays it, in the delivery's currency; it can be nil.
type DeliveryRequestQuote struct {
	Total *MoneyWire `json:"total"`
}

type CreateDeliveryResponse struct {
	ID               string           `json:"id"`
	Status           string           `json:"status"`
	TotalWeight      interface{}      `json:"totalWeight,omitempty"`
	TotalValue       interface{}      `json:"totalValue,omitempty"`
	DeliveryID       string           `json:"deliveryId,omitempty"`
	Delivery         *DeliverySummary `json:"delivery,omitempty"`
	Processor        string           `json:"processor,omitempty"`
	Reference        string           `json:"reference,omitempty"`
	ChargeCurrency   string           `json:"charge_currency,omitempty"`
	ChargeAmount     float64          `json:"charge_amount,omitempty"`
	AuthorizationURL string           `json:"authorization_url,omitempty"`
	CheckoutURL      string           `json:"checkout_url,omitempty"`
	// Engine, Payment and Quote are unset when externalReference matched an older delivery.
	Engine  DeliveryEngine          `json:"engine,omitempty"`
	Payment *DeliveryRequestPayment `json:"payment,omitempty"`
	Quote   *DeliveryRequestQuote   `json:"quote,omitempty"`
}

type CancelDeliveryResponse struct {
	Delivery map[string]string `json:"delivery"`
}

// CollectionLinkChannel is where a collection link went (open enum: ignore one you don't know).
type CollectionLinkChannel string

const (
	CollectionLinkSMS      CollectionLinkChannel = "SMS"
	CollectionLinkWhatsApp CollectionLinkChannel = "WHATSAPP"
	CollectionLinkEmail    CollectionLinkChannel = "EMAIL"
)

// ResendCollectionLinkResponse is the answer of ResendCollectionLink.
// ExpiresAt is when the new link stops working.
type ResendCollectionLinkResponse struct {
	SentTo    []CollectionLinkChannel `json:"sentTo"`
	ExpiresAt string                  `json:"expiresAt"`
}

type MerchantWallet struct {
	ID             string        `json:"id"`
	CurrencyCode   string        `json:"currencyCode"`
	Balance        string        `json:"balance"`
	BalanceDisplay *DisplayMoney `json:"balanceDisplay,omitempty"`
}

type PaymentCheckoutResponse struct {
	Processor        string  `json:"processor"`
	Reference        string  `json:"reference"`
	ChargeCurrency   string  `json:"charge_currency"`
	ChargeAmount     float64 `json:"charge_amount"`
	AuthorizationURL string  `json:"authorization_url,omitempty"`
	CheckoutURL      string  `json:"checkout_url,omitempty"`
	// Credit is what your wallet gets when the payment is made; nil when the API
	// sent none.
	Credit *MinorAmount `json:"credit"`
}

// MinorAmount is money as integer minor units in a text, with its currency.
type MinorAmount struct {
	Minor    string `json:"minor"`
	Currency string `json:"currency"`
}

type StoreProfile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Tag  string `json:"tag"`
}

type AccountSummary struct {
	UserID                     string        `json:"userId"`
	CountryCode                string        `json:"countryCode"`
	DisplayCurrency            string        `json:"displayCurrency"`
	MerchantWalletCurrencyCode string        `json:"merchantWalletCurrencyCode"`
	StoreProfile               *StoreProfile `json:"storeProfile"`
}

type ExchangeRateResponse struct {
	From    string  `json:"from"`
	To      string  `json:"to"`
	Rate    float64 `json:"rate"`
	IsStale bool    `json:"isStale,omitempty"`
}

type ConvertCurrencyResponse struct {
	From            string  `json:"from"`
	To              string  `json:"to"`
	Amount          float64 `json:"amount"`
	ConvertedAmount float64 `json:"convertedAmount"`
	Rate            float64 `json:"rate"`
}

type PaginatedMeta struct {
	Total      int `json:"total"`
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	TotalPages int `json:"totalPages"`
}

type ListDeliveriesResponse struct {
	Data []DeliveryListItem `json:"data"`
	Meta PaginatedMeta      `json:"meta"`
}

type WebhookEnvelope struct {
	Event string                 `json:"event"`
	Data  map[string]interface{} `json:"data"`
}
