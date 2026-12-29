package waysdrop

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Types of the Storefront API (client.Storefront, /api/stores, API 3.1.0).
// Field for field the same as the Node SDK's src/storefront.ts.
//
// Conventions: a field the API sends as null is a pointer; an optional request
// field is left out of the JSON when unset (never sent as null); money is
// MoneyWire (integer minor units in a string, never a float). Enums that come
// back from the server are plain string types: an unknown value decodes
// without failing. Request shapes that name exactly one thing (a stock row's
// identifier, a bag item, a delivery method, a sign-in contact) are built with
// constructors, so an invalid combination cannot be written.

// ---------------------------------------------------------------- paging

// StorefrontPageInfo is the paging block of a list answer. NextCursor is nil on the last page.
type StorefrontPageInfo struct {
	Limit      int     `json:"limit"`
	NextCursor *string `json:"nextCursor"`
}

// StorefrontPage is one page of a list: pass NextCursor back as Cursor.
type StorefrontPage[T any] struct {
	Items []T                `json:"items"`
	Page  StorefrontPageInfo `json:"page"`
}

// StorefrontPageParams are the paging query fields. Zero values are left out.
type StorefrontPageParams struct {
	Limit  int
	Cursor string
}

// ---------------------------------------------------------------- shared shapes

// StorefrontImageSize is one resized copy of an image.
type StorefrontImageSize struct {
	Width int    `json:"width"`
	Webp  string `json:"webp"`
	Avif  string `json:"avif"`
}

// StorefrontImage is a picture with its resized copies.
type StorefrontImage struct {
	URL    string                `json:"url"`
	Width  *int                  `json:"width"`
	Height *int                  `json:"height"`
	Sizes  []StorefrontImageSize `json:"sizes"`
}

// StorefrontWeekday is a day of the week in opening hours (open enum).
type StorefrontWeekday string

const (
	StorefrontSunday    StorefrontWeekday = "SUNDAY"
	StorefrontMonday    StorefrontWeekday = "MONDAY"
	StorefrontTuesday   StorefrontWeekday = "TUESDAY"
	StorefrontWednesday StorefrontWeekday = "WEDNESDAY"
	StorefrontThursday  StorefrontWeekday = "THURSDAY"
	StorefrontFriday    StorefrontWeekday = "FRIDAY"
	StorefrontSaturday  StorefrontWeekday = "SATURDAY"
)

// StorefrontOpeningDay is one day's opening times ("HH:mm").
type StorefrontOpeningDay struct {
	Day    StorefrontWeekday `json:"day"`
	Opens  string            `json:"opens"`
	Closes string            `json:"closes"`
}

// StorefrontHours is shared by stores and branches. OpenNow is nil when unknown.
type StorefrontHours struct {
	OpenNow *bool `json:"openNow"`
	// TakingOrders is false while suspended, switched off or "Unavailable", and
	// during a planned holiday.
	TakingOrders bool    `json:"takingOrders"`
	OpensAt      *string `json:"opensAt"`
	// ClosedUntil is when it opens again after a planned holiday; else nil.
	ClosedUntil  *string                `json:"closedUntil"`
	Timezone     string                 `json:"timezone"`
	OpeningHours []StorefrontOpeningDay `json:"openingHours"`
}

// StorefrontReturnPayer says who pays for a return (open enum).
type StorefrontReturnPayer string

const (
	StorefrontReturnPaidByStore    StorefrontReturnPayer = "STORE"
	StorefrontReturnPaidByCustomer StorefrontReturnPayer = "CUSTOMER"
	StorefrontReturnPaidBySplit    StorefrontReturnPayer = "SPLIT"
)

// StorefrontSupport is a store's support contact.
type StorefrontSupport struct {
	Email *string `json:"email"`
	Phone *string `json:"phone"`
}

// StorefrontStoreReturnPolicy is a store's return policy.
type StorefrontStoreReturnPolicy struct {
	Accepted      bool                   `json:"accepted"`
	WindowDays    *int                   `json:"windowDays"`
	Note          *string                `json:"note"`
	PaidBy        *StorefrontReturnPayer `json:"paidBy"`
	StoreShareBps *int                   `json:"storeShareBps"`
}

// StorefrontStore is a store's profile (GET /api/stores, GET /api/stores/{storeId}).
type StorefrontStore struct {
	StorefrontHours
	ID           string                       `json:"id"`
	Name         *string                      `json:"name"`
	Tag          *string                      `json:"tag"`
	Tagline      *string                      `json:"tagline"`
	Logo         *StorefrontImage             `json:"logo"`
	Description  *string                      `json:"description"`
	Currency     string                       `json:"currency"`
	Support      StorefrontSupport            `json:"support"`
	ReturnPolicy *StorefrontStoreReturnPolicy `json:"returnPolicy"`
	UpdatedAt    string                       `json:"updatedAt"`
}

// StorefrontBranchAddress is a branch's postal address.
type StorefrontBranchAddress struct {
	Line1       string  `json:"line1"`
	Line2       *string `json:"line2"`
	City        *string `json:"city"`
	State       *string `json:"state"`
	PostalCode  *string `json:"postalCode"`
	Country     string  `json:"country"`
	CountryCode *string `json:"countryCode"`
}

