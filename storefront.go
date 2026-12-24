package waysdrop

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// StorefrontCallOptions are the per-call headers of the Storefront routes. An
// empty string means "not given". Which of them a route needs is in its doc
// comment; a needed one that is missing or malformed fails before any request.
type StorefrontCallOptions struct {
	// ShopperToken is the token from Shoppers.Verify, sent as X-Shopper-Token
	// (never in the URL, never logged).
	ShopperToken string
	// IdempotencyKey is ^[A-Za-z0-9_.:-]{1,255}$. Use one per write and reuse it on every retry.
	IdempotencyKey string
}

// StorefrontListProductsParams filters Catalogue.ListProducts. Zero values are left out.
type StorefrontListProductsParams struct {
	Limit  int
	Cursor string
	// Q matches words in the name or SKU.
	Q string
	// Category is a category name at any level.
	Category string
	// Tags are attribute filters, all of which must match (at most 5). Sent as repeated tag=key=value.
	Tags []StorefrontAttribute
	// IDs are up to 50 product ids, sent as one comma-joined ids parameter.
	IDs []string
	// UpdatedSince keeps products edited at or after this time (sent in UTC, ISO 8601).
	UpdatedSince time.Time
	// Currency is the display currency of the prices; defaults to the store's.
	Currency string
}

// StorefrontListOffersParams are the query fields of Catalogue.ListOffers. Zero values are left out.
type StorefrontListOffersParams struct {
	Limit    int
	Cursor   string
	Currency string
}

// StorefrontAPI is the Storefront API (/api/stores, API 3.1.0): sell your own
// stores on your own site. Secret key only. These routes never take the
// client's display currency: pass Currency where a call has it.
type StorefrontAPI struct {
	Catalogue   *StorefrontCatalogue
	Stock       *StorefrontStock
	Shoppers    *StorefrontShoppers
	Orders      *StorefrontOrders
	Returns     *StorefrontReturns
	PriceOffers *StorefrontPriceOffers
}

func newStorefrontAPI(c *Client) *StorefrontAPI {
	return &StorefrontAPI{
		Catalogue:   &StorefrontCatalogue{c},
		Stock:       &StorefrontStock{c},
		Shoppers:    &StorefrontShoppers{c},
		Orders:      &StorefrontOrders{c},
		Returns:     &StorefrontReturns{c},
		PriceOffers: &StorefrontPriceOffers{c},
	}
}

// StorefrontCatalogue reads stores, branches, products and offers, and syncs products.
type StorefrontCatalogue struct{ c *Client }

// StorefrontStock reads a branch's stock and sets it row by row.
type StorefrontStock struct{ c *Client }

// StorefrontShoppers signs shoppers in with a one-time code.
type StorefrontShoppers struct{ c *Client }

// StorefrontOrders quotes bags and places and reads orders.
type StorefrontOrders struct{ c *Client }

// StorefrontReturns reads, quotes and books returns.
type StorefrontReturns struct{ c *Client }

// ---------------------------------------------------------------- helpers

const (
	shopperTokenHeader = "X-Shopper-Token"
	idempotencyHeader  = "Idempotency-Key"
)

var errShopperTokenRequired = errors.New("waysdrop: shopperToken is required: sign the shopper in first")

// storefrontHeaders builds the per-call headers: the shopper token (required
// or optional) and, when needIdempotency, the Idempotency-Key. It returns an
// error, before any request, for a missing token or a malformed key.
func storefrontHeaders(opts StorefrontCallOptions, shopper shopperNeed, needIdempotency bool) (map[string]string, error) {
	h := map[string]string{}
	switch {
	case !isPlainSecret(opts.ShopperToken):
		// Not repeated: an HTTP library can put a bad header in its error text.
		return nil, errors.New("waysdrop: shopperToken has a space, a line break or another character that can't be in it. Pass it exactly as Shoppers.Verify gave it")
	case opts.ShopperToken != "":
		h[shopperTokenHeader] = opts.ShopperToken
	case shopper == shopperRequired:
		return nil, errShopperTokenRequired
	}
	if needIdempotency {
		if !idempotencyKeyPattern.MatchString(opts.IdempotencyKey) {
			return nil, errors.New("waysdrop: IdempotencyKey must match ^[A-Za-z0-9_.:-]{1,255}$")
		}
		h[idempotencyHeader] = opts.IdempotencyKey
	}
	if len(h) == 0 {
		return nil, nil
	}
	return h, nil
}

