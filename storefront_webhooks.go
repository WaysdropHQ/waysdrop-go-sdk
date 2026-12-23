package waysdrop

import (
	"encoding/json"
	"fmt"
)

// Storefront webhook v2 events (API 3.1.0). An event says what changed; read
// the rest from the API. These helpers do not verify signatures: check the
// signature of the raw body first, then parse.

// StorefrontWebhookEventType is the type of a Storefront webhook event.
type StorefrontWebhookEventType string

const (
	StorefrontEventProductUpdated    StorefrontWebhookEventType = "product.updated"
	StorefrontEventProductDeleted    StorefrontWebhookEventType = "product.deleted"
	StorefrontEventInventoryUpdated  StorefrontWebhookEventType = "inventory.updated"
	StorefrontEventOfferUpdated      StorefrontWebhookEventType = "offer.updated"
	StorefrontEventStoreUpdated      StorefrontWebhookEventType = "store.updated"
	StorefrontEventPriceOfferUpdated StorefrontWebhookEventType = "price_offer.updated"
)

// StorefrontWebhookEventTypes are the six types, in this order.
var StorefrontWebhookEventTypes = [...]StorefrontWebhookEventType{
	StorefrontEventProductUpdated,
	StorefrontEventProductDeleted,
	StorefrontEventInventoryUpdated,
	StorefrontEventOfferUpdated,
	StorefrontEventStoreUpdated,
	StorefrontEventPriceOfferUpdated,
}

var storefrontEventTypeSet = func() map[StorefrontWebhookEventType]struct{} {
	m := make(map[StorefrontWebhookEventType]struct{}, len(StorefrontWebhookEventTypes))
	for _, t := range StorefrontWebhookEventTypes {
		m[t] = struct{}{}
	}
	return m
}()

// StorefrontProductStatus is a product event's status: PUBLISHED or UNPUBLISHED
// on product.updated, DELETED on product.deleted.
type StorefrontProductStatus string

const (
	StorefrontProductPublished   StorefrontProductStatus = "PUBLISHED"
	StorefrontProductUnpublished StorefrontProductStatus = "UNPUBLISHED"
	StorefrontProductDeleted     StorefrontProductStatus = "DELETED"
)

// StorefrontProductEventObject is the product of product.updated and
// product.deleted, as it last was on sale. Slug, SKU and Name are nil if it never was.
type StorefrontProductEventObject struct {
	Object    string                  `json:"object"`
	ID        string                  `json:"id"`
	StoreID   string                  `json:"storeId"`
	Slug      *string                 `json:"slug"`
	SKU       *string                 `json:"sku"`
	Name      *string                 `json:"name"`
	Status    StorefrontProductStatus `json:"status"`
	UpdatedAt string                  `json:"updatedAt"`
}

// StorefrontInventoryEventObject is the stock row of inventory.updated. Its ID
// is "<branchId>:<item id>", not a UUID: never parse it as one.
type StorefrontInventoryEventObject struct {
	Object     string               `json:"object"`
	ID         string               `json:"id"`
	StoreID    string               `json:"storeId"`
	BranchID   string               `json:"branchId"`
	ProductID  *string              `json:"productId"`
	VariantID  *string              `json:"variantId"`
	SKU        *string              `json:"sku"`
	Available  *int                 `json:"available"`
	StockState StorefrontStockState `json:"stockState"`
	UpdatedAt  string               `json:"updatedAt"`
}

// StorefrontOfferEventObject is the offer of offer.updated.
type StorefrontOfferEventObject struct {
	Object    string  `json:"object"`
	ID        string  `json:"id"`
	StoreID   string  `json:"storeId"`
	Title     *string `json:"title"`
	Live      bool    `json:"live"`
	EndsAt    *string `json:"endsAt"`
	UpdatedAt string  `json:"updatedAt"`
}

// StorefrontReloadList is a list to read again after store.updated (open enum).
type StorefrontReloadList string

const (
	StorefrontReloadProducts  StorefrontReloadList = "products"
	StorefrontReloadInventory StorefrontReloadList = "inventory"
	StorefrontReloadOffers    StorefrontReloadList = "offers"
)

// StorefrontStoreEventObject is the store of store.updated: read every list in Reload again.
type StorefrontStoreEventObject struct {
	Object    string                 `json:"object"`
	ID        string                 `json:"id"`
	Name      *string                `json:"name"`
	Reload    []StorefrontReloadList `json:"reload"`
	UpdatedAt string                 `json:"updatedAt"`
}

// StorefrontPriceOfferEventObject is the price offer of price_offer.updated, as
// one change left it. It never says who the shopper is. Turn is SHOPPER or
// STORE, nil when nobody answers next. LastUnitPrice is the last price for one
// that either side named.
type StorefrontPriceOfferEventObject struct {
	Object          string                     `json:"object"`
	ID              string                     `json:"id"`
	StoreID         string                     `json:"storeId"`
	ProductID       string                     `json:"productId"`
	VariantID       *string                    `json:"variantId"`
	Quantity        int                        `json:"quantity"`
	Status          StorefrontPriceOfferStatus `json:"status"`
	Turn            *string                    `json:"turn"`
	ListUnitPrice   MoneyWire                  `json:"listUnitPrice"`
	LastUnitPrice   MoneyWire                  `json:"lastUnitPrice"`
	AgreedUnitPrice *MoneyWire                 `json:"agreedUnitPrice"`
	ReplyBy         *string                    `json:"replyBy"`
	HoldUntil       *string                    `json:"holdUntil"`
	UpdatedAt       string                     `json:"updatedAt"`
}