// StorefrontLatLng is a point on the map.
type StorefrontLatLng struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Lon is the longitude under the name delivery addresses use (the API's lon).
// It is the same value as Lng.
func (p StorefrontLatLng) Lon() float64 { return p.Lng }

// StorefrontBranch is a place the store sells from. Main is true for the store itself.
type StorefrontBranch struct {
	StorefrontHours
	ID        string                   `json:"id"`
	Name      *string                  `json:"name"`
	Main      bool                     `json:"main"`
	Address   *StorefrontBranchAddress `json:"address"`
	Location  *StorefrontLatLng        `json:"location"`
	Pickup    bool                     `json:"pickup"`
	UpdatedAt string                   `json:"updatedAt"`
}

// StorefrontStockState is how much of an item is left (open enum).
type StorefrontStockState string

const (
	StorefrontInStock   StorefrontStockState = "IN_STOCK"
	StorefrontLowStock  StorefrontStockState = "LOW_STOCK"
	StorefrontSoldOut   StorefrontStockState = "SOLD_OUT"
	StorefrontUnlimited StorefrontStockState = "UNLIMITED"
)

// StorefrontVariant is one buyable variant. ID is nil for a product without variants.
type StorefrontVariant struct {
	ID          *string              `json:"id"`
	SKU         *string              `json:"sku"`
	Options     map[string]string    `json:"options"`
	Image       *StorefrontImage     `json:"image"`
	Price       MoneyWire            `json:"price"`
	CompareAt   *MoneyWire           `json:"compareAt"`
	OfferEndsAt *string              `json:"offerEndsAt"`
	Currency    string               `json:"currency"`
	Available   *int                 `json:"available"`
	StockState  StorefrontStockState `json:"stockState"`
}

// StorefrontAttribute is a product attribute, and a tag filter of ListProducts.
type StorefrontAttribute struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// StorefrontProductOption is an option name with its values.
type StorefrontProductOption struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

// StorefrontProduct is a published product.
type StorefrontProduct struct {
	ID           string                    `json:"id"`
	Slug         string                    `json:"slug"`
	Name         string                    `json:"name"`
	SKU          *string                   `json:"sku"`
	Description  *string                   `json:"description"`
	Images       []StorefrontImage         `json:"images"`
	Category     []string                  `json:"category"`
	Attributes   []StorefrontAttribute     `json:"attributes"`
	Options      []StorefrontProductOption `json:"options"`
	Variants     []StorefrontVariant       `json:"variants"`
	NeedsChoices bool                      `json:"needsChoices"`
	// Condition is NEW or USED; nil when the store has not said.
	Condition *string `json:"condition"`
	// TakesPriceOffers: a signed-in shopper can offer a lower price now (PriceOffers.Make).
	TakesPriceOffers bool   `json:"takesPriceOffers"`
	WeightGrams      int    `json:"weightGrams"`
	UpdatedAt        string `json:"updatedAt"`
}

// ---------------------------------------------------------------- offers

// StorefrontOfferKind is an offer's mechanic (open enum).
type StorefrontOfferKind string

const (
	StorefrontOfferKindDiscount     StorefrontOfferKind = "DISCOUNT"
	StorefrontOfferKindBXGY         StorefrontOfferKind = "BXGY"
	StorefrontOfferKindQtyTiers     StorefrontOfferKind = "QTY_TIERS"
	StorefrontOfferKindSpendTiers   StorefrontOfferKind = "SPEND_TIERS"
	StorefrontOfferKindGift         StorefrontOfferKind = "GIFT"
	StorefrontOfferKindFreeDelivery StorefrontOfferKind = "FREE_DELIVERY"
)

// StorefrontOfferAppliesTo says what an offer takes money off (open enum).
type StorefrontOfferAppliesTo string

const (
	StorefrontAppliesToItems       StorefrontOfferAppliesTo = "ITEMS"
	StorefrontAppliesToDeliveryFee StorefrontOfferAppliesTo = "DELIVERY_FEE"
	StorefrontAppliesToServiceFee  StorefrontOfferAppliesTo = "SERVICE_FEE"
)

// StorefrontOfferAudience says who an offer is for (open enum). The list carries only
// EVERYONE and PAST_BUYERS (a buyer with a delivered order from the store).
type StorefrontOfferAudience string

const (
	StorefrontAudienceEveryone   StorefrontOfferAudience = "EVERYONE"
	StorefrontAudiencePastBuyers StorefrontOfferAudience = "PAST_BUYERS"
)

// StorefrontOfferBuyGet is a "buy N, get M" rule.
type StorefrontOfferBuyGet struct {
	Buy int `json:"buy"`
	Get int `json:"get"`
}

// StorefrontOfferTier is one step of a quantity or spend ladder.
type StorefrontOfferTier struct {
	MinQuantity *int       `json:"minQuantity"`
	MinSpend    *MoneyWire `json:"minSpend"`
	PercentOff  *string    `json:"percentOff"`
	AmountOff   *MoneyWire `json:"amountOff"`
}

// StorefrontOfferGift is the free item of a GIFT offer. UnitsLeft is nil when not limited.
type StorefrontOfferGift struct {
	ProductID string `json:"productId"`
	Name      string `json:"name"`
	UnitsLeft *int   `json:"unitsLeft"`
}

// StorefrontOfferProduct names a product an offer covers.
type StorefrontOfferProduct struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// StorefrontOffer is a live offer that checkout applies by itself.
type StorefrontOffer struct {
	ID          string                   `json:"id"`
	Title       string                   `json:"title"`
	Subtitle    string                   `json:"subtitle"`
	Note        *string                  `json:"note"`
	Name        *string                  `json:"name"`
	Description *string                  `json:"description"`
	Kind        StorefrontOfferKind      `json:"kind"`
	AppliesTo   StorefrontOfferAppliesTo `json:"appliesTo"`
	PercentOff  *string                  `json:"percentOff"`
	AmountOff   *MoneyWire               `json:"amountOff"`
	MaxDiscount *MoneyWire               `json:"maxDiscount"`
	BuyGet      *StorefrontOfferBuyGet   `json:"buyGet"`
	Tiers       []StorefrontOfferTier    `json:"tiers"`
	Gift        *StorefrontOfferGift     `json:"gift"`
	MinSpend    *MoneyWire               `json:"minSpend"`
	MaxSpend    *MoneyWire               `json:"maxSpend"`
	Products    []StorefrontOfferProduct `json:"products"`
	Audience    StorefrontOfferAudience  `json:"audience"`
	EndsAt      *string                  `json:"endsAt"`
}

// ---------------------------------------------------------------- stock

// StorefrontBranchStock is what a branch can sell now, for one variant (or one product without variants).
// ProductID and VariantID are the store's own ids, nil for an item only the
// branch sells; VariantID is also nil for a product without variants.
//
// To sell from this branch, quote and order with BranchVariantID, or with
// BranchProductID when that is nil. The store's own ids sell from the main store.
type StorefrontBranchStock struct {
	ProductID *string `json:"productId"`
	VariantID *string `json:"variantId"`
	// BranchProductID is this branch's own id for the product.
	BranchProductID string `json:"branchProductId"`
	// BranchVariantID is this branch's own id for the variant; nil without variants.
	BranchVariantID *string              `json:"branchVariantId"`
	SKU             *string              `json:"sku"`
	Available       *int                 `json:"available"`
	StockState      StorefrontStockState `json:"stockState"`
}

// StorefrontStockRow sets one item's count. It names exactly one of a SKU, a
// variant id and a product id: build it with StockBySKU, StockByVariantID or
// StockByProductID. The zero value is refused before any request.
type StorefrontStockRow struct {
	sku       string
	variantID string
	productID string
	available int
	expected  *int
}

// StockBySKU sets the count of the item with this SKU.
func StockBySKU(sku string, available int) StorefrontStockRow {
	return StorefrontStockRow{sku: sku, available: available}
}

// StockByVariantID sets the count of a variant (the store's or the branch's variant id).
func StockByVariantID(variantID string, available int) StorefrontStockRow {
	return StorefrontStockRow{variantID: variantID, available: available}
}

// StockByProductID sets the count of a product without variants.
func StockByProductID(productID string, available int) StorefrontStockRow {
	return StorefrontStockRow{productID: productID, available: available}
}

// WithExpected makes the row compare-and-set: it is written only if the available
// Waysdrop lists is still expected (the available you last read: min(product, variant)
// for a variant capped by its product), read under the lock. Otherwise the row comes
// back CONFLICT with STOCK_CHANGED and Available set to the current listed figure.
func (r StorefrontStockRow) WithExpected(expected int) StorefrontStockRow {
	r.expected = &expected
	return r
}

// MarshalJSON writes the one identifier that is set; it fails when none or several are.
func (r StorefrontStockRow) MarshalJSON() ([]byte, error) {
	set := 0
	for _, s := range []string{r.sku, r.variantID, r.productID} {
		if s != "" {
			set++
		}
	}
	if set != 1 {
		return nil, errors.New("waysdrop: a stock row needs exactly one of sku, variantId and productId (use StockBySKU, StockByVariantID or StockByProductID)")
	}
	return json.Marshal(struct {
		SKU       string `json:"sku,omitempty"`
		VariantID string `json:"variantId,omitempty"`
		ProductID string `json:"productId,omitempty"`
		Available int    `json:"available"`
		Expected  *int   `json:"expected,omitempty"`
	}{r.sku, r.variantID, r.productID, r.available, r.expected})
}

// StorefrontStockRowErrorCode is why a stock row failed (open enum).
type StorefrontStockRowErrorCode string

const (
	StockRowStockChanged    StorefrontStockRowErrorCode = "STOCK_CHANGED"
	StockRowNotFound        StorefrontStockRowErrorCode = "NOT_FOUND"
	StockRowAmbiguousSKU    StorefrontStockRowErrorCode = "AMBIGUOUS_SKU"
	StockRowVariantRequired StorefrontStockRowErrorCode = "VARIANT_REQUIRED"
	StockRowDuplicateRow    StorefrontStockRowErrorCode = "DUPLICATE_ROW"
	StockRowOneIdentifier   StorefrontStockRowErrorCode = "ONE_IDENTIFIER"
	StockRowTryAgain        StorefrontStockRowErrorCode = "TRY_AGAIN"
	StockRowRefused         StorefrontStockRowErrorCode = "REFUSED"
)

// StorefrontStockResultStatus is the outcome of one stock row (open enum).
type StorefrontStockResultStatus string

const (
	StockResultUpdated   StorefrontStockResultStatus = "UPDATED"
	StockResultUnchanged StorefrontStockResultStatus = "UNCHANGED"
	StockResultConflict  StorefrontStockResultStatus = "CONFLICT"
	StockResultFailed    StorefrontStockResultStatus = "FAILED"
)

// StorefrontStockRowError is why one stock row failed.
type StorefrontStockRowError struct {
	Code    StorefrontStockRowErrorCode `json:"code"`
	Message string                      `json:"message"`
}

// StorefrontStockResult is the outcome of one row; Index is its place in your request.
type StorefrontStockResult struct {
	Index     int                         `json:"index"`
	Status    StorefrontStockResultStatus `json:"status"`
	Available *int                        `json:"available"`
	Error     *StorefrontStockRowError    `json:"error"`
}

// StorefrontStockPushResult is the answer of Stock.Set: 200 even when rows fail, so read each row.
type StorefrontStockPushResult struct {
	Updated   int                     `json:"updated"`
	Unchanged int                     `json:"unchanged"`
	Conflicts int                     `json:"conflicts"`
	Failed    int                     `json:"failed"`
	Items     []StorefrontStockResult `json:"items"`
}

// ---------------------------------------------------------------- product sync

// StorefrontSyncPrice is a price in integer minor units (a whole number above 0, as text).
type StorefrontSyncPrice struct {
	AmountMinor string `json:"amountMinor"`
	Currency    string `json:"currency"`
}

// StorefrontSyncVariant is one variant of a synced product. Options is required.
type StorefrontSyncVariant struct {
	SKU     string               `json:"sku,omitempty"`
	Options map[string]string    `json:"options"`
	Price   *StorefrontSyncPrice `json:"price,omitempty"`
	Image   string               `json:"image,omitempty"`
}

// StorefrontSyncStatus is the status a synced product is left in.
type StorefrontSyncStatus string

const (
	StorefrontSyncPublished   StorefrontSyncStatus = "PUBLISHED"
	StorefrontSyncUnpublished StorefrontSyncStatus = "UNPUBLISHED"
)

// StorefrontSyncCondition says whether a synced product is new or used.
type StorefrontSyncCondition string

const (
	StorefrontSyncConditionNew  StorefrontSyncCondition = "NEW"
	StorefrontSyncConditionUsed StorefrontSyncCondition = "USED"
	// StorefrontSyncConditionClear removes the saved condition: it is sent as null.
	StorefrontSyncConditionClear StorefrontSyncCondition = "CLEAR"
)

// MarshalJSON writes StorefrontSyncConditionClear as null.
func (c StorefrontSyncCondition) MarshalJSON() ([]byte, error) {
	if c == StorefrontSyncConditionClear {
		return []byte("null"), nil
	}
	return json.Marshal(string(c))
}

// StorefrontSyncProduct is one product of a sync, found by SKU. A field left
// out keeps its value; a new product needs name, price, images, category and
// weightGrams.
type StorefrontSyncProduct struct {
	SKU         string                    `json:"sku"`
	Name        string                    `json:"name,omitempty"`
	Description string                    `json:"description,omitempty"`
	Price       *StorefrontSyncPrice      `json:"price,omitempty"`
	Images      []string                  `json:"images,omitempty"`
	Category    []string                  `json:"category,omitempty"`
	WeightGrams *int                      `json:"weightGrams,omitempty"`
	Attributes  []StorefrontAttribute     `json:"attributes,omitempty"`
	Options     []StorefrontProductOption `json:"options,omitempty"`
	Variants    []StorefrontSyncVariant   `json:"variants,omitempty"`
	Status      StorefrontSyncStatus      `json:"status,omitempty"`
	// Condition left out keeps the saved one; StorefrontSyncConditionClear removes it.
	Condition StorefrontSyncCondition `json:"condition,omitempty"`
}

// StorefrontProductSyncRequest is the body of Catalogue.SyncProducts.
type StorefrontProductSyncRequest struct {
	BranchID string                  `json:"branchId,omitempty"`
	Products []StorefrontSyncProduct `json:"products"`
}

// StorefrontSyncRowErrorCode is why a product row failed (open enum).
type StorefrontSyncRowErrorCode string

const (
	SyncRowFieldsRequired      StorefrontSyncRowErrorCode = "FIELDS_REQUIRED"
	SyncRowPriceRequired       StorefrontSyncRowErrorCode = "PRICE_REQUIRED"
	SyncRowPriceTooPrecise     StorefrontSyncRowErrorCode = "PRICE_TOO_PRECISE"
	SyncRowCurrencyMismatch    StorefrontSyncRowErrorCode = "CURRENCY_MISMATCH"
	SyncRowAttributesInvalid   StorefrontSyncRowErrorCode = "ATTRIBUTES_INVALID"
	SyncRowOptionsAndVariants  StorefrontSyncRowErrorCode = "OPTIONS_AND_VARIANTS"
	SyncRowOptionTypesChanged  StorefrontSyncRowErrorCode = "OPTION_TYPES_CHANGED"
	SyncRowVariantOptions      StorefrontSyncRowErrorCode = "VARIANT_OPTIONS"
	SyncRowVariantSKURepeated  StorefrontSyncRowErrorCode = "VARIANT_SKU_REPEATED"
	SyncRowVariantImage        StorefrontSyncRowErrorCode = "VARIANT_IMAGE"
	SyncRowImageHostNotAllowed StorefrontSyncRowErrorCode = "IMAGE_HOST_NOT_ALLOWED"
	SyncRowImageRefused        StorefrontSyncRowErrorCode = "IMAGE_REFUSED"
	SyncRowSKUOfDeletedProduct StorefrontSyncRowErrorCode = "SKU_OF_DELETED_PRODUCT"
	SyncRowDuplicateRow        StorefrontSyncRowErrorCode = "DUPLICATE_ROW"
	SyncRowTryAgain            StorefrontSyncRowErrorCode = "TRY_AGAIN"
	SyncRowRefused             StorefrontSyncRowErrorCode = "REFUSED"
)

// StorefrontSyncResultStatus is the outcome of one product row (open enum).
type StorefrontSyncResultStatus string

const (
	SyncResultCreated   StorefrontSyncResultStatus = "CREATED"
	SyncResultUpdated   StorefrontSyncResultStatus = "UPDATED"
	SyncResultUnchanged StorefrontSyncResultStatus = "UNCHANGED"
	SyncResultFailed    StorefrontSyncResultStatus = "FAILED"
)

// StorefrontSyncRowError is why one product row failed.
type StorefrontSyncRowError struct {
	Code    StorefrontSyncRowErrorCode `json:"code"`
	Message string                     `json:"message"`
}

// StorefrontSyncResult is the outcome of one product row.
type StorefrontSyncResult struct {
	Index         int                        `json:"index"`
	SKU           string                     `json:"sku"`
	Status        StorefrontSyncResultStatus `json:"status"`
	ProductID     *string                    `json:"productId"`
	ImagesPending bool                       `json:"imagesPending"`
	Error         *StorefrontSyncRowError    `json:"error"`
}

// StorefrontProductSyncResult is the answer of Catalogue.SyncProducts: 200 even when rows fail.
type StorefrontProductSyncResult struct {
	Created   int                    `json:"created"`
	Updated   int                    `json:"updated"`
	Unchanged int                    `json:"unchanged"`
	Failed    int                    `json:"failed"`
	Items     []StorefrontSyncResult `json:"items"`
}

// ---------------------------------------------------------------- bag, delivery, quote

// StorefrontPinSource says where an address pin came from (request enum).
type StorefrontPinSource string

const (
	StorefrontPinConfirmed StorefrontPinSource = "CONFIRMED_PIN"
	StorefrontPinGPS       StorefrontPinSource = "GPS"
	StorefrontPinPlace     StorefrontPinSource = "PLACE"
	StorefrontPinGeocode   StorefrontPinSource = "GEOCODE"
)

// StorefrontAddressInput is a delivery address. Unset fields are left out.
type StorefrontAddressInput struct {
	Label          string              `json:"label,omitempty"`
	Address        string              `json:"address,omitempty"`
	Floor          string              `json:"floor,omitempty"`
	ContactName    string              `json:"contactName,omitempty"`
	ContactPhone   string              `json:"contactPhone,omitempty"`
	ContactEmail   string              `json:"contactEmail,omitempty"`
	AdditionalNote string              `json:"additionalNote,omitempty"`
	Lat            *float64            `json:"lat,omitempty"`
	Lon            *float64            `json:"lon,omitempty"`
	GooglePlaceID  string              `json:"googlePlaceId,omitempty"`
	PinSource      StorefrontPinSource `json:"pinSource,omitempty"`
	GPSAccuracyM   *int                `json:"gpsAccuracyM,omitempty"`
	GPSFixAt       string              `json:"gpsFixAt,omitempty"`
}

// StorefrontBagItemOption picks values of one product option group.
type StorefrontBagItemOption struct {
	OptionID string   `json:"optionId"`
	ItemIDs  []string `json:"itemIds"`
}

// StorefrontBagItem is one line of a bag: a variant (BagItemVariant, with its
// product id optional) or a product without variants (BagItemProduct). The
// zero value is refused before any request.
type StorefrontBagItem struct {
	variantID    string
	productID    string
	quantity     int
	options      []StorefrontBagItemOption
	priceOfferID string
}

// BagItemVariant buys a variant of a product.
func BagItemVariant(variantID string, quantity int) StorefrontBagItem {
	return StorefrontBagItem{variantID: variantID, quantity: quantity}
}

// BagItemProduct buys a product that has no variants.
func BagItemProduct(productID string, quantity int) StorefrontBagItem {
	return StorefrontBagItem{productID: productID, quantity: quantity}
}

// WithProductID adds the variant's product id. It has no effect on a BagItemProduct.
func (i StorefrontBagItem) WithProductID(productID string) StorefrontBagItem {
	if i.variantID != "" {
		i.productID = productID
	}
	return i
}

// WithOptions sets the product's option choices.
func (i StorefrontBagItem) WithOptions(options ...StorefrontBagItemOption) StorefrontBagItem {
	i.options = options
	return i
}

// AtPriceOffer buys at the price agreed on this offer (StorefrontPriceOffer.CanOrder).
// It needs the shopper token and the offer's own variant, options and
// quantity, and never falls back to the full price.
func (i StorefrontBagItem) AtPriceOffer(offerID string) StorefrontBagItem {
	i.priceOfferID = offerID
	return i
}

var errNoBagItem = errors.New("waysdrop: a bag item needs a variantId or a productId (use BagItemVariant or BagItemProduct)")

// MarshalJSON writes variantId (with the optional productId) or productId alone.
func (i StorefrontBagItem) MarshalJSON() ([]byte, error) {
	if i.variantID == "" && i.productID == "" {
		return nil, errNoBagItem
	}
	return json.Marshal(struct {
		VariantID    string                    `json:"variantId,omitempty"`
		ProductID    string                    `json:"productId,omitempty"`
		Quantity     int                       `json:"quantity"`
		Options      []StorefrontBagItemOption `json:"options,omitempty"`
		PriceOfferID string                    `json:"priceOfferId,omitempty"`
	}{i.variantID, i.productID, i.quantity, i.options, i.priceOfferID})
}

// StorefrontSpeed is a delivery speed (open enum, as returned in deliveryChoices).
type StorefrontSpeed string

const (
	StorefrontSpeedPriority  StorefrontSpeed = "PRIORITY"
	StorefrontSpeedStandard  StorefrontSpeed = "STANDARD"
	StorefrontSpeedScheduled StorefrontSpeed = "SCHEDULED"
)

// StorefrontImmediateSpeed is the speed of a delivery that is not scheduled.
// SCHEDULED is not one of them: it has its own shape, StorefrontScheduledDelivery.
type StorefrontImmediateSpeed string

const (
	StorefrontImmediatePriority StorefrontImmediateSpeed = "PRIORITY"
	StorefrontImmediateStandard StorefrontImmediateSpeed = "STANDARD"
)

// StorefrontDelivery is how the bag reaches the shopper. It has three shapes,
// the types StorefrontDeliveryNow, StorefrontScheduledDelivery and
// StorefrontPickup; nothing else implements it.
type StorefrontDelivery interface {
	storefrontDelivery()
}

// StorefrontDeliveryNow is a delivery with no date or slot. Speed (PRIORITY or
// STANDARD) is left out when empty.
type StorefrontDeliveryNow struct {
	Address *StorefrontAddressInput
	Speed   StorefrontImmediateSpeed
	Notes   string
}

// StorefrontScheduledDelivery is a delivery at a date ("YYYY-MM-DD") and slot
// ("10:00 - 12:00", at least an hour). It is sent with speed SCHEDULED.
type StorefrontScheduledDelivery struct {
	Address *StorefrontAddressInput
	Date    string
	Slot    string
	Notes   string
}

// StorefrontPickup is collection at a branch; it takes only a branch id and notes.
// Every item must be sold by that branch: use its own ids (StorefrontBranchStock).
type StorefrontPickup struct {
	BranchID string
	Notes    string
}

func (StorefrontDeliveryNow) storefrontDelivery()       {}
func (StorefrontScheduledDelivery) storefrontDelivery() {}
func (StorefrontPickup) storefrontDelivery()            {}

// MarshalJSON writes method DELIVERY and the fields of this shape.
func (d StorefrontDeliveryNow) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Method  string                   `json:"method"`
		Address *StorefrontAddressInput  `json:"address,omitempty"`
		Speed   StorefrontImmediateSpeed `json:"speed,omitempty"`
		Notes   string                   `json:"notes,omitempty"`
	}{"DELIVERY", d.Address, d.Speed, d.Notes})
}