type shopperNeed int

const (
	shopperNone shopperNeed = iota
	shopperOptional
	shopperRequired
)

// storefrontSend sends one Storefront call and decodes its data. It never adds
// the client's display currency.
func storefrontSend[T any](c *Client, method, path string, body any, headers map[string]string) (T, error) {
	raw, err := c.request(method, path, body, "", nil, headers)
	if err != nil {
		var zero T
		return zero, err
	}
	return decodeValue[T](raw)
}

// storePath is /api/stores/{storeId}rest with the id escaped.
func storePath(storeID, rest string) string {
	return "/api/stores/" + url.PathEscape(storeID) + rest
}

// withQuery appends v as a query string (keys sorted, repeated keys in order); no "?" when v is empty.
func withQuery(path string, v url.Values) string {
	if len(v) == 0 {
		return path
	}
	return path + "?" + v.Encode()
}

func addPage(v url.Values, limit int, cursor string) {
	if limit > 0 {
		v.Set("limit", strconv.Itoa(limit))
	}
	if cursor != "" {
		v.Set("cursor", cursor)
	}
}

func pageValues(p *StorefrontPageParams) url.Values {
	v := url.Values{}
	if p != nil {
		addPage(v, p.Limit, p.Cursor)
	}
	return v
}

// ---------------------------------------------------------------- catalogue

// ListStores lists your account's stores (GET /api/stores). It stays open for a store that cannot trade.
func (s *StorefrontCatalogue) ListStores(page *StorefrontPageParams) (StorefrontPage[StorefrontStore], error) {
	return storefrontSend[StorefrontPage[StorefrontStore]](s.c, "GET", withQuery("/api/stores", pageValues(page)), nil, nil)
}

// GetStore is a store's profile, return policy and opening hours (GET /api/stores/{storeId}).
// A store that is suspended, inactive or switched off is 403 STORE_NOT_TRADING.
func (s *StorefrontCatalogue) GetStore(storeID string) (StorefrontStore, error) {
	return storefrontSend[StorefrontStore](s.c, "GET", storePath(storeID, ""), nil, nil)
}

// ListBranches lists where the store sells from (GET .../branches). 403 STORE_NOT_TRADING as GetStore.
func (s *StorefrontCatalogue) ListBranches(storeID string, page *StorefrontPageParams) (StorefrontPage[StorefrontBranch], error) {
	return storefrontSend[StorefrontPage[StorefrontBranch]](s.c, "GET", withQuery(storePath(storeID, "/branches"), pageValues(page)), nil, nil)
}

// ListProducts lists published products, newest first (GET .../products). params may be nil.
// 403 STORE_NOT_TRADING as GetStore.
func (s *StorefrontCatalogue) ListProducts(storeID string, params *StorefrontListProductsParams) (StorefrontPage[StorefrontProduct], error) {
	v := url.Values{}
	if params != nil {
		addPage(v, params.Limit, params.Cursor)
		if params.Q != "" {
			v.Set("q", params.Q)
		}
		if params.Category != "" {
			v.Set("category", params.Category)
		}
		for _, t := range params.Tags {
			v.Add("tag", t.Key+"="+t.Value)
		}
		if len(params.IDs) > 0 {
			v.Set("ids", strings.Join(params.IDs, ","))
		}
		if !params.UpdatedSince.IsZero() {
			v.Set("updatedSince", params.UpdatedSince.UTC().Format("2006-01-02T15:04:05.000Z"))
		}
		if params.Currency != "" {
			v.Set("currency", params.Currency)
		}
	}
	return storefrontSend[StorefrontPage[StorefrontProduct]](s.c, "GET", withQuery(storePath(storeID, "/products"), v), nil, nil)
}

// GetProduct is one published product by id or slug (GET .../products/{idOrSlug}).
// currency is the display currency of the prices ("" = the store's). 403 STORE_NOT_TRADING as GetStore.
func (s *StorefrontCatalogue) GetProduct(storeID, idOrSlug, currency string) (StorefrontProduct, error) {
	v := url.Values{}
	if currency != "" {
		v.Set("currency", currency)
	}
	return storefrontSend[StorefrontProduct](s.c, "GET", withQuery(storePath(storeID, "/products/"+url.PathEscape(idOrSlug)), v), nil, nil)
}

