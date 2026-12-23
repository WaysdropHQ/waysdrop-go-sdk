package waysdrop

import (
	"net/url"
	"strconv"
)

// StorefrontPriceOfferStatus is a price offer's state. Open: AWAITING_STORE,
// AWAITING_CUSTOMER and ACCEPTED. Treat an unknown value as ended.
type StorefrontPriceOfferStatus string

const (
	PriceOfferAwaitingStore    StorefrontPriceOfferStatus = "AWAITING_STORE"
	PriceOfferAwaitingCustomer StorefrontPriceOfferStatus = "AWAITING_CUSTOMER"
	PriceOfferAccepted         StorefrontPriceOfferStatus = "ACCEPTED"
	PriceOfferUsed             StorefrontPriceOfferStatus = "USED"
	PriceOfferLapsed           StorefrontPriceOfferStatus = "LAPSED"
	PriceOfferDeclined         StorefrontPriceOfferStatus = "DECLINED"
	PriceOfferWithdrawn        StorefrontPriceOfferStatus = "WITHDRAWN"
	PriceOfferExpired          StorefrontPriceOfferStatus = "EXPIRED"
	PriceOfferCancelled        StorefrontPriceOfferStatus = "CANCELLED"
)

// StorefrontPriceOfferAction is something the shopper can do now (open enum).
type StorefrontPriceOfferAction string

const (
	PriceOfferAccept   StorefrontPriceOfferAction = "ACCEPT"
	PriceOfferCounter  StorefrontPriceOfferAction = "COUNTER"
	PriceOfferDecline  StorefrontPriceOfferAction = "DECLINE"
	PriceOfferWithdraw StorefrontPriceOfferAction = "WITHDRAW"
)

// StorefrontPriceOfferMissReason is why a price offer cannot be used on a line (open enum).
type StorefrontPriceOfferMissReason string

const (
	PriceOfferMissExpired         StorefrontPriceOfferMissReason = "EXPIRED"
	PriceOfferMissQuantityChanged StorefrontPriceOfferMissReason = "QUANTITY_CHANGED"
	PriceOfferMissProductChanged  StorefrontPriceOfferMissReason = "PRODUCT_CHANGED"
	PriceOfferMissCurrency        StorefrontPriceOfferMissReason = "CURRENCY"
	PriceOfferMissInUse           StorefrontPriceOfferMissReason = "IN_USE"
)

// StorefrontPriceOfferWindows is how long each side has to answer, and how long an agreed price is held.
type StorefrontPriceOfferWindows struct {
	StoreReplyHours    int `json:"storeReplyHours"`
	CustomerReplyHours int `json:"customerReplyHours"`
	HoldHours          int `json:"holdHours"`
}

// StorefrontPriceOfferTries are the offers left today on a product. From is when the next opens, with none left.
type StorefrontPriceOfferTries struct {
	Left int     `json:"left"`
	Max  int     `json:"max"`
	From *string `json:"from"`
}

// StorefrontPriceOfferBounds are the prices a shopper may offer for one of an
// item. MinUnitPrice is Waysdrop's rule for every store, never the store's own lowest price.
type StorefrontPriceOfferBounds struct {
	ProductID     string                      `json:"productId"`
	VariantID     *string                     `json:"variantId"`
	Quantity      int                         `json:"quantity"`
	ListUnitPrice MoneyWire                   `json:"listUnitPrice"`
	MinUnitPrice  MoneyWire                   `json:"minUnitPrice"`
	MaxUnitPrice  MoneyWire                   `json:"maxUnitPrice"`
	Step          MoneyWire                   `json:"step"`
	TriesLeft     StorefrontPriceOfferTries   `json:"triesLeft"`
	Windows       StorefrontPriceOfferWindows `json:"windows"`
}

// StorefrontPriceOfferRange are the prices the shopper may counter with.
type StorefrontPriceOfferRange struct {
	Min MoneyWire `json:"min"`
	Max MoneyWire `json:"max"`
}