// MarshalJSON writes method DELIVERY, speed SCHEDULED, the date and the slot; it fails without a date or a slot.
func (d StorefrontScheduledDelivery) MarshalJSON() ([]byte, error) {
	if d.Date == "" || d.Slot == "" {
		return nil, errors.New("waysdrop: a scheduled delivery needs a Date and a Slot")
	}
	return json.Marshal(struct {
		Method  string                  `json:"method"`
		Address *StorefrontAddressInput `json:"address,omitempty"`
		Speed   StorefrontSpeed         `json:"speed"`
		Date    string                  `json:"date"`
		Slot    string                  `json:"slot"`
		Notes   string                  `json:"notes,omitempty"`
	}{"DELIVERY", d.Address, StorefrontSpeedScheduled, d.Date, d.Slot, d.Notes})
}

// MarshalJSON writes method PICKUP, the branch id and the notes.
func (d StorefrontPickup) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Method   string `json:"method"`
		BranchID string `json:"branchId,omitempty"`
		Notes    string `json:"notes,omitempty"`
	}{"PICKUP", d.BranchID, d.Notes})
}

// StorefrontQuoteRequest is the body of Orders.Quote. Delivery may be nil.
type StorefrontQuoteRequest struct {
	Items    []StorefrontBagItem `json:"items"`
	Codes    []string            `json:"codes,omitempty"`
	Delivery StorefrontDelivery  `json:"delivery,omitempty"`
}

