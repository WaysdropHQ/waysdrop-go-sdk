# waysdrop-go

Official Waysdrop SDK for Go 1.22+.

Partner API (`/api/*`), webhook helpers, and **OAuth** (Sign in with Waysdrop). OAuth is in subpackage `github.com/WaysdropHQ/waysdrop-go-sdk/v2/oauth`. Courier companies: see the [Courier API](#courier-api-run-a-courier-company), in subpackage `.../v2/courier`.

```bash
go get github.com/WaysdropHQ/waysdrop-go-sdk/v2
```

## Authentication

API keys are sent as the `api-key` header.

| Key type | Prefix                                        | Default base URL                                                                |
| -------- | --------------------------------------------- | ------------------------------------------------------------------------------- |
| Secret   | `wsp_live_` / `wsp_staging_` + 64 hex         | staging → `https://staging-api.waysdrop.com`, live → `https://api.waysdrop.com` |
| Public   | `wsp_pub_live_` / `wsp_pub_staging_` + 64 hex | same                                                                            |

```go
typ, _ := waysdrop.InferKeyType("wsp_pub_live_" + strings.Repeat("a", 64)) // "public"
```

### Public API keys (v1.2+)

Public keys work in the browser on quote/geo and payment routes (configure **allowed origins** in the dashboard). Deliveries, wallet, and packages require the **secret** key on your backend.

## Client

```go
package main

import (
    "log"
    "github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

func main() {
    client, err := waysdrop.NewClient(waysdrop.Options{
        APIKey:          "wsp_staging_...",
        DisplayCurrency: "NGN",
    })
    if err != nil {
        log.Fatal(err)
    }

    account, err := client.GetAccount()
    if err != nil {
        log.Fatal(err)
    }
    _ = account
}
```

Errors are `*waysdrop.Error`. `RECIPIENT_PHONE_REQUIRED` is a `*waysdrop.RecipientPhoneRequiredError`; `errors.As` matches it and `*waysdrop.Error`.

```go
_, err := client.CreateMultiStopDelivery(body, waysdrop.CreateMultiStopDeliveryOptions{IdempotencyKey: key})

var phone *waysdrop.RecipientPhoneRequiredError
var apiErr *waysdrop.Error
switch {
case errors.As(err, &phone):
    log.Printf("add a phone to drop-off %d (%s)", phone.DropoffIndex, phone.Field())
case waysdrop.IsCode(err, "INSUFFICIENT_FUNDS"):
    // Top up the merchant wallet; nothing was charged.
case waysdrop.IsCode(err, "IDEMPOTENCY_REQUEST_IN_PROGRESS"):
    // Retry the same call, with the same key, after apiErr.RetryAfter.
case errors.As(err, &apiErr):
    for _, f := range apiErr.FieldErrors {
        log.Println(f.Field, f.Message)
    }
    log.Println(apiErr.StatusCode, apiErr.Code(), apiErr.Message, apiErr.NextStep, apiErr.CorrelationID)
}
```

`Code()` is `details.code` (`waysdrop.MultiStopErrorStatus` lists the multi-stop codes with their status), `Field()` and `Reason()` are `details.field` and `details.reason`, and `RetryAfter` comes from `Retry-After` (0 when absent). New codes can appear: fall back on `StatusCode`.

`waysdrop.CommonErrorStatus` has the codes any `/api/*` call can return, `waysdrop.StorefrontErrorStatus` those of the Storefront API, `waysdrop.DeliveryRequestErrorStatus` the two only `CreateDeliveryRequest` returns, `waysdrop.PaymentErrorStatus` those of `CreatePaymentCheckout`, `waysdrop.CancelDeliveryErrorStatus` and `waysdrop.CollectionLinkErrorStatus` those of cancelling and of the collection link, and `waysdrop.WebhookErrorStatus` those of `client.Webhooks`. On `client.Webhooks` a refused key has the general code `UNAUTHENTICATED` or `FORBIDDEN`, and `Reason()` has the exact one, such as `API_KEY_EXPIRED`. `PRICING_UNAVAILABLE` is 422 on a delivery (sending it again does not help) and 503 on the Storefront (try again in a moment).

| Status | `Code()` | What to do |
| ------ | -------- | ---------- |
| 400 | `VALIDATION_FAILED` | Fix the fields in `FieldErrors`. It is empty when no single field is wrong, such as a body that is not JSON: read `Message`. |
| 401, 403 | `API_KEY_...`, `SECRET_KEY_IN_BROWSER` | The key is missing, wrong, expired, switched off or not allowed here. `NextStep` says what to do. |
| 402 | `API_BILLING_UNPAID` | Top up your merchant wallet. |
| 403 | `API_KEY_STORE_SUSPENDED` | Waysdrop suspended a store of your account. Contact support. The same key works again when the suspension ends. |
| 409 | `IDEMPOTENCY_KEY_REUSED` | This key was used with another body. Nothing was done. To retry, send the first body again; for something new, use a new key. |
| 422 | `PAYMENT_UNAVAILABLE` | We can't open a payment page for this amount or country. Nothing was created or charged. |
| 413, 415 | `PAYLOAD_TOO_LARGE`, `UNSUPPORTED_MEDIA_TYPE` | Change the request. Sending it again does not help. |
| 429 | `RATE_LIMITED`, `QUOTA_EXCEEDED` | Wait `RetryAfter`. |
| 503 | `MAINTENANCE` | Nothing was done. Send it again after `RetryAfter`, with the same idempotency key. |
| 503 | `SERVICE_BUSY` | The problem is on our side. Keep the key and the shopper token, and try again after `RetryAfter`, with the same idempotency key. |

This client does not retry by itself. `NextStep` is for you and your team: don't show it to shoppers. Log `CorrelationID`, and send it to Waysdrop support when you need help.

---

## API reference

### Account

| Method         | HTTP               | Returns                 |
| -------------- | ------------------ | ----------------------- |
| `GetAccount()` | `GET /api/account` | `AccountSummary, error` |

### Locations

| Method                         | HTTP                 | Returns                    |
| ------------------------------ | -------------------- | -------------------------- |
| `ListCountries(search, limit)` | `GET /api/countries` | `[]CountryLocation, error` |
| `ListStates(search, limit)`    | `GET /api/states`    | `[]StateLocation, error`   |
| `ListCities(search, limit)`    | `GET /api/cities`    | `[]CityLocation, error`    |

Pass empty `search` / `0` limit to omit query params.

### Routing & pricing

| Method                                         | HTTP                   | Returns                    |
| ---------------------------------------------- | ---------------------- | -------------------------- |
| `GetRoute(origin, destination map[string]any)` | `POST /api/route`      | `RouteDataResponse, error` |
| `ListFleetTypes()`                             | `GET /api/fleet-types` | `[]FleetType, error`       |
| `GetPricing(body, currency)`                   | `POST /api/pricing`    | `PricingResponse, error`   |

```go
pricing, err := client.GetPricing(map[string]any{
    "origin":             map[string]any{"address": "Ikeja, Lagos"},
    "destination":        map[string]any{"address": "Lekki, Lagos"},
    "packagesId":         []string{"package-uuid"},
    "courierSelection":   "ANYONE",
}, "NGN")
```

### Packages

| Method                                  | HTTP                      | Returns                    |
| --------------------------------------- | ------------------------- | -------------------------- |
| `CreateOrUpdatePackage(body, currency)` | `POST /api/package`       | `DeliveryPackage, error`   |
| `DeletePackage(packageID)`              | `DELETE /api/package/:id` | `error`                    |
| `ListPackages(currency)`                | `GET /api/packages`       | `[]DeliveryPackage, error` |

#### Photos of a package

| Method                | HTTP                                  | Returns                       |
| --------------------- | ------------------------------------- | ----------------------------- |
| `UploadImages(files)` | `POST /file/bulk-upload?use=delivery` | `UploadImagesResponse, error` |

Upload the photo first, then save its address on the package:

```go
uploaded, err := client.UploadImages([]waysdrop.ImageFile{waysdrop.ImagePath("shoes.jpg")})
if err != nil {
    return err
}
image := uploaded.URLs[0]
if image.Error != "" {
    return errors.New("the photo was not saved: send it again")
}

_, err = client.CreateOrUpdatePackage(map[string]any{
    "name": "Shoes", "quantity": 1, "weight": waysdrop.PackageWeightInput{Value: "1.2", Unit: waysdrop.PackageWeightKg},
    "image": image.URL, // within 24 hours of the upload
}, "")
```

- **What you can send:** 1 to 7 images of up to 9 MB each, as JPG, PNG, WebP, GIF or AVIF. An image is `waysdrop.ImageBytes(data)`, `waysdrop.ImageReader(r)` or `waysdrop.ImagePath("shoes.jpg")`. Never pass a path that comes from a user.
- **iPhone photos** are often HEIC files, which are not accepted. Turn them into a JPG or PNG first.
- **A wrong file is refused before anything is sent**, with an error that says which one and why. The API checks again, and answers with status 400, 413 or 415.
- **`URLs` has one entry per image, in your order.** One that could not be saved has `Error` `UPLOAD_FAILED`: send that one again.
- **Photos are private.** An address opens for 15 to 30 minutes, so don't save it to show later.
- Each upload is one billed call, however many images it has. Seven large photos can take longer than 30 seconds to send: give the client a longer `Timeout`.

### Deliveries

| Method                                     | HTTP                           | Returns                         |
| ------------------------------------------ | ------------------------------ | ------------------------------- |
| `CreateDeliveryRequest(body, currency)`    | `POST /api/request`            | `CreateDeliveryResponse, error` |
| `CreateDeliveryRequestWithOptions(body, CreateDeliveryRequestOptions{IdempotencyKey, Currency})` | `POST /api/request` | `CreateDeliveryResponse, error` |
| `CancelDeliveryRequest(deliveryID)`        | `POST /api/request/:id/cancel` | `CancelDeliveryResponse, error` |
| `ListDeliveries(params map[string]string)` | `GET /api/deliveries`          | `ListDeliveriesResponse, error` |
| `GetDelivery(deliveryID, currency)`        | `GET /api/deliveries/:id`      | `DeliveryDetail, error`         |
| `ResendCollectionLink(deliveryID)`         | `POST /api/deliveries/:id/collection-link` | `ResendCollectionLinkResponse, error` |

To make a retry of a create safe, use `CreateDeliveryRequestWithOptions` with one `IdempotencyKey` per delivery and send the same key on every retry: use a new key for each delivery, and the same key with the same body on every retry of it. You then get the first delivery back and are charged once. The same key with another body is a 409 `IDEMPOTENCY_KEY_REUSED`: nothing is created or charged. Without a key, every call creates a delivery.

The answer of a create has `Engine`, `Payment` (your part: `Status`, and on the first answer `Method`, `Reference`, `Due` and `Debits`) and `Quote.Total` (the whole fee, whoever pays it). All three are unset when `externalReference` matched an older delivery.

### Multi-stop deliveries

Up to 10 pickups and 20 drop-offs (21 stops) as **one delivery for one courier**. Quote first (free), then book the quote, or book the stops directly. Secret key only.

| Method                                                    | HTTP                         | Returns                          |
| --------------------------------------------------------- | ---------------------------- | -------------------------------- |
| `QuoteMultiStopDelivery(body)`                            | `POST /api/deliveries/quote` | `MultiStopQuote, error`          |
| `CreateMultiStopDelivery(body, CreateMultiStopDeliveryOptions{IdempotencyKey, Currency})` | `POST /api/deliveries` | `MultiStopDeliveryResult, error` |

```go
// 1. Packages carry their weight: {value, unit} with kg, g, lb, t or l.
shoes, _ := client.CreateOrUpdatePackage(map[string]any{
    "name": "Shoes", "quantity": 1, "weight": waysdrop.PackageWeightInput{Value: "1.2", Unit: waysdrop.PackageWeightKg},
}, "")
rice, _ := client.CreateOrUpdatePackage(map[string]any{
    "name": "Rice", "quantity": 2, "weight": waysdrop.PackageWeightInput{Value: "25", Unit: waysdrop.PackageWeightKg},
}, "")

// 2. Quote: refs name your pickups and packages; each package is collected once and delivered once.
// Collect NGN 15,000.00 for the goods before handing over.
cod, _ := waysdrop.MinorUnitsInt64(1_500_000, "NGN")
quote, err := client.QuoteMultiStopDelivery(waysdrop.DeliveryStopsRequest{
    Pickups: []waysdrop.PickupInput{{
        Ref:     "shop",
        Address: waysdrop.StopAddressInput{Address: "12 Allen Avenue, Ikeja, Lagos"},
        Packages: []waysdrop.PickupPackageInput{
            {Ref: "shoes", PackageID: shoes.ID},
            {Ref: "rice", PackageID: rice.ID},
        },
    }},
    Dropoffs: []waysdrop.DropoffInput{
        {
            Address:     waysdrop.StopAddressInput{Address: "45 Admiralty Way, Lekki, Lagos"},
            Recipient:   &waysdrop.RecipientContact{Name: "Ada Obi", Phone: "+2348000000000"},
            PackageRefs: []string{"shoes"},
        },
        {
            Address:       waysdrop.StopAddressInput{Address: "7 Awolowo Road, Ikoyi, Lagos"},
            Recipient:     &waysdrop.RecipientContact{Name: "Tunde Bello", Phone: "+2348000000001"},
            PackageRefs:   []string{"rice"},
            PayOnDelivery: &waysdrop.DropoffPayOnDeliveryInput{Amount: cod},
        },
    },
})
if err != nil {
    log.Fatal(err)
}
total, _ := waysdrop.ParseMinorUnits(quote.Total) // *big.Int, 750000: integer minor units

// 3. Book it within 15 minutes. One idempotency key per booking: send the same key and the same body on every retry.
body := waysdrop.NewCreateFromQuote(quote.QuoteID, waysdrop.WalletPayment(""))
body.ExternalReference = "order-48291"
booked, err := client.CreateMultiStopDelivery(body, waysdrop.CreateMultiStopDeliveryOptions{IdempotencyKey: uuid.NewString()})
var phone *waysdrop.RecipientPhoneRequiredError
if errors.As(err, &phone) {
    // A drop-off needs its delivery code but has no phone: phone.Field(), phone.DropoffIndex
} else if err != nil {
    log.Fatal(err)
}
if booked.Payment != nil && booked.Payment.Status == waysdrop.MultiStopPaymentPending {
    // CHECKOUT: send your customer to *booked.Payment.CheckoutURL
}
delivery, _ := client.GetDelivery(booked.Delivery.ID, "")
if delivery.IsV2() {
    for _, stop := range delivery.Stops {
        fmt.Println(stop.Kind, stop.Status)
    }
}
```

(`uuid` is any UUID source you already use; the key only has to match `^[A-Za-z0-9_.:-]{1,255}$`.)

- **Idempotency key:** the same key with another body is a 409 `IDEMPOTENCY_KEY_REUSED`, and nothing is booked. Use a new key for a new booking.
- **Either/or:** send `QuoteID` (the price you were quoted) **or** `Stops` (priced now): `NewCreateFromQuote` and `NewCreateFromStops` build one, and `MarshalJSON` refuses both or neither. It also refuses a stop option beside a `QuoteID`, `CallbackURL` with `WALLET` (`WalletPayment` / `CheckoutPayment`), a `SCHEDULED` time without a `Slot`, and a `CourierChoice` without the id its mode needs, all before any request.
- **Delivery codes:** each drop-off completes with its recipient's code, so each needs `Recipient.Phone` (or `Address.ContactPhone`). `RequireDeliveryProofCode` false turns codes off, except when any drop-off has `PayOnDelivery`. Otherwise the create is a 422 `RecipientPhoneRequiredError`. The quote checks only pay-on-delivery drops, because the code setting comes with the create.
- **One courier:** drop-offs with a different `FleetTypeID`, timing or `Courier` are 400 `STOPS_INVALID_INPUT` (`Reason()`: `VEHICLES_DIFFER`, `TIMING` or `COURIERS_DIFFER`). Book them as separate deliveries.
- **Money** is `MoneyWire` (`AmountMinor` is an integer string). Use `ParseMinorUnits` and `MinorUnits` / `MinorUnitsInt64`; never parse it as a float.
- **Reads:** a `V2` `DeliveryDetail` (`IsV2()`) has `Stops` (visiting order), `PlanVersion` and `Outcome` (`ALL`, `SOME` or `NONE` of the drop-offs completed, once delivered). `ListDeliveries` items (`DeliveryListItem`) have `Engine` and `StopCount`.

### Storefront (sell your own store on your own site)

`client.Storefront` is the Storefront API (`/api/stores`, API 3.1.0): your account's own stores only, secret key only, from your server. Lists are `StorefrontPage[T]` (`Items`, `Page.NextCursor`); pass `NextCursor` back as `Cursor`. Money is `MoneyWire` (use `ParseMinorUnits`). These routes never take the client's display currency: pass `Currency` where a call has it. The shopper token and idempotency key go in `StorefrontCallOptions{ShopperToken, IdempotencyKey}` (`""` = not given); a needed one that is missing or malformed fails before any request.

| SDK method                                                          | HTTP                                    | Returns                                      |
| ------------------------------------------------------------------- | --------------------------------------- | -------------------------------------------- |
| `Storefront.Catalogue.ListStores(page)`                             | `GET /api/stores`                       | `StorefrontPage[StorefrontStore], error`     |
| `Storefront.Catalogue.GetStore(storeID)`                            | `GET /api/stores/{storeId}`             | `StorefrontStore, error`                     |
| `Storefront.Catalogue.ListBranches(storeID, page)`                  | `GET .../branches`                      | `StorefrontPage[StorefrontBranch], error`    |
| `Storefront.Catalogue.ListProducts(storeID, params)`                | `GET .../products`                      | `StorefrontPage[StorefrontProduct], error`   |
| `Storefront.Catalogue.GetProduct(storeID, idOrSlug, currency)`      | `GET .../products/{idOrSlug}`           | `StorefrontProduct, error`                   |
| `Storefront.Catalogue.ListOffers(storeID, params)`                  | `GET .../offers`                        | `StorefrontPage[StorefrontOffer], error`     |
| `Storefront.Catalogue.SyncProducts(storeID, body, opts)`            | `POST .../products/sync`                | `StorefrontProductSyncResult, error`         |
| `Storefront.Stock.List(storeID, branchID, page)`                    | `GET .../branches/{branchId}/stock`     | `StorefrontPage[StorefrontBranchStock], error` |
| `Storefront.Stock.Set(storeID, branchID, rows, opts)`               | `PUT .../branches/{branchId}/stock`     | `StorefrontStockPushResult, error`           |
| `Storefront.Shoppers.SendCode(storeID, body)`                       | `POST .../shoppers/login-code`          | `StorefrontLoginCodeSent, error`             |
| `Storefront.Shoppers.Verify(storeID, body)`                         | `POST .../shoppers/verify`              | `StorefrontShopperSession, error`            |
| `Storefront.Shoppers.Me(storeID, page, opts)`                       | `GET .../shoppers/me`                   | `StorefrontShopper, error`                   |
| `Storefront.Shoppers.SignOut(storeID, opts)`                        | `POST .../shoppers/sign-out`            | `StorefrontSignedOut, error`                 |
| `Storefront.Orders.Quote(storeID, body, opts)`                      | `POST .../quote`                        | `StorefrontBagQuote, error`                  |
| `Storefront.Orders.Create(storeID, body, opts)`                     | `POST .../orders`                       | `StorefrontOrderPlaced, error`               |
| `Storefront.Orders.Get(storeID, orderID, opts)`                     | `GET .../orders/{orderId}`              | `StorefrontOrder, error`                     |
| `Storefront.Orders.List(storeID, params)`                           | `GET .../orders`                        | `StorefrontPage[StorefrontOrderListItem], error` |
| `Storefront.PriceOffers.Bounds(storeID, item, opts)`               | `GET .../price-offers/bounds`           | `StorefrontPriceOfferBounds, error`          |
| `Storefront.PriceOffers.Make(storeID, item, unitPriceMinor, opts)` | `POST .../price-offers`                 | `StorefrontPriceOffer, error`                |
| `Storefront.PriceOffers.List(storeID, page, opts)`                 | `GET .../price-offers`                  | `StorefrontPage[StorefrontPriceOffer], error` |
| `Storefront.PriceOffers.Get(storeID, offerID, opts)`               | `GET .../price-offers/{offerId}`        | `StorefrontPriceOffer, error`                |
| `Storefront.PriceOffers.Accept` / `Counter` / `Decline` / `Withdraw` | `POST .../price-offers/{offerId}/...` | `StorefrontPriceOffer, error`                |
| `Storefront.Returns.Get(storeID, orderID, opts)`                    | `GET .../orders/{orderId}/return`       | `StorefrontReturn, error`                    |
| `Storefront.Returns.Quote(storeID, orderID, body, opts)`            | `POST .../orders/{orderId}/return/quote` | `StorefrontReturnQuote, error`              |
| `Storefront.Returns.Book(storeID, orderID, body, opts)`             | `POST .../orders/{orderId}/return`      | `StorefrontReturn, error`                    |

`opts.ShopperToken` is needed by `Me`, `SignOut`, `Orders.Create` and all of `Returns` and `PriceOffers`, optional on `Orders.Quote` and `Orders.Get`. `opts.IdempotencyKey` is needed by `SyncProducts`, `Stock.Set`, `Orders.Create`, `Returns.Book` and every `PriceOffers` call that changes something.

A product's `Condition` is `NEW`, `USED`, or `nil` when the store has not said. In `Catalogue.SyncProducts`, leave `Condition` out to keep it, or send `waysdrop.StorefrontSyncConditionClear` to clear it.

A store that is suspended, inactive or switched off answers `403 STORE_NOT_TRADING` (`waysdrop.IsCode(err, "STORE_NOT_TRADING")`). These calls still work: `Catalogue.ListStores`, `Shoppers.Me`, `Shoppers.SignOut`, `Orders.Get`, `Orders.List`, `Returns`, and reading price offers.

```go
sf := client.Storefront
storeID := "0193b2f4-0000-7000-8000-00000000b001"

// Stock: send Expected (the count you read) so a sale on Waysdrop since then is never undone.
pushed, err := sf.Stock.Set(storeID, storeID, []waysdrop.StorefrontStockRow{
    waysdrop.StockBySKU("BX-M-BLK", 7).WithExpected(5),
}, waysdrop.StorefrontCallOptions{IdempotencyKey: uuid.NewString()})
for _, row := range pushed.Items {
    if row.Status == waysdrop.StockResultConflict {
        // row.Index: Waysdrop's count is now *row.Available; read again
    }
}

// Sign the shopper in, quote, order.
phone := waysdrop.StorefrontPhone("+2348000000000")
sent, _ := sf.Shoppers.SendCode(storeID, waysdrop.StorefrontLoginCodeRequest{Contact: phone, ShopperIP: ip})
session, _ := sf.Shoppers.Verify(storeID, waysdrop.StorefrontVerifyRequest{Contact: phone, LoginID: sent.LoginID, Code: code})
shopper := waysdrop.StorefrontCallOptions{ShopperToken: session.ShopperToken}

items := []waysdrop.StorefrontBagItem{waysdrop.BagItemVariant("0193b2f4-0000-7000-8000-00000000e301", 1)}
delivery := waysdrop.StorefrontDeliveryNow{
    Address: &waysdrop.StorefrontAddressInput{Address: "1 Example Road, Ikeja"},
    Speed:   waysdrop.StorefrontImmediateStandard,
}
quote, _ := sf.Orders.Quote(storeID, waysdrop.StorefrontQuoteRequest{Items: items, Delivery: delivery}, shopper)

shopper.IdempotencyKey = uuid.NewString() // one per checkout, reused on every retry
placed, err := sf.Orders.Create(storeID, waysdrop.StorefrontCreateOrderRequest{
    Items: items, Delivery: delivery,
    ExpectedTotalMinor: quote.ExpectedTotalMinor, Currency: quote.Currency,
    ReturnURL: "https://shop.example/thanks", CancelURL: "https://shop.example/bag",
}, shopper)
if waysdrop.IsCode(err, "TOTAL_CHANGED") {
    // quote again and show the new total
} else if err == nil && placed.PaymentURL != nil {
    // send the shopper to *placed.PaymentURL; on return, read the order: the return is not proof of payment
}
```

**Sign-in.** A `ShopperToken` ends 30 minutes after its last use (`ExpiresAt`), and at the latest 2 hours after sign-in (`SessionEndsAt`). It never changes. On staging the sign-in code is always `000000`. When the shopper signs out of your site, end the token:

```go
_, err = sf.Shoppers.SignOut(storeID, waysdrop.StorefrontCallOptions{ShopperToken: session.ShopperToken})
if err != nil && !waysdrop.IsCode(err, "SHOPPER_TOKEN_INVALID") {
    // the token may still work: call SignOut again
}
// SHOPPER_TOKEN_INVALID: it had ended already, so the shopper is signed out
```

**Orders you missed.** Webhooks tell you when an order changes. If your server was down, ask for what changed since your last good read:

```go
params := &waysdrop.StorefrontListOrdersParams{
    UpdatedSince: lastReadAt.Add(-time.Minute), // a minute back, so nothing is missed
    Limit:        50,
}
for {
    page, err := sf.Orders.List(storeID, params) // same UpdatedSince on every page
    if err != nil {
        return err
    }
    for _, order := range page.Items {
        save(order) // an order can come twice: save by order.OrderID
    }
    if page.Page.NextCursor == nil {
        break
    }
    params.Cursor = *page.Page.NextCursor
}
```

It lists the orders of the store and its branches placed with any of your account's API keys, newest first, without anything about the shopper. `UpdatedSinceText` takes ISO 8601 text with a zone instead of a `time.Time`.

**Match the payment.** `Orders.Create` gives a `CheckoutID` and a `PaymentReference`. Save them: the shopper comes back to your `ReturnURL` with `?ref=<paymentReference>`, and orders carry both. Coming back is not proof of payment: read the order.

**Sell from a branch.** A product's own ids sell from the main store. To sell from a branch, quote and order with the ids of its stock row:

```go
rows, err := sf.Stock.List(storeID, branchID, nil)
if err != nil {
    return err
}
var items []waysdrop.StorefrontBagItem
for _, row := range rows.Items {
    if row.SKU == nil || *row.SKU != "BX-M-BLK" || row.StockState == waysdrop.StorefrontSoldOut {
        continue
    }
    if row.BranchVariantID != nil {
        items = append(items, waysdrop.BagItemVariant(*row.BranchVariantID, 1))
    } else {
        items = append(items, waysdrop.BagItemProduct(row.BranchProductID, 1))
    }
}
fromBranch, err := sf.Orders.Quote(storeID, waysdrop.StorefrontQuoteRequest{Items: items}, waysdrop.StorefrontCallOptions{})
if err != nil {
    return err
}
log.Println(fromBranch.Totals.Total.AmountMinor)
```

- **One thing per request shape:** a stock row names one of `StockBySKU`, `StockByVariantID` and `StockByProductID`; a bag item is `BagItemVariant` (with an optional `WithProductID`) or `BagItemProduct`; a delivery is `StorefrontDeliveryNow` (no date or slot), `StorefrontScheduledDelivery` (date and slot, sent with speed `SCHEDULED`) or `StorefrontPickup` (branch and notes only); a sign-in contact is `StorefrontPhone` or `StorefrontEmail`. An invalid or empty one fails before any request.
- **Row results are not errors:** `Stock.Set` and `Catalogue.SyncProducts` answer 200 even when rows fail; read each row's `Status` and `Error`.
- **Errors:** `StorefrontErrorStatus` maps each `details.code` to its HTTP status; `(*Error).RetryAfter` is the `Retry-After` of a 429 or a 503 that says how long to wait.
- **Webhooks (v2):** `StorefrontWebhookEventTypes` (`product.updated`, `product.deleted`, `inventory.updated`, `offer.updated`, `store.updated`, `price_offer.updated`). Verify the signature of the raw body first, then `ParseStorefrontWebhookEvent(rawBody)` gives a `StorefrontWebhookEvent` whose `Data` has the one object that matches `Type`; `IsStorefrontWebhookEvent(event, typ)` checks the type only. An `inventory.updated` id is `<branchId>:<item id>`, not a UUID. On `store.updated`, read every list in `Data.Store.Reload` again.

### Wallet & payments

| Method                                  | HTTP                                            | Returns                          |
| --------------------------------------- | ----------------------------------------------- | -------------------------------- |
| `GetWallet(currency)`                   | `GET /api/wallet`                               | `MerchantWallet, error`          |
| `CreatePaymentCheckout(body, currency)` | `POST /api/payments/checkout`                   | `PaymentCheckoutResponse, error` |
| `GetPaymentByExternalReference(ref)`    | `GET /api/payments/by-external-reference/{ref}` | `map[string]any, error`          |

Include `externalReference` in checkout / delivery bodies for idempotent reconciliation.

Leave `callbackUrl` out: only Waysdrop's own pages are accepted there. After paying, the payer sees Waysdrop's own "paid" page.

Two errors to expect, both 422, and nothing was charged: `PAYMENT_UNAVAILABLE` (we can't open a payment page for this amount or country) and `TOP_UP_OVER_MAXIMUM` (too much for one payment: `Details["maximum"]` has the most you can ask for).

### FX

| Method                              | HTTP                     | Returns                          |
| ----------------------------------- | ------------------------ | -------------------------------- |
| `GetExchangeRate(from, to)`         | `GET /api/exchange-rate` | `ExchangeRateResponse, error`    |
| `ConvertCurrency(amount, from, to)` | `GET /api/convert`       | `ConvertCurrencyResponse, error` |

---

## Webhooks

Package-level helpers (not on `Client`):

| Function                                                         | Description               |
| ---------------------------------------------------------------- | ------------------------- |
| `VerifySignature(rawBody []byte, signature, apiKey string) bool` | HMAC-SHA256 verify        |
| `ParseWebhook(rawBody []byte)`                                   | Returns `WebhookEnvelope` |
| `ValidateAPIKey(apiKey string) error`                            | Key format check          |
| `InferBaseURL(apiKey string) string`                             | Environment URL           |

```go
envelope, err := waysdrop.ParseWebhook(rawBody)
if err != nil { /* … */ }
fmt.Println(envelope.Event, envelope.Data["trackingId"])
```

Use `webhooks_middleware.go` for HTTP middleware integration.

### Set up webhooks

A webhook is a message Waysdrop sends to your server when something happens, such as a delivery being collected. An **endpoint** is the address of yours it goes to. Set them up here or in the dashboard. Secret key only; none of these calls is billed.

| Method                                        | HTTP                                             | Returns                  |
| --------------------------------------------- | ------------------------------------------------ | ------------------------ |
| `Webhooks.ListEventTypes()`                   | `GET /v2/webhooks/event-types`                   | `WebhookEventCatalogue`  |
| `Webhooks.CreateEndpoint(body)`               | `POST /v2/webhooks/endpoints`                    | `WebhookEndpointCreated` |
| `Webhooks.ListEndpoints()`                    | `GET /v2/webhooks/endpoints`                     | `WebhookEndpointList`    |
| `Webhooks.GetEndpoint(endpointID)`            | `GET /v2/webhooks/endpoints/{id}`                | `WebhookEndpoint`        |
| `Webhooks.UpdateEndpoint(endpointID, body)`   | `PATCH /v2/webhooks/endpoints/{id}`              | `WebhookEndpointUpdated` |
| `Webhooks.DeleteEndpoint(endpointID)`         | `DELETE /v2/webhooks/endpoints/{id}`             | `WebhookEndpointDeleted` |
| `Webhooks.RotateSecret(endpointID, opts)`     | `POST /v2/webhooks/endpoints/{id}/secret/rotate` | `WebhookSecretRotated`   |
| `Webhooks.Ping(endpointID)`                   | `POST /v2/webhooks/endpoints/{id}/ping`          | `WebhookPingSent`        |
| `Webhooks.ListDeliveries(endpointID, params)` | `GET /v2/webhooks/endpoints/{id}/deliveries`     | `WebhookDeliveryPage`    |
| `Webhooks.Replay(endpointID, body)`           | `POST /v2/webhooks/endpoints/{id}/replay`        | `WebhookReplayQueued`    |
| `Webhooks.GetDelivery(deliveryID)`            | `GET /v2/webhooks/deliveries/{id}`               | `WebhookDeliveryDetail`  |
| `Webhooks.ResendDelivery(deliveryID)`         | `POST /v2/webhooks/deliveries/{id}/resend`       | `WebhookDelivery`        |

```go
// 1. Add your address. Save the secret now: it is never shown again.
created, err := client.Webhooks.CreateEndpoint(waysdrop.CreateWebhookEndpoint{
    URL:           "https://shop.example/webhooks/waysdrop",
    EnabledEvents: []string{"delivery.collected", "delivery.delivered"}, // or "*" for everything
    Description:   "Order updates",
})
if err != nil {
    return err
}
saveSecret(created.Secret) // your own function

// 2. Send a test event, and see how it went.
ping, err := client.Webhooks.Ping(created.Endpoint.ID)
if err != nil {
    return err
}
delivery, err := client.Webhooks.GetDelivery(ping.DeliveryID)
if err != nil {
    return err
}
log.Println(delivery.Status) // "pending" for the first moments; then see ResponseStatus and ErrorCode
```

`CreateEndpoint` is not safe to repeat: every call makes an endpoint. When an answer got lost, look in `ListEndpoints` first. An account can have 16.

**Your server was down?** Send the events of that time again, up to 28 days back and 7 days per call:

```go
to := time.Now()
body := waysdrop.ReplayWebhooks{From: to.Add(-24 * time.Hour), To: to, Scope: waysdrop.WebhookReplayUndelivered}
for {
    queued, err := client.Webhooks.Replay(endpointID, body)
    if err != nil {
        return err
    }
    if queued.NextFrom == nil {
        break
    }
    body.From, body.FromText = time.Time{}, *queued.NextFrom // there is more
}
```

`WebhookReplayUndelivered` sends only what your address never accepted. Your server can still get an event twice: skip an `event.ID` you already handled.

**An endpoint can switch itself off:** when your address answers 410, or accepts nothing for 3 days. `DisabledReason` says why. Switch it on with `UpdateEndpoint(id, waysdrop.UpdateWebhookEndpoint{Status: waysdrop.WebhookEndpointEnabled})`, then replay what you missed.

**Errors.** `waysdrop.WebhookErrorStatus` lists them. When the key is refused, `Code()` is a general `UNAUTHENTICATED` or `FORBIDDEN`, and `Reason()` has the exact one, such as `API_KEY_EXPIRED`:

```go
_, err = client.Webhooks.CreateEndpoint(waysdrop.CreateWebhookEndpoint{URL: "http://shop.example/hook", EnabledEvents: []string{"*"}})
var refused *waysdrop.Error
if errors.As(err, &refused) && refused.Code() == "WEBHOOK_URL_INVALID" {
    log.Println(refused.Reason()) // "NOT_HTTPS"
}
```

### Webhooks v2

`total` on `order.*` and `amount` on `payment.*` are in US dollars. `charge` is what the shopper paid, or got back on a refund, in their currency; it can be null on an old order. An `order.*` object also has `checkoutId` and `paymentReference`; `Storefront.Orders.Get` gives you the whole order, typed.

An endpoint sends one of two formats. **v2** endpoints (all new ones) carry a `Waysdrop-Signature` header and are verified with `VerifyWebhookV2` / `ConstructWebhookEventV2`. **Legacy** endpoints carry `x-waysdrop-signature` and use `VerifySignature` (above, unchanged). **Always verify the raw request body**: re-serializing JSON breaks the signature.

| Function                                                                                          | Description                                                                      |
| ------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| `VerifyWebhookV2(rawBody []byte, header string, secrets []string, opts *VerifyWebhookV2Options) error` | `nil` only if a signature matches and `t` is fresh; else `*WebhookSignatureError` |
| `ConstructWebhookEventV2(rawBody, header, secrets, opts) (*WebhookEventV2, error)`                | The same check, then the parsed event                                            |
| `IsWebhookSignatureError(err, reason)`                                                            | Whether `err` is a `*WebhookSignatureError` with this reason                     |

Header: `Waysdrop-Signature: t=<unix seconds>,v1=<hex>[,v1=<hex>]`, where each `v1` is lowercase hex `HMAC-SHA256(key = your endpoint secret "whsec_…", message = t + "." + rawBody)`. The timestamp is inside the MAC, so a captured request cannot be replayed once it is older than the tolerance (default 300 s either way: `opts.ToleranceSeconds`, a `*int64`; `opts.Now` returns unix **seconds**, for tests). A negative tolerance returns a plain error, never a pass.

**Secret rotation.** After a rotate (`client.Webhooks.RotateSecret`), Waysdrop signs with the new and the previous secret (one `v1` each) until the previous one expires. Configure both during the window: `[]string{current, previous}`. Empty entries are skipped.

`WebhookSignatureError.Reason`, in the order the checks run: `ReasonMissingHeader`, `ReasonNoSecrets`, `ReasonMalformedHeader`, `ReasonTimestampOutOfTolerance`, `ReasonSignatureMismatch`, `ReasonInvalidJSON` (only from `ConstructWebhookEventV2`); the strings are `MISSING_HEADER` and so on. Messages never include the body, the header or a secret. Every secret is compared with every signature in constant time.

```go
func handler(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	event, err := waysdrop.ConstructWebhookEventV2(
		body,
		r.Header.Get(waysdrop.WebhookV2SignatureHeader),
		[]string{os.Getenv("WAYSDROP_WEBHOOK_SECRET"), os.Getenv("WAYSDROP_WEBHOOK_SECRET_PREVIOUS")},
		nil,
	)
	var sigErr *waysdrop.WebhookSignatureError
	if errors.As(err, &sigErr) {
		http.Error(w, string(sigErr.Reason), http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	// Delivery is at least once: skip an event.ID you already handled.
	switch event.Type {
	case "delivery.collected":
		// event.Data holds {"object": {...}}
	default:
		// new types are added over time
	}
	w.WriteHeader(http.StatusOK)
}
```

---

## Courier API (run a courier company)

For companies whose riders deliver on Waysdrop: get job requests, accept them, choose the rider, finish each stop. It has its own package, its own client and its own key. Nothing here uses the Partner API client.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier"
)

func main() {
	client, err := courier.NewCourierClient(courier.Options{APIKey: os.Getenv("WAYSDROP_COURIER_KEY")})
	if err != nil {
		log.Fatal(err)
	}

	account, err := client.GetCourierAccount(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(account.Company.Name, account.Livemode)
}
```

The company's owner makes the key on the courier website, under **API**. **The key decides everything:** `wsc_test_…` works with practice jobs, `wsc_live_…` with real ones. Going live means changing the key, nothing else. Keep it on your server. Printing the client or its options never shows the key.

| Option       | Default                    | Meaning                                                                       |
| ------------ | -------------------------- | ----------------------------------------------------------------------------- |
| `APIKey`     | required                   | Your courier key                                                              |
| `Timeout`    | 30 seconds                 | How long one try may take                                                     |
| `MaxRetries` | 2                          | How often a call is sent again, when that is safe. `courier.Ptr(0)` turns it off |
| `BaseURL`    | `https://api.waysdrop.com` | Another address, for example your own test server                             |
| `HTTPClient` | Go's                       | Your own, for example for a proxy. A copy is used, and it follows no redirects |

### One rule for every method

A method has the name of the API's operation, and takes: **the context, the ids in the path, the body or the filters, then options.** So when a guide or an error says "use `getPickupCode`", the method is `GetPickupCode`. It returns the answer's `data`. Your editor shows what each method and field means.

| Work     | Methods                                                                                                          |
| -------- | ---------------------------------------------------------------------------------------------------------------- |
| Your key | `GetCourierAccount`                                                                                              |
| Jobs     | `ListJobRequests`, `AcceptJob`, `DeclineJob`, `AssignJob`, `ListJobs`, `GetJob`                                  |
| Stops    | `StartStop`, `ArriveAtStop`, `GetPickupCode`, `UploadProof`, `CompleteStop`, `FailStop`                          |
| Riders   | `ListRiders`, `InviteRider`, `GetRider`, `UpdateRider`, `RemoveRider`, `SendRiderLocations`                      |
| Vehicles | `ListVehicleTypes`, `UploadVehiclePhoto`, `AddVehicle`, `ListVehicles`, `GetVehicle`, `UpdateVehicle`, `RemoveVehicle` |
| Practice | `CreatePracticeJob`, `PlayPracticeEvent`, `ListPracticeEvents`                                                   |

Options, on every call: `courier.WithTimeout` and `courier.WithCorrelationID` (your own id for the call). Calls that change something also take `courier.WithIdempotencyKey`. To stop a call, or to limit all its tries together, cancel its context: you get the context's error.

Money is text in the smallest unit (`"150000"` NGN is 1,500.00 naira), with its currency. Times are text, UTC, ISO 8601; send one with `time.Now().UTC().Format(time.RFC3339)`.

### Run a practice job

With a test key you can do the whole flow alone. Nobody is rung and no money moves.

```go
created, err := client.CreatePracticeJob(ctx, courier.CreatePracticeJobRequest{Scenario: courier.PracticeScenarioSimple})
if err != nil {
	return err
}

// The request, with the riders who can take it.
answer, err := client.GetJob(ctx, created.JobID)
if err != nil || answer.Request == nil || len(answer.Request.Offers) == 0 {
	return err
}
rider := answer.Request.Offers[0].RiderID

if _, err := client.AcceptJob(ctx, created.JobID, courier.AcceptJobRequest{RiderID: rider}); err != nil {
	return err
}

// Now it is a job, with addresses, and NextStopID to work on.
answer, err = client.GetJob(ctx, created.JobID)
if err != nil {
	return err
}
if job := answer.Job; job != nil && job.NextStopID != nil && job.Practice != nil {
	here := courier.RiderLocation{Lat: job.Practice.StandHere.Lat, Lon: job.Practice.StandHere.Lon}
	_, err = client.ArriveAtStop(ctx, *job.NextStopID, courier.ArriveAtStopRequest{RiderID: rider, Location: here})
}
```

[`examples/courier/practice-job`](examples/courier/practice-job/main.go) goes on to the end: the pickup code, every drop-off, and the events your system would get. Run it with `go run ./examples/courier/practice-job`.

### Lists

A list can be read in two ways:

```go
// Every item. The next page is fetched when you get there.
jobs := client.ListJobs(ctx, &courier.ListJobsQuery{State: courier.ListJobsQueryStatePast})
for jobs.Next() {
	fmt.Println(jobs.Item().ID, jobs.Item().Status)
}
if err := jobs.Err(); err != nil {
	return err
}

// One page.
page, err := client.ListJobs(ctx, &courier.ListJobsQuery{Limit: 50}).Page()
if err != nil {
	return err
}
fmt.Println(len(page.Items), page.Page.NextCursor) // nil on the last page
```

### Photos

A file is `courier.FileBytes(data)`, `courier.FileReader(r)` or `courier.FilePath("handover.jpg")`. JPG, PNG, WebP or AVIF, up to 9 MB.

```go
proof, err := client.UploadProof(ctx, courier.UploadProofRequest{
	RiderID: riderID,
	StopID:  stopID,
	Kind:    courier.ProofKindPhoto,
	File:    courier.FilePath("handover.jpg"),
})
if err != nil {
	return err
}
_, err = client.CompleteStop(ctx, stopID, courier.CompleteStopRequest{
	RiderID:  riderID,
	Location: location,
	Code:     code,
	ProofIDs: []string{proof.ID},
})
```

A plain string is never a path: a path that comes from someone else could read any file on your server.

### Retries and idempotency

Every write is sent with an `Idempotency-Key`, so Waysdrop never does it twice. The client makes one for each call and uses the same one when it tries again.

| What happened                                                                  | Sent again?                                                                          |
| ------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------ |
| No connection, cut off, or no answer in time                                   | Yes                                                                                  |
| `429`, or `503` `SERVICE_BUSY`                                                 | Yes, after `Retry-After`. If that is over a minute, you get the error at once         |
| `500` `INTERNAL_ERROR`, or a proxy's `500`, `502`, `503` or `504`              | Yes                                                                                  |
| `409` `IDEMPOTENCY_REQUEST_IN_PROGRESS` (our first try is still being handled) | Yes                                                                                  |
| Anything else                                                                  | No. That includes `CODE_UNAVAILABLE`: the receiver has a new code, so ask for it     |

The wait is `Retry-After` (or half a second), doubled each time, plus a random part of a second.

To be able to repeat an action after your program restarts, make the key yourself and save it first:

```go
key := "accept-" + jobID // save it with the action, then:
_, err := client.AcceptJob(ctx, jobID, courier.AcceptJobRequest{RiderID: riderID}, courier.WithIdempotencyKey(key))
if err != nil {
	return err
}
```

A failed write has the key it used in `IdempotencyKey`. After `REQUEST_TIMED_OUT`, `CONNECTION_FAILED`, `INTERNAL_ERROR` or `IDEMPOTENCY_REQUEST_IN_PROGRESS`, send the same call with that key.

`SendRiderLocations` has no key: sending a position twice does no harm. Send `CapturedAt`, so a late one is not taken for a new one.

### When a call fails

A call that did not work gives a `*courier.CourierError`. Switch on `Code`, never on `Message`:

```go
_, err := client.CompleteStop(ctx, stopID, courier.CompleteStopRequest{RiderID: riderID, Location: location, Code: code})

var failed *courier.CourierError
switch {
case errors.As(err, &failed) && failed.Code == courier.CodeCodeInvalid:
	fmt.Println("Ask the receiver again. Tries left:", failed.Details.AttemptsLeft)
case errors.As(err, &failed):
	log.Println(failed.Code, failed.NextStep, failed.CorrelationID)
case err != nil:
	return err // a wrong argument, or your context ended
}
```

| Field               | Meaning                                                                              |
| ------------------- | ------------------------------------------------------------------------------------ |
| `Code`              | The stable name. `courier.CourierErrorCodes` lists them all, with what each means    |
| `Message`           | What went wrong, for people                                                          |
| `NextStep`          | What to do now                                                                       |
| `StatusCode`        | The HTTP status. 0 when there was no answer                                          |
| `Details`           | More for your code, such as `Errors` (each wrong field), `AttemptsLeft` or `Reason`  |
| `CorrelationID`     | The id of this call. Log it, and send it to support                                  |
| `RetryAfterSeconds` | How long to wait, when Waysdrop said so                                              |
| `IdempotencyKey`    | The key of this write, to send the same action again                                 |
| `Operation`         | The operation you called, such as `acceptJob`                                        |

Three codes come from the SDK itself: `CONNECTION_FAILED`, `REQUEST_TIMED_OUT` and `UNEXPECTED_RESPONSE` (something else answered, such as a proxy). A mistake in the call, such as an empty id, is a plain error, and nothing is sent. An error never contains your key.

**New values can appear.** A newer API can send a state, code or event this version does not know. You get it as it is, so always have a `default`.

### Webhooks

```go
package main

import (
	"io"
	"log"
	"net/http"
	"os"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier"
)

func webhook(w http.ResponseWriter, r *http.Request) {
	rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	event, err := courier.ConstructCourierEvent(rawBody, r.Header.Get(courier.WebhookV2SignatureHeader), []string{
		os.Getenv("WAYSDROP_WEBHOOK_SECRET"),
		os.Getenv("WAYSDROP_WEBHOOK_SECRET_PREVIOUS"), // only while you replace the secret
	}, nil)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch e := event.(type) {
	case *courier.JobRequestedEvent:
		saveOnce(e.ID, e.Data.Object.ID) // your own queue or database; the same event can come twice
	case *courier.JobCancelledEvent:
		saveOnce(e.ID, e.Data.Object.ID)
	default:
		// A type you don't handle, or a new one.
	}
	w.WriteHeader(http.StatusOK) // within 10 seconds, then do the work
}

func saveOnce(eventID, jobID string) {}

func main() {
	http.HandleFunc("/webhooks/waysdrop", webhook)
	log.Fatal(http.ListenAndServe(":8080", nil))
}
```

`event` is one of ten typed events (`courier.CourierEventTypes`), `ping` included, and `event.Data.Object` has that event's fields. Events carry ids and states, never customer details: read the job with `GetJob` and work with that. Always pass the raw bytes of the body; a body you decoded and wrote again does not match. A message more than 5 minutes old is refused.

The website's test button sends `ping`, a `*courier.PingEvent`. It is not about a job: **answer it with a 2xx** and do nothing else. Its `livemode` follows the address, so a test sent to a live address has `livemode: true`. A type this version does not know still comes through, as a `*courier.UnknownEvent`.

---

## OAuth (Sign in with Waysdrop)

Subpackage: `github.com/WaysdropHQ/waysdrop-go-sdk/v2/oauth`. Client IDs: `wdo_live_<32 hex>` / `wdo_staging_<32 hex>`.

| Method                                  | Description          |
| --------------------------------------- | -------------------- |
| `GetDiscovery()`                        | OpenID configuration |
| `BuildAuthorizeURL(scope, state, pkce)` | Authorization URL    |
| `ExchangeCode(code, codeVerifier)`      | Code → tokens        |
| `RefreshToken(refreshToken)`            | Refresh access token |
| `RevokeToken(token)`                    | Revoke token         |
| `GetUserInfo(accessToken)`              | User profile         |

PKCE: `GeneratePkcePair()`, `GenerateCodeVerifier()`, `GenerateCodeChallenge()`.

```go
import "github.com/WaysdropHQ/waysdrop-go-sdk/v2/oauth"

client, err := oauth.NewClient(oauth.ClientOptions{
    ClientID:     "wdo_staging_…",
    ClientSecret: "wdos_…", // confidential apps only
    RedirectURI:  "https://example.com/oauth/callback",
})
pkce, _ := oauth.GeneratePkcePair()
authorizeURL, _ := client.BuildAuthorizeURL("openid profile email", "csrf", &pkce)
// Redirect → on callback:
tokens, err := client.ExchangeCode(code, pkce.CodeVerifier)
user, err := client.GetUserInfo(tokens.AccessToken)
```

OAuth responses are raw JSON. Errors are `*oauth.Error`.

See [OAuth docs](https://www.waysdrop.com/doc/get-started/oauth) (for partners: sign in with your Waysdrop account and ask for access).

---

## License

MIT