// StorefrontPriceOfferTryAgain says whether the shopper can make another offer on the item.
type StorefrontPriceOfferTryAgain struct {
	Allowed bool    `json:"allowed"`
	From    *string `json:"from"`
	Reason  *string `json:"reason"`
	Left    int     `json:"left"`
}

// StorefrontPriceOfferStep is one step of the negotiation. By is SHOPPER, STORE or SYSTEM.
type StorefrontPriceOfferStep struct {
	By        string     `json:"by"`
	Action    string     `json:"action"`
	UnitPrice *MoneyWire `json:"unitPrice"`
	At        string     `json:"at"`
}

// StorefrontPriceOffer is a price negotiated for one item. The agreed price is
// for exactly this variant, options and quantity.
type StorefrontPriceOffer struct {
	ID     string                     `json:"id"`
	Status StorefrontPriceOfferStatus `json:"status"`
	// BranchID is the store or branch that sells the item.
	BranchID         string                    `json:"branchId"`
	ProductID        string                    `json:"productId"`
	VariantID        *string                   `json:"variantId"`
	Name             string                    `json:"name"`
	Image            *string                   `json:"image"`
	VariantNames     []string                  `json:"variantNames"`
	Options          []StorefrontBagItemOption `json:"options"`
	Quantity         int                       `json:"quantity"`
	ListUnitPrice    MoneyWire                 `json:"listUnitPrice"`
	ShopperLastPrice *MoneyWire                `json:"shopperLastPrice"`
	StoreLastPrice   *MoneyWire                `json:"storeLastPrice"`
	AgreedUnitPrice  *MoneyWire                `json:"agreedUnitPrice"`
	// ReplyBy is when whoever's turn it is must have answered.
	ReplyBy *string `json:"replyBy"`
	// HoldUntil is until when the agreed price can be bought.
	HoldUntil *string                     `json:"holdUntil"`
	Windows   StorefrontPriceOfferWindows `json:"windows"`
	// DeclineReason: show an unknown value as OTHER.
	DeclineReason *string                      `json:"declineReason"`
	CounterRange  *StorefrontPriceOfferRange   `json:"counterRange"`
	Actions       []StorefrontPriceOfferAction `json:"actions"`
	// CanOrder: buy at the agreed price with StorefrontBagItem.AtPriceOffer.
	CanOrder bool `json:"canOrder"`
	// OrderID is the unpaid order holding the price; cancelled, the price is free again.
	OrderID   *string                       `json:"orderId"`
	TryAgain  *StorefrontPriceOfferTryAgain `json:"tryAgain"`
	History   []StorefrontPriceOfferStep    `json:"history"`
	CreatedAt string                        `json:"createdAt"`
}

// StorefrontDeclinePriceOfferRequest is optional: Reason is PRICE_TOO_HIGH or
// OTHER; Note (at most 200 characters) needs a Reason.
type StorefrontDeclinePriceOfferRequest struct {
	Reason string `json:"reason,omitempty"`
	Note   string `json:"note,omitempty"`
}

// StorefrontPriceOffers are prices a shopper offers your store ("offers"
// elsewhere are promotions). Your store answers in Waysdrop, not here. Every
// call needs opts.ShopperToken; Make, Accept, Counter, Decline and Withdraw
// also need opts.IdempotencyKey and a phone sign-in.
type StorefrontPriceOffers struct{ c *Client }

func priceOfferPath(storeID, rest string) string {
	return storePath(storeID, "/price-offers"+rest)
}

func priceOfferRead[T any](c *Client, path string, opts StorefrontCallOptions) (T, error) {
	h, err := storefrontHeaders(StorefrontCallOptions{ShopperToken: opts.ShopperToken}, shopperRequired, false)
	if err != nil {
		var zero T
		return zero, err
	}
	return storefrontSend[T](c, "GET", path, nil, h)
}

func (s *StorefrontPriceOffers) write(path string, body any, opts StorefrontCallOptions) (StorefrontPriceOffer, error) {
	h, err := storefrontHeaders(opts, shopperRequired, true)
	if err != nil {
		return StorefrontPriceOffer{}, err
	}
	return storefrontSend[StorefrontPriceOffer](s.c, "POST", path, body, h)
}