// StorefrontLineIssueCode is why a bag line or shipment cannot be bought (open enum).
type StorefrontLineIssueCode string

const (
	LineIssueInsufficientStock     StorefrontLineIssueCode = "INSUFFICIENT_STOCK"
	LineIssueProductUnavailable    StorefrontLineIssueCode = "PRODUCT_UNAVAILABLE"
	LineIssueStoreUnavailable      StorefrontLineIssueCode = "STORE_UNAVAILABLE"
	LineIssueDeliveryBlocked       StorefrontLineIssueCode = "DELIVERY_BLOCKED"
	LineIssuePickupUnavailable     StorefrontLineIssueCode = "PICKUP_UNAVAILABLE"
	LineIssueInvalidOptions        StorefrontLineIssueCode = "INVALID_OPTIONS"
	LineIssuePriceOfferUnavailable StorefrontLineIssueCode = "PRICE_OFFER_UNAVAILABLE"
)

// StorefrontBagLineIssue is the problem of one bag line. Available is the count left, when it applies.
type StorefrontBagLineIssue struct {
	Code      StorefrontLineIssueCode `json:"code"`
	Message   string                  `json:"message"`
	Available *int                    `json:"available"`
	// Reason is set on PRICE_OFFER_UNAVAILABLE: what is wrong with the price
	// offer. "" (sent as null) on any other issue.
	Reason StorefrontPriceOfferMissReason `json:"reason,omitempty"`
}