// StorefrontWebhookData holds the event's object. Exactly one field is set,
// the one that matches the event's Type: Product for product.updated and
// product.deleted, Inventory, Offer, Store or PriceOffer otherwise.
type StorefrontWebhookData struct {
	Product    *StorefrontProductEventObject
	Inventory  *StorefrontInventoryEventObject
	Offer      *StorefrontOfferEventObject
	Store      *StorefrontStoreEventObject
	PriceOffer *StorefrontPriceOfferEventObject
}

// StorefrontWebhookEvent is the v2 envelope of a Storefront event. Keep the
// highest Sequence for each Data object id and drop anything lower: an event
// can arrive twice, or after a newer one.
type StorefrontWebhookEvent struct {
	ID         string                     `json:"id"`
	Type       StorefrontWebhookEventType `json:"type"`
	APIVersion string                     `json:"apiVersion"`
	CreatedAt  string                     `json:"createdAt"`
	Livemode   bool                       `json:"livemode"`
	Account    struct {
		ID string `json:"id"`
	} `json:"account"`
	Sequence int64                 `json:"sequence"`
	Data     StorefrontWebhookData `json:"data"`
}

// UnmarshalJSON reads the envelope and decodes data.object by type. It fails
// for a type that is not one of the six Storefront types.
func (e *StorefrontWebhookEvent) UnmarshalJSON(raw []byte) error {
	var env struct {
		ID         string                     `json:"id"`
		Type       StorefrontWebhookEventType `json:"type"`
		APIVersion string                     `json:"apiVersion"`
		CreatedAt  string                     `json:"createdAt"`
		Livemode   bool                       `json:"livemode"`
		Account    struct {
			ID string `json:"id"`
		} `json:"account"`
		Sequence int64 `json:"sequence"`
		Data     struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if _, ok := storefrontEventTypeSet[env.Type]; !ok {
		return fmt.Errorf("waysdrop: %q is not a Storefront webhook event type", env.Type)
	}
	var data StorefrontWebhookData
	var err error
	switch env.Type {
	case StorefrontEventProductUpdated, StorefrontEventProductDeleted:
		data.Product = new(StorefrontProductEventObject)
		err = json.Unmarshal(env.Data.Object, data.Product)
	case StorefrontEventInventoryUpdated:
		data.Inventory = new(StorefrontInventoryEventObject)
		err = json.Unmarshal(env.Data.Object, data.Inventory)
	case StorefrontEventOfferUpdated:
		data.Offer = new(StorefrontOfferEventObject)
		err = json.Unmarshal(env.Data.Object, data.Offer)
	case StorefrontEventStoreUpdated:
		data.Store = new(StorefrontStoreEventObject)
		err = json.Unmarshal(env.Data.Object, data.Store)
	case StorefrontEventPriceOfferUpdated:
		data.PriceOffer = new(StorefrontPriceOfferEventObject)
		err = json.Unmarshal(env.Data.Object, data.PriceOffer)
	}
	if err != nil {
		return fmt.Errorf("waysdrop: %s data.object: %w", env.Type, err)
	}
	*e = StorefrontWebhookEvent{
		ID: env.ID, Type: env.Type, APIVersion: env.APIVersion, CreatedAt: env.CreatedAt,
		Livemode: env.Livemode, Account: env.Account, Sequence: env.Sequence, Data: data,
	}
	return nil
}

// ParseStorefrontWebhookEvent decodes a verified Storefront webhook body.
func ParseStorefrontWebhookEvent(rawBody []byte) (StorefrontWebhookEvent, error) {
	var e StorefrontWebhookEvent
	err := json.Unmarshal(rawBody, &e)
	return e, err
}

// IsStorefrontWebhookEvent reports whether event is a Storefront event, and
// when typ is not empty, of that type. event is a StorefrontWebhookEvent (or a
// pointer to one), a decoded JSON object (map[string]any) or the raw JSON body
// ([]byte, json.RawMessage); anything else, nil and strings included, is not.
// It checks the type only (O(1)), never the data, and it does not verify the
// signature: do that on the raw body first.
func IsStorefrontWebhookEvent(event any, typ StorefrontWebhookEventType) bool {
	var got StorefrontWebhookEventType
	switch v := event.(type) {
	case StorefrontWebhookEvent:
		got = v.Type
	case *StorefrontWebhookEvent:
		if v == nil {
			return false
		}
		got = v.Type
	case map[string]any:
		s, _ := v["type"].(string)
		got = StorefrontWebhookEventType(s)
	case []byte:
		got = peekEventType(v)
	case json.RawMessage:
		got = peekEventType(v)
	default:
		return false
	}
	if _, ok := storefrontEventTypeSet[got]; !ok {
		return false
	}
	return typ == "" || got == typ
}

func peekEventType(raw []byte) StorefrontWebhookEventType {
	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return ""
	}
	return StorefrontWebhookEventType(head.Type)
}