// Bounds are the prices the shopper may offer for an item (GET .../price-offers/bounds). Options are not sent.
func (s *StorefrontPriceOffers) Bounds(storeID string, item StorefrontBagItem, opts StorefrontCallOptions) (StorefrontPriceOfferBounds, error) {
	if item.variantID == "" && item.productID == "" {
		return StorefrontPriceOfferBounds{}, errNoBagItem
	}
	v := url.Values{"quantity": {strconv.Itoa(item.quantity)}}
	if item.variantID != "" {
		v.Set("variantId", item.variantID)
	}
	if item.productID != "" {
		v.Set("productId", item.productID)
	}
	return priceOfferRead[StorefrontPriceOfferBounds](s.c, withQuery(priceOfferPath(storeID, "/bounds"), v), opts)
}

// Make offers the store unitPriceMinor for ONE of the item (POST .../price-offers),
// in minor units of the listed price's currency. It can come back already answered.
func (s *StorefrontPriceOffers) Make(storeID string, item StorefrontBagItem, unitPriceMinor string, opts StorefrontCallOptions) (StorefrontPriceOffer, error) {
	if item.variantID == "" && item.productID == "" {
		return StorefrontPriceOffer{}, errNoBagItem
	}
	body := struct {
		VariantID      string                    `json:"variantId,omitempty"`
		ProductID      string                    `json:"productId,omitempty"`
		Quantity       int                       `json:"quantity"`
		Options        []StorefrontBagItemOption `json:"options,omitempty"`
		UnitPriceMinor string                    `json:"unitPriceMinor"`
	}{item.variantID, item.productID, item.quantity, item.options, unitPriceMinor}
	return s.write(priceOfferPath(storeID, ""), body, opts)
}

// List is the shopper's price offers at this store, newest first (GET .../price-offers).
func (s *StorefrontPriceOffers) List(storeID string, page *StorefrontPageParams, opts StorefrontCallOptions) (StorefrontPage[StorefrontPriceOffer], error) {
	return priceOfferRead[StorefrontPage[StorefrontPriceOffer]](s.c, withQuery(priceOfferPath(storeID, ""), pageValues(page)), opts)
}

// Get is one price offer (GET .../price-offers/{offerId}).
func (s *StorefrontPriceOffers) Get(storeID, offerID string, opts StorefrontCallOptions) (StorefrontPriceOffer, error) {
	return priceOfferRead[StorefrontPriceOffer](s.c, priceOfferPath(storeID, "/"+url.PathEscape(offerID)), opts)
}

// Accept agrees to the store's price (POST .../{offerId}/accept).
func (s *StorefrontPriceOffers) Accept(storeID, offerID string, opts StorefrontCallOptions) (StorefrontPriceOffer, error) {
	return s.write(priceOfferPath(storeID, "/"+url.PathEscape(offerID)+"/accept"), nil, opts)
}

// Counter answers the store with another price, within CounterRange (POST .../{offerId}/counter).
func (s *StorefrontPriceOffers) Counter(storeID, offerID, unitPriceMinor string, opts StorefrontCallOptions) (StorefrontPriceOffer, error) {
	body := struct {
		UnitPriceMinor string `json:"unitPriceMinor"`
	}{unitPriceMinor}
	return s.write(priceOfferPath(storeID, "/"+url.PathEscape(offerID)+"/counter"), body, opts)
}

// Decline ends the offer (POST .../{offerId}/decline).
func (s *StorefrontPriceOffers) Decline(storeID, offerID string, body StorefrontDeclinePriceOfferRequest, opts StorefrontCallOptions) (StorefrontPriceOffer, error) {
	return s.write(priceOfferPath(storeID, "/"+url.PathEscape(offerID)+"/decline"), body, opts)
}

// Withdraw takes the offer back, or gives up an agreed price no order holds (POST .../{offerId}/withdraw).
func (s *StorefrontPriceOffers) Withdraw(storeID, offerID string, opts StorefrontCallOptions) (StorefrontPriceOffer, error) {
	return s.write(priceOfferPath(storeID, "/"+url.PathEscape(offerID)+"/withdraw"), nil, opts)
}