// StorefrontPriceSource is what set a line's price: the store's price, a
// promotion (deal, offer or gift), or an agreed price offer (open enum).
type StorefrontPriceSource string

const (
	StorefrontPriceSourceList       StorefrontPriceSource = "LIST"
	StorefrontPriceSourceOffer      StorefrontPriceSource = "OFFER"
	StorefrontPriceSourcePriceOffer StorefrontPriceSource = "PRICE_OFFER"
)

// StorefrontBagLine is one priced line of a shipment. Item is its index in your request; nil for a gift.
type StorefrontBagLine struct {
	Item        *int                  `json:"item"`
	ProductID   string                `json:"productId"`
	VariantID   *string               `json:"variantId"`
	Name        string                `json:"name"`
	Quantity    int                   `json:"quantity"`
	UnitPrice   MoneyWire             `json:"unitPrice"`
	Gross       MoneyWire             `json:"gross"`
	Discount    MoneyWire             `json:"discount"`
	Net         MoneyWire             `json:"net"`
	PriceSource StorefrontPriceSource `json:"priceSource"`
	// PriceOfferID is set only when PriceSource is PRICE_OFFER.
	PriceOfferID *string                 `json:"priceOfferId"`
	GiftOfferID  *string                 `json:"giftOfferId"`
	Issue        *StorefrontBagLineIssue `json:"issue"`
}

// StorefrontPickupPlace is where a pickup order is collected.
type StorefrontPickupPlace struct {
	AddressLine1 string   `json:"addressLine1"`
	Area         *string  `json:"area"`
	Landmark     *string  `json:"landmark"`
	CountryCode  *string  `json:"countryCode"`
	Lat          *float64 `json:"lat"`
	Lon          *float64 `json:"lon"`
}

// StorefrontPodBlock is why pay on delivery is unavailable (open enum).
type StorefrontPodBlock string

const (
	PodBlockStoreOff         StorefrontPodBlock = "STORE_OFF"
	PodBlockPickup           StorefrontPodBlock = "PICKUP"
	PodBlockOverLimit        StorefrontPodBlock = "OVER_LIMIT"
	PodBlockUnderMinimum     StorefrontPodBlock = "UNDER_MINIMUM"
	PodBlockBuyerBlocked     StorefrontPodBlock = "BUYER_BLOCKED"
	PodBlockNothingToCollect StorefrontPodBlock = "NOTHING_TO_COLLECT"
	PodBlockPhoneRequired    StorefrontPodBlock = "PHONE_REQUIRED"
	PodBlockUnavailable      StorefrontPodBlock = "UNAVAILABLE"
)

// StorefrontShipmentMethod is DELIVERY or PICKUP (open enum).
type StorefrontShipmentMethod string

const (
	StorefrontMethodDelivery StorefrontShipmentMethod = "DELIVERY"
	StorefrontMethodPickup   StorefrontShipmentMethod = "PICKUP"
)

// StorefrontShipmentStatus says whether a shipment is priced (open enum).
type StorefrontShipmentStatus string

const (
	ShipmentPriced       StorefrontShipmentStatus = "PRICED"
	ShipmentNeedsAddress StorefrontShipmentStatus = "NEEDS_ADDRESS"
	ShipmentBlocked      StorefrontShipmentStatus = "BLOCKED"
)

// StorefrontShipmentOpening is whether the branch is open for this shipment.
type StorefrontShipmentOpening struct {
	IsOpenNow  *bool   `json:"isOpenNow"`
	OpensAt    *string `json:"opensAt"`
	OpensLabel *string `json:"opensLabel"`
	// ClosedUntil is when the seller is back from a planned holiday; it takes no
	// orders until then. nil otherwise.
	ClosedUntil *string `json:"closedUntil"`
	// ClosedUntilLabel is the same in the seller's time, ready to show.
	ClosedUntilLabel *string `json:"closedUntilLabel"`
}

// StorefrontShipmentPickup says whether the shipment can be collected, and where.
type StorefrontShipmentPickup struct {
	Available bool                   `json:"available"`
	Location  *StorefrontPickupPlace `json:"location"`
}

// StorefrontShipmentPayOnDelivery says whether the shipment can be paid on delivery.
type StorefrontShipmentPayOnDelivery struct {
	Available bool                `json:"available"`
	Reason    *StorefrontPodBlock `json:"reason"`
	Collect   *MoneyWire          `json:"collect"`
}

// StorefrontShipmentIssue is a problem of a whole shipment.
type StorefrontShipmentIssue struct {
	Code    StorefrontLineIssueCode `json:"code"`
	Message string                  `json:"message"`
}

// StorefrontShipment is the part of a bag one branch fulfils.
type StorefrontShipment struct {
	BranchID          string                          `json:"branchId"`
	Name              string                          `json:"name"`
	Method            StorefrontShipmentMethod        `json:"method"`
	Status            StorefrontShipmentStatus        `json:"status"`
	Fee               MoneyWire                       `json:"fee"`
	FeeBeforeDiscount MoneyWire                       `json:"feeBeforeDiscount"`
	ServiceFee        MoneyWire                       `json:"serviceFee"`
	Total             MoneyWire                       `json:"total"`
	DistanceKm        *float64                        `json:"distanceKm"`
	EtaSeconds        *int                            `json:"etaSeconds"`
	Opening           StorefrontShipmentOpening       `json:"opening"`
	Pickup            StorefrontShipmentPickup        `json:"pickup"`
	PayOnDelivery     StorefrontShipmentPayOnDelivery `json:"payOnDelivery"`
	Issues            []StorefrontShipmentIssue       `json:"issues"`
	Lines             []StorefrontBagLine             `json:"lines"`
}

// StorefrontCodeRefusal is why a discount code was not applied (open enum).
type StorefrontCodeRefusal string