// ListOffers lists live offers that checkout applies by itself and the store pays for
// (GET .../offers), audiences EVERYONE and PAST_BUYERS only. params may be nil.
// 403 STORE_NOT_TRADING as GetStore.
func (s *StorefrontCatalogue) ListOffers(storeID string, params *StorefrontListOffersParams) (StorefrontPage[StorefrontOffer], error) {
	v := url.Values{}
	if params != nil {
		addPage(v, params.Limit, params.Cursor)
		if params.Currency != "" {
			v.Set("currency", params.Currency)
		}
	}
	return storefrontSend[StorefrontPage[StorefrontOffer]](s.c, "GET", withQuery(storePath(storeID, "/offers"), v), nil, nil)
}

// SyncProducts creates and updates products by SKU (POST .../products/sync).
// opts.IdempotencyKey is required and checked before any request. The answer is
// 200 even when rows fail: read each row's Status. 403 STORE_NOT_TRADING as GetStore.
func (s *StorefrontCatalogue) SyncProducts(storeID string, body StorefrontProductSyncRequest, opts StorefrontCallOptions) (StorefrontProductSyncResult, error) {
	h, err := storefrontHeaders(opts, shopperNone, true)
	if err != nil {
		return StorefrontProductSyncResult{}, err
	}
	return storefrontSend[StorefrontProductSyncResult](s.c, "POST", storePath(storeID, "/products/sync"), body, h)
}

// ---------------------------------------------------------------- stock

// List is what a branch can sell now, per variant (GET .../branches/{branchId}/stock).
// Pass the store's own id as branchID for the main store. 403 STORE_NOT_TRADING as GetStore.
func (s *StorefrontStock) List(storeID, branchID string, page *StorefrontPageParams) (StorefrontPage[StorefrontBranchStock], error) {
	return storefrontSend[StorefrontPage[StorefrontBranchStock]](s.c, "GET", withQuery(storePath(storeID, "/branches/"+url.PathEscape(branchID)+"/stock"), pageValues(page)), nil, nil)
}

// Set sets a branch's counts, row by row (PUT .../branches/{branchId}/stock, body {"items": rows}).
// At most 500 rows. opts.IdempotencyKey is required and checked before any
// request. The answer is 200 even when rows fail: read each row's Status.
// 403 STORE_NOT_TRADING as GetStore.
func (s *StorefrontStock) Set(storeID, branchID string, rows []StorefrontStockRow, opts StorefrontCallOptions) (StorefrontStockPushResult, error) {
	h, err := storefrontHeaders(opts, shopperNone, true)
	if err != nil {
		return StorefrontStockPushResult{}, err
	}
	if rows == nil {
		rows = []StorefrontStockRow{}
	}
	body := struct {
		Items []StorefrontStockRow `json:"items"`
	}{rows}
	return storefrontSend[StorefrontStockPushResult](s.c, "PUT", storePath(storeID, "/branches/"+url.PathEscape(branchID)+"/stock"), body, h)
}

// ---------------------------------------------------------------- shoppers

// SendCode sends a 6-digit sign-in code to a phone or an email (POST .../shoppers/login-code).
func (s *StorefrontShoppers) SendCode(storeID string, body StorefrontLoginCodeRequest) (StorefrontLoginCodeSent, error) {
	return storefrontSend[StorefrontLoginCodeSent](s.c, "POST", storePath(storeID, "/shoppers/login-code"), body, nil)
}

// Verify signs the shopper in with the code (POST .../shoppers/verify) and returns the shopper token.
func (s *StorefrontShoppers) Verify(storeID string, body StorefrontVerifyRequest) (StorefrontShopperSession, error) {
	return storefrontSend[StorefrontShopperSession](s.c, "POST", storePath(storeID, "/shoppers/verify"), body, nil)
}