const (
	CodeRefusalUnknownCode          StorefrontCodeRefusal = "UNKNOWN_CODE"
	CodeRefusalNotForTheseStores    StorefrontCodeRefusal = "NOT_FOR_THESE_STORES"
	CodeRefusalNotForTheseItems     StorefrontCodeRefusal = "NOT_FOR_THESE_ITEMS"
	CodeRefusalNotEligible          StorefrontCodeRefusal = "NOT_ELIGIBLE"
	CodeRefusalMisconfigured        StorefrontCodeRefusal = "MISCONFIGURED"
	CodeRefusalOnePlatformCode      StorefrontCodeRefusal = "ONE_PLATFORM_CODE"
	CodeRefusalOneStoreCodePerStore StorefrontCodeRefusal = "ONE_STORE_CODE_PER_STORE"
	CodeRefusalUsedUp               StorefrontCodeRefusal = "USED_UP"
	CodeRefusalOwnStore             StorefrontCodeRefusal = "OWN_STORE"
	CodeRefusalStoreFundedOnly      StorefrontCodeRefusal = "STORE_FUNDED_ONLY"
	CodeRefusalNotApplied           StorefrontCodeRefusal = "NOT_APPLIED"
)

// StorefrontAppliedOffer is an offer or code that took money off the bag.
type StorefrontAppliedOffer struct {
	ID   *string `json:"id"`
	Name *string `json:"name"`
	Code *string `json:"code"`
	// Kind is how it works, as in the list of offers.
	Kind StorefrontOfferKind `json:"kind"`
	// Mechanic is the same as Kind, under its first name.
	Mechanic StorefrontOfferKind `json:"mechanic"`
	Saving   MoneyWire           `json:"saving"`
}

// StorefrontRefusedCode is a code that was not applied, and why.
type StorefrontRefusedCode struct {
	Code       string                `json:"code"`
	ReasonCode StorefrontCodeRefusal `json:"reasonCode"`
	Reason     string                `json:"reason"`
}

// StorefrontOfferProgress says how close the bag is to an offer.
type StorefrontOfferProgress struct {
	OfferID string `json:"offerId"`
	// Kind is how it works, as in the list of offers.
	Kind StorefrontOfferKind `json:"kind"`
	// Mechanic is the same as Kind, under its first name.
	Mechanic    StorefrontOfferKind `json:"mechanic"`
	Text        string              `json:"text"`
	MoreUnits   *int                `json:"moreUnits"`
	MoreAmount  *MoneyWire          `json:"moreAmount"`
	ProgressBps int                 `json:"progressBps"`
}

// StorefrontDeliveryChoice is a speed the shopper can pick. Needs lists what is missing ("date", "slot").
type StorefrontDeliveryChoice struct {
	Speed     StorefrontSpeed `json:"speed"`
	Available bool            `json:"available"`
	Needs     []string        `json:"needs"`
	Fee       *MoneyWire      `json:"fee"`
	Total     *MoneyWire      `json:"total"`
}

// StorefrontQuoteTotals are the amounts of the whole bag.
type StorefrontQuoteTotals struct {
	Items         MoneyWire `json:"items"`
	Discount      MoneyWire `json:"discount"`
	Delivery      MoneyWire `json:"delivery"`
	ServiceFee    MoneyWire `json:"serviceFee"`
	Total         MoneyWire `json:"total"`
	DueNow        MoneyWire `json:"dueNow"`
	DueOnDelivery MoneyWire `json:"dueOnDelivery"`
}

// StorefrontBagQuote prices a bag. Send ExpectedTotalMinor back when you create the order.
type StorefrontBagQuote struct {
	Currency           string                     `json:"currency"`
	Orderable          bool                       `json:"orderable"`
	Shipments          []StorefrontShipment       `json:"shipments"`
	Offers             []StorefrontAppliedOffer   `json:"offers"`
	RefusedCodes       []StorefrontRefusedCode    `json:"refusedCodes"`
	Progress           []StorefrontOfferProgress  `json:"progress"`
	DeliveryChoices    []StorefrontDeliveryChoice `json:"deliveryChoices"`
	Totals             StorefrontQuoteTotals      `json:"totals"`
	ExpectedTotalMinor string                     `json:"expectedTotalMinor"`
}

// ---------------------------------------------------------------- shoppers

// StorefrontContact is how a shopper signs in: a phone (StorefrontPhone) or
// an email (StorefrontEmail), exactly one. A nil contact is refused before any request.
type StorefrontContact interface {
	storefrontContact()
}

// StorefrontPhone is a phone number with its country code, for example +2348000000000.
type StorefrontPhone string

// StorefrontEmail is an email address, for example shopper@example.com.
type StorefrontEmail string

func (StorefrontPhone) storefrontContact() {}
func (StorefrontEmail) storefrontContact() {}

// storefrontContactJSON is the one key a contact adds to a request body.
func storefrontContactJSON(c StorefrontContact) (key, value string, err error) {
	switch v := c.(type) {
	case StorefrontPhone:
		return "phone", string(v), nil
	case StorefrontEmail:
		return "email", string(v), nil
	default:
		return "", "", errors.New("waysdrop: a contact is required: StorefrontPhone or StorefrontEmail")
	}
}

// StorefrontLoginCodeRequest is the body of Shoppers.SendCode. ShopperIP is the shopper's address, when you have it.
type StorefrontLoginCodeRequest struct {
	Contact   StorefrontContact
	ShopperIP string
}

// MarshalJSON writes the contact's key and shopperIp.
func (r StorefrontLoginCodeRequest) MarshalJSON() ([]byte, error) {
	key, value, err := storefrontContactJSON(r.Contact)
	if err != nil {
		return nil, err
	}
	body := map[string]string{key: value}
	if r.ShopperIP != "" {
		body["shopperIp"] = r.ShopperIP
	}
	return json.Marshal(body)
}

// StorefrontLoginCodeChannel is how the code was sent (open enum).
type StorefrontLoginCodeChannel string

const (
	LoginCodeSMS   StorefrontLoginCodeChannel = "sms"
	LoginCodeEmail StorefrontLoginCodeChannel = "email"
)

// StorefrontLoginCodeSent is the answer of Shoppers.SendCode. Send LoginID back to Verify with the code.
type StorefrontLoginCodeSent struct {
	LoginID          string                     `json:"loginId"`
	Channel          StorefrontLoginCodeChannel `json:"channel"`
	ExpiresInSeconds int                        `json:"expiresInSeconds"`
}

// StorefrontVerifyRequest is the body of Shoppers.Verify: the same contact as
// SendCode, the loginId and the 6-digit code. On staging the code is always 000000.
type StorefrontVerifyRequest struct {
	Contact StorefrontContact
	LoginID string
	Code    string
}

// MarshalJSON writes the contact's key, loginId and code.
func (r StorefrontVerifyRequest) MarshalJSON() ([]byte, error) {
	key, value, err := storefrontContactJSON(r.Contact)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]string{key: value, "loginId": r.LoginID, "code": r.Code})
}

// StorefrontShopperSession is the answer of Shoppers.Verify. Keep ShopperToken
// server side and pass it per call; it is sent as the X-Shopper-Token header.
// It works only with this API key and store, and it never changes. It ends 30
// minutes after its last use, at the latest 2 hours after sign-in, or at once
// with Shoppers.SignOut.
type StorefrontShopperSession struct {
	ShopperToken string `json:"shopperToken"`
	// ExpiresAt is when the token ends if it is not used again. Every call with
	// the token moves it, never past SessionEndsAt.
	ExpiresAt string `json:"expiresAt"`
	// SessionEndsAt is when it ends however much it is used.
	SessionEndsAt string `json:"sessionEndsAt"`
	// CanOrder is false for an email sign-in, which can read orders but not
	// order or book a return.
	CanOrder bool `json:"canOrder"`
}

// String is the session without its token.
func (s StorefrontShopperSession) String() string {
	return fmt.Sprintf("%+v", s)
}

// StorefrontOrderStatus is an order's status (open enum).
type StorefrontOrderStatus string

const (
	OrderStatusPendingPayment StorefrontOrderStatus = "PENDING_PAYMENT"
	OrderStatusPending        StorefrontOrderStatus = "PENDING"
	OrderStatusConfirmed      StorefrontOrderStatus = "CONFIRMED"
	OrderStatusProcessing     StorefrontOrderStatus = "PROCESSING"
	OrderStatusCompleted      StorefrontOrderStatus = "COMPLETED"
	OrderStatusDeclined       StorefrontOrderStatus = "DECLINED"
	OrderStatusCancelled      StorefrontOrderStatus = "CANCELLED"
)

// StorefrontPaymentState is an order's payment state (open enum).
type StorefrontPaymentState string

const (
	PaymentStatePending       StorefrontPaymentState = "PENDING"
	PaymentStatePaid          StorefrontPaymentState = "PAID"
	PaymentStatePayOnDelivery StorefrontPaymentState = "PAY_ON_DELIVERY"
	PaymentStateNotPaid       StorefrontPaymentState = "NOT_PAID"
	PaymentStateRefunding     StorefrontPaymentState = "REFUNDING"
	PaymentStateRefunded      StorefrontPaymentState = "REFUNDED"
)

// StorefrontOrderSummary is one order in a list.
type StorefrontOrderSummary struct {
	OrderID     string                   `json:"orderId"`
	OrderNumber string                   `json:"orderNumber"`
	BranchID    string                   `json:"branchId"`
	BranchName  *string                  `json:"branchName"`
	Status      StorefrontOrderStatus    `json:"status"`
	Method      StorefrontShipmentMethod `json:"method"`
	PlacedAt    string                   `json:"placedAt"`
	Total       MoneyWire                `json:"total"`
	Payment     StorefrontPaymentState   `json:"payment"`
	// CheckoutID is the payment this order belongs to: orders paid together
	// share it, and the webhooks carry it. nil on an old order.
	CheckoutID *string `json:"checkoutId"`
	// PaymentReference is the ref your return page gets. Orders paid together
	// share it. nil on an old order.
	PaymentReference *string `json:"paymentReference"`
}

// StorefrontOrderListItem is one order of Orders.List.
type StorefrontOrderListItem struct {
	StorefrontOrderSummary
	// UpdatedAt is the last change to the order, its delivery or its refund:
	// what UpdatedSince asks.
	UpdatedAt string `json:"updatedAt"`
}

// StorefrontShopper is the signed-in shopper with their orders (a page).
type StorefrontShopper struct {
	Name  *string `json:"name"`
	Phone *string `json:"phone"`
	Email *string `json:"email"`
	// CanOrder is false for an email sign-in.
	CanOrder bool `json:"canOrder"`
	// ExpiresAt is when the token ends if it is not used again, as this call left it.
	ExpiresAt string `json:"expiresAt"`
	// SessionEndsAt is when it ends however much it is used: 2 hours after sign-in.
	SessionEndsAt string                                 `json:"sessionEndsAt"`
	Orders        StorefrontPage[StorefrontOrderSummary] `json:"orders"`
}

// StorefrontSignedOut is the answer of Shoppers.SignOut. SignedOut is always true.
type StorefrontSignedOut struct {
	SignedOut bool `json:"signedOut"`
}

// ---------------------------------------------------------------- orders

// StorefrontCreateOrderRequest is the body of Orders.Create. Currency and
// ExpectedTotalMinor are the quote's. PayOnDelivery is left out when nil.
type StorefrontCreateOrderRequest struct {
	Items              []StorefrontBagItem `json:"items"`
	Codes              []string            `json:"codes,omitempty"`
	Delivery           StorefrontDelivery  `json:"delivery"`
	ExpectedTotalMinor string              `json:"expectedTotalMinor"`
	Currency           string              `json:"currency"`
	PayOnDelivery      *bool               `json:"payOnDelivery,omitempty"`
	// ReturnURL is where the payment page sends the shopper, with
	// ?ref=<PaymentReference> added. Coming back is not proof of payment: read
	// the order.
	ReturnURL string `json:"returnUrl"`
	CancelURL string `json:"cancelUrl"`
}

// StorefrontPlacedOrder is one order of a placed bag (one per branch).
type StorefrontPlacedOrder struct {
	OrderID     string                `json:"orderId"`
	OrderNumber string                `json:"orderNumber"`
	BranchID    string                `json:"branchId"`
	Status      StorefrontOrderStatus `json:"status"`
	Total       MoneyWire             `json:"total"`
}

// StorefrontOrderPlaced is the answer of Orders.Create. Send the shopper to PaymentURL when it is set.
type StorefrontOrderPlaced struct {
	Orders []StorefrontPlacedOrder `json:"orders"`
	// CheckoutID is the payment these orders share. Orders and webhooks carry it too.
	CheckoutID string `json:"checkoutId"`
	// PaymentReference is the ref your return page gets. Save it, with
	// CheckoutID, to match the shopper who comes back. It can be nil.
	PaymentReference *string   `json:"paymentReference"`
	Total            MoneyWire `json:"total"`
	DueNow           MoneyWire `json:"dueNow"`
	DueOnDelivery    MoneyWire `json:"dueOnDelivery"`
	PaymentURL       *string   `json:"paymentUrl"`
	CancelURLUsed    *bool     `json:"cancelUrlUsed"`
	PayBefore        *string   `json:"payBefore"`
}

// StorefrontPreparation is the store's progress on an order (open enum).
type StorefrontPreparation string

const (
	PreparationPreparing      StorefrontPreparation = "PREPARING"
	PreparationReadyForPickup StorefrontPreparation = "READY_FOR_PICKUP"
)

// StorefrontOrderItem is one line of an order.
type StorefrontOrderItem struct {
	OrderItemID  string                `json:"orderItemId"`
	ProductID    *string               `json:"productId"`
	VariantID    *string               `json:"variantId"`
	Name         string                `json:"name"`
	Quantity     int                   `json:"quantity"`
	Gift         bool                  `json:"gift"`
	PriceSource  StorefrontPriceSource `json:"priceSource"`
	PriceOfferID *string               `json:"priceOfferId"`
	Total        *MoneyWire            `json:"total"`
}

// StorefrontOrderTotals are an order's totals.
type StorefrontOrderTotals struct {
	Total         MoneyWire `json:"total"`
	DueOnDelivery MoneyWire `json:"dueOnDelivery"`
}

// StorefrontPodStep is where the proof of delivery stands (open enum).
type StorefrontPodStep string

const (
	PodStepNotYet     StorefrontPodStep = "NOT_YET"
	PodStepCodeNeeded StorefrontPodStep = "CODE_NEEDED"
	PodStepDone       StorefrontPodStep = "DONE"
	PodStepNotNeeded  StorefrontPodStep = "NOT_NEEDED"
)

// StorefrontProofOfDelivery is an order's proof of delivery.
type StorefrontProofOfDelivery struct {
	Step        StorefrontPodStep `json:"step"`
	CompletedAt *string           `json:"completedAt"`
}

// StorefrontOrderPickup is a pickup order's collection details.
type StorefrontOrderPickup struct {
	Location  *StorefrontPickupPlace `json:"location"`
	ReadyAt   *string                `json:"readyAt"`
	CollectBy *string                `json:"collectBy"`
	Expired   bool                   `json:"expired"`
}