// Me is the signed-in shopper with their orders (GET .../shoppers/me). opts.ShopperToken is required.
func (s *StorefrontShoppers) Me(storeID string, page *StorefrontPageParams, opts StorefrontCallOptions) (StorefrontShopper, error) {
	h, err := storefrontHeaders(opts, shopperRequired, false)
	if err != nil {
		return StorefrontShopper{}, err
	}
	return storefrontSend[StorefrontShopper](s.c, "GET", withQuery(storePath(storeID, "/shoppers/me"), pageValues(page)), nil, h)
}

// ---------------------------------------------------------------- orders

// Quote prices a bag (POST .../quote). opts.ShopperToken is optional: with it, offers the shopper qualifies for are included.
func (s *StorefrontOrders) Quote(storeID string, body StorefrontQuoteRequest, opts StorefrontCallOptions) (StorefrontBagQuote, error) {
	h, err := storefrontHeaders(StorefrontCallOptions{ShopperToken: opts.ShopperToken}, shopperOptional, false)
	if err != nil {
		return StorefrontBagQuote{}, err
	}
	return storefrontSend[StorefrontBagQuote](s.c, "POST", storePath(storeID, "/quote"), body, h)
}

// Create places the order (POST .../orders). opts.ShopperToken and
// opts.IdempotencyKey are both required and checked before any request. A
// total that changed since the quote is 409 TOTAL_CHANGED (Details["total"] is the new one).
func (s *StorefrontOrders) Create(storeID string, body StorefrontCreateOrderRequest, opts StorefrontCallOptions) (StorefrontOrderPlaced, error) {
	h, err := storefrontHeaders(opts, shopperRequired, true)
	if err != nil {
		return StorefrontOrderPlaced{}, err
	}
	return storefrontSend[StorefrontOrderPlaced](s.c, "POST", storePath(storeID, "/orders"), body, h)
}

// Get is one order (GET .../orders/{orderId}). opts.ShopperToken is optional.
func (s *StorefrontOrders) Get(storeID, orderID string, opts StorefrontCallOptions) (StorefrontOrder, error) {
	h, err := storefrontHeaders(StorefrontCallOptions{ShopperToken: opts.ShopperToken}, shopperOptional, false)
	if err != nil {
		return StorefrontOrder{}, err
	}
	return storefrontSend[StorefrontOrder](s.c, "GET", storePath(storeID, "/orders/"+url.PathEscape(orderID)), nil, h)
}

// ---------------------------------------------------------------- returns

// Get is an order's return state (GET .../orders/{orderId}/return). opts.ShopperToken is required.
func (s *StorefrontReturns) Get(storeID, orderID string, opts StorefrontCallOptions) (StorefrontReturn, error) {
	h, err := storefrontHeaders(StorefrontCallOptions{ShopperToken: opts.ShopperToken}, shopperRequired, false)
	if err != nil {
		return StorefrontReturn{}, err
	}
	return storefrontSend[StorefrontReturn](s.c, "GET", storePath(storeID, "/orders/"+url.PathEscape(orderID)+"/return"), nil, h)
}

// Quote prices a return (POST .../orders/{orderId}/return/quote). opts.ShopperToken is required.
func (s *StorefrontReturns) Quote(storeID, orderID string, body StorefrontReturnQuoteRequest, opts StorefrontCallOptions) (StorefrontReturnQuote, error) {
	h, err := storefrontHeaders(StorefrontCallOptions{ShopperToken: opts.ShopperToken}, shopperRequired, false)
	if err != nil {
		return StorefrontReturnQuote{}, err
	}
	return storefrontSend[StorefrontReturnQuote](s.c, "POST", storePath(storeID, "/orders/"+url.PathEscape(orderID)+"/return/quote"), body, h)
}

// Book books a quoted return (POST .../orders/{orderId}/return). opts.ShopperToken
// and opts.IdempotencyKey are both required and checked before any request.
func (s *StorefrontReturns) Book(storeID, orderID string, body StorefrontReturnBookRequest, opts StorefrontCallOptions) (StorefrontReturn, error) {
	h, err := storefrontHeaders(opts, shopperRequired, true)
	if err != nil {
		return StorefrontReturn{}, err
	}
	return storefrontSend[StorefrontReturn](s.c, "POST", storePath(storeID, "/orders/"+url.PathEscape(orderID)+"/return"), body, h)
}