// StorefrontOrder is one order in full. DeliveryStatus is nil until a delivery exists.
type StorefrontOrder struct {
	StorefrontOrderSummary
	Preparation     *StorefrontPreparation    `json:"preparation"`
	DeliveryStatus  *DeliveryStatus           `json:"deliveryStatus"`
	Items           []StorefrontOrderItem     `json:"items"`
	Totals          StorefrontOrderTotals     `json:"totals"`
	PaymentURL      *string                   `json:"paymentUrl"`
	PayBefore       *string                   `json:"payBefore"`
	TrackingURL     *string                   `json:"trackingUrl"`
	ProofOfDelivery StorefrontProofOfDelivery `json:"proofOfDelivery"`
	Pickup          *StorefrontOrderPickup    `json:"pickup"`
}

// ---------------------------------------------------------------- returns

// StorefrontReturnReason is why a shopper returns items (request enum).
type StorefrontReturnReason string

const (
	ReturnReasonWrongItem      StorefrontReturnReason = "WRONG_ITEM"
	ReturnReasonDamaged        StorefrontReturnReason = "DAMAGED"
	ReturnReasonNotAsDescribed StorefrontReturnReason = "NOT_AS_DESCRIBED"
	ReturnReasonChangedMind    StorefrontReturnReason = "CHANGED_MIND"
	ReturnReasonOther          StorefrontReturnReason = "OTHER"
)

// StorefrontReturnIneligibleReason is why an order cannot be returned (open enum).
type StorefrontReturnIneligibleReason string

const (
	ReturnIneligibleNoReturnPolicy     StorefrontReturnIneligibleReason = "NO_RETURN_POLICY"
	ReturnIneligibleReturnsNotAccepted StorefrontReturnIneligibleReason = "RETURNS_NOT_ACCEPTED"
	ReturnIneligibleNotDelivered       StorefrontReturnIneligibleReason = "NOT_DELIVERED"
	ReturnIneligibleWindowClosed       StorefrontReturnIneligibleReason = "WINDOW_CLOSED"
	ReturnIneligibleReturnExists       StorefrontReturnIneligibleReason = "RETURN_EXISTS"
	ReturnIneligibleNotSupported       StorefrontReturnIneligibleReason = "NOT_SUPPORTED"
	ReturnIneligibleNeedsSupport       StorefrontReturnIneligibleReason = "NEEDS_SUPPORT"
)

// StorefrontReturnFee is the fee of the courier trip back and who pays it.
type StorefrontReturnFee struct {
	Total       MoneyWire `json:"total"`
	StorePays   MoneyWire `json:"storePays"`
	ShopperPays MoneyWire `json:"shopperPays"`
}

// StorefrontRefundStatus is where a refund stands (open enum).
// DUE: the refund is on its way. DECLINED: no refund. NEEDS_SUPPORT: Waysdrop
// support is finishing it by hand, so it is not a "no".
type StorefrontRefundStatus string

const (
	RefundAwaitingStore StorefrontRefundStatus = "AWAITING_STORE"
	RefundDisputed      StorefrontRefundStatus = "DISPUTED"
	RefundDue           StorefrontRefundStatus = "DUE"
	RefundRefunded      StorefrontRefundStatus = "REFUNDED"
	RefundDeclined      StorefrontRefundStatus = "DECLINED"
	RefundNeedsSupport  StorefrontRefundStatus = "NEEDS_SUPPORT"
)

// StorefrontReturnItem is an order line that can be returned.
type StorefrontReturnItem struct {
	OrderItemID string  `json:"orderItemId"`
	ProductID   *string `json:"productId"`
	Name        string  `json:"name"`
	Quantity    int     `json:"quantity"`
}

// StorefrontReturnStatus is the status of the courier trip of a return (open enum).
type StorefrontReturnStatus string

const (
	ReturnStatusRequestCreated     StorefrontReturnStatus = "REQUEST_CREATED"
	ReturnStatusAssigning          StorefrontReturnStatus = "ASSIGNING"
	ReturnStatusPackageAssigned    StorefrontReturnStatus = "PACKAGE_ASSIGNED"
	ReturnStatusPackageCollected   StorefrontReturnStatus = "PACKAGE_COLLECTED"
	ReturnStatusInTransit          StorefrontReturnStatus = "IN_TRANSIT"
	ReturnStatusDelivered          StorefrontReturnStatus = "DELIVERED"
	ReturnStatusPartiallyDelivered StorefrontReturnStatus = "PARTIALLY_DELIVERED"
	ReturnStatusReturned           StorefrontReturnStatus = "RETURNED"
	ReturnStatusCancelled          StorefrontReturnStatus = "CANCELLED"
)

// StorefrontReturnReasonDetail is the reason the shopper gave.
type StorefrontReturnReasonDetail struct {
	Reason     StorefrontReturnReason `json:"reason"`
	Note       *string                `json:"note"`
	StoreFault bool                   `json:"storeFault"`
}

// StorefrontRefundAmounts splits a refund. Amounts is nil until the refund is worked out.
type StorefrontRefundAmounts struct {
	Items    MoneyWire `json:"items"`
	Cover    MoneyWire `json:"cover"`
	Deducted MoneyWire `json:"deducted"`
	Buyer    MoneyWire `json:"buyer"`
	Store    MoneyWire `json:"store"`
}

// StorefrontRefund is the refund of a return.
type StorefrontRefund struct {
	Status           StorefrontRefundStatus   `json:"status"`
	ReceivedAt       string                   `json:"receivedAt"`
	StoreDecideBy    string                   `json:"storeDecideBy"`
	StoreConfirmedAt *string                  `json:"storeConfirmedAt"`
	Amounts          *StorefrontRefundAmounts `json:"amounts"`
	SettledAt        *string                  `json:"settledAt"`
}

// StorefrontActiveReturn is a return in progress.
type StorefrontActiveReturn struct {
	Status       StorefrontReturnStatus        `json:"status"`
	Fee          StorefrontReturnFee           `json:"fee"`
	ReturnReason *StorefrontReturnReasonDetail `json:"returnReason"`
	Refund       *StorefrontRefund             `json:"refund"`
}

// StorefrontReturn is an order's return state. Reason says why it is not Eligible.
type StorefrontReturn struct {
	OrderID      string                            `json:"orderId"`
	Eligible     bool                              `json:"eligible"`
	Reason       *StorefrontReturnIneligibleReason `json:"reason"`
	ReturnBy     *string                           `json:"returnBy"`
	Items        []StorefrontReturnItem            `json:"items"`
	Reasons      []StorefrontReturnReason          `json:"reasons"`
	ActiveReturn *StorefrontActiveReturn           `json:"activeReturn"`
}

// StorefrontReturnQuoteItem is one order line and how many to return.
type StorefrontReturnQuoteItem struct {
	OrderItemID string `json:"orderItemId"`
	Quantity    int    `json:"quantity"`
}

// StorefrontReturnQuoteRequest is the body of Returns.Quote.
type StorefrontReturnQuoteRequest struct {
	Items  []StorefrontReturnQuoteItem `json:"items"`
	Reason StorefrontReturnReason      `json:"reason"`
	Note   string                      `json:"note,omitempty"`
}

// StorefrontReturnQuote prices a return. Book it with its QuoteID before ExpiresAt.
type StorefrontReturnQuote struct {
	QuoteID   string              `json:"quoteId"`
	ExpiresAt string              `json:"expiresAt"`
	Fee       StorefrontReturnFee `json:"fee"`
	Bookable  bool                `json:"bookable"`
}

// StorefrontReturnBookRequest is the body of Returns.Book.
type StorefrontReturnBookRequest struct {
	QuoteID string                 `json:"quoteId"`
	Reason  StorefrontReturnReason `json:"reason"`
}
