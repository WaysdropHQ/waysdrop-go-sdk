# Changelog

## Unreleased

Nothing you wrote for 2.6.0 has to change.

- **Who brings a delivery.** `delivery.*` webhooks have a new field, `method`: `courier`, `warehouse`, `store`, or null (a store order not accepted yet, one the shopper collects, or one from before the field). With `store`, the store brings the order itself: `courier` is null and `delivery.assigned` is not sent. New values can be added, so keep a default branch. Type: `DeliveryMethod` (`DeliveryMethodCourier`, `DeliveryMethodWarehouse`, `DeliveryMethodStore`), to decode `data.object.method` from `event.Data`.

## 2.6.0 (API 3.1.0) - 2026-12-29

Nothing you wrote for 2.5.0 has to change, unless you build `DisplayMoneyLocal`, `PaymentCheckoutResponse`, `StorefrontProduct` or `StorefrontSyncProduct` without field names.

- **Set up webhooks from code.** `client.Webhooks`: `ListEventTypes`, `CreateEndpoint`, `ListEndpoints`, `GetEndpoint`, `UpdateEndpoint`, `DeleteEndpoint`, `RotateSecret`, `Ping`, `ListDeliveries`, `GetDelivery`, `ResendDelivery` and `Replay`. Choose which address of yours gets which events, see what was sent, and send it again up to 28 days back. Secret key only; none of it is billed. Printing or `log/slog` logging never shows the signing secret.
- **Upload package photos.** `client.UploadImages(files)` takes 1 to 7 images (`ImageBytes`, `ImageReader` or `ImagePath`) and gives back an address for each, to use as a package's `image`. A file over 9 MB, a HEIC photo, or a file that is not an image is an error before anything is sent.
- **An idempotency key used again with another body is refused.** The API now answers 409 `IDEMPOTENCY_KEY_REUSED` on `CreateDeliveryRequestWithOptions` too, as on `CreateMultiStopDelivery`, and nothing is created or charged. Before, it gave the first delivery back. To retry, send the same body with the same key. For a new delivery, use a new key.
- **New error codes.** `API_KEY_STORE_SUSPENDED` in `CommonErrorStatus`; `PAYMENT_UNAVAILABLE` and `CURRENCY_UNAVAILABLE` in `MultiStopErrorStatus` (`CreateDeliveryRequest` returns them too). New lists: `PaymentErrorStatus` (`TOP_UP_OVER_MAXIMUM`, `PAYMENT_UNAVAILABLE`), `CancelDeliveryErrorStatus` and `WebhookErrorStatus`.
- `(*Error).FieldErrors` and `Quota` are also filled where the API sends them in the other of its two places, as on `client.Webhooks`.
- **New or used.** `Condition` on `StorefrontProduct` and `StorefrontSyncProduct`: `NEW`, `USED` or none. `StorefrontSyncConditionClear` removes it.
- `Credit` on `CreatePaymentCheckout`: what your wallet gets when the payment is made.
- Fields the API already took, in the maps you send: `pinSource`, `gpsAccuracyM`, `gpsFixAt`, `landmark` and `deliveryInstructions` on an origin or destination; `courierIds`; `packageType` and `items` on `GetPricing`. `IsStale` and `FromSnapshot` on display amounts.
- Docs: leave `callbackUrl` out. Only Waysdrop's own pages are accepted there.

## 2.5.0 (API 3.1.0) - 2026-12-24

2.4.0 was not published on its own; its changes are in 2.5.0.

- **Courier API** as `courier.CourierClient` in `github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier`, for courier companies with their own `wsc_` key. All 29 operations, each a method with the operation's own name (`acceptJob` is `AcceptJob`); practice jobs with a test key.
    - Every write gets an `Idempotency-Key`, the same one on each retry. Lost connections, timeouts, `429`, a server that failed or was busy and `IDEMPOTENCY_REQUEST_IN_PROGRESS` are sent again, after `Retry-After`.
    - `*courier.CourierError` with `Code`, `NextStep`, `StatusCode`, `Details`, `CorrelationID`, `RetryAfterSeconds` and `IdempotencyKey`, and `courier.IsCode`.
    - Lists give one page with `Page()`, or every item with `Next()`, `Item()` and `Err()`.
    - `UploadProof` and `UploadVehiclePhoto` take `courier.FileBytes`, `FileReader` or `FilePath`.
    - `courier.ConstructCourierEvent` checks a webhook and gives one of ten typed events, `ping` included.
    - The types are made from the API contract (`go run ./contract/generate`), with its words as comments.
- **Safer Partner, Storefront and OAuth clients.** Nothing changes in names or in calls that worked before.
    - A redirect is no longer followed, so the key, token or client secret can't go to another address. A `3xx` answer is an error with its status.
    - `Options`, `Client`, `oauth.ClientOptions` and `oauth.Client` no longer show the key or client secret when printed, logged or serialised.
    - An answer that is not JSON (a proxy's page) is `*waysdrop.Error` or `*oauth.Error` with the status, never a parser error or a silent success.
    - Every call has a time limit (30 seconds), also with your own `HTTPClient` that has none.
    - A shopper token, access token or `ClientSecret` with a space, line break or other character that can't be in it is refused before anything is sent, without repeating it.
    - An id that is empty, `.` or `..` is refused, and `/`, `?` and `#` in an id are escaped, so an id can't reach another route (`CancelDeliveryRequest` and `DeletePackage` escaped nothing).
    - `VerifyMiddleware` reads at most 1 MB (a larger body is `413`) and gives the body on to your handler, which used to get an empty one.
    - A `BaseURL` or `Issuer` that is not a full `http` or `https` address is an error from `NewClient`, not a panic on the first call.
    - `oauth.Client.GetDiscovery` is safe to call from several goroutines.
- **Price offers in the Storefront API.** `Storefront.PriceOffers`: `Bounds`, `Make`, `List`, `Get`, `Accept`, `Counter`, `Decline`, `Withdraw`. A signed-in shopper offers your store a lower price on a product whose `TakesPriceOffers` is true. Every call takes `opts.ShopperToken`; those that change something also take `opts.IdempotencyKey` and need a phone sign-in. Your store answers in Waysdrop.
- **Buy at the agreed price.** `StorefrontBagItem.AtPriceOffer(offerID)` on the items of `Orders.Quote` and `Orders.Create`, when the offer's `CanOrder` is true. It is sold at the agreed price or refused (`PRICE_OFFER_UNAVAILABLE`), never at the full price instead. Quote lines and order items have `PriceSource` (`LIST`, `OFFER`, `PRICE_OFFER`) and `PriceOfferID`.
- **Webhook `price_offer.updated`**, typed as `StorefrontWebhookData.PriceOffer`.
- New error codes: `PRICE_OFFER_NOT_FOUND`, `PRICE_OFFER_CHANGED`, `PRICE_OFFER_REFUSED`, `PRICE_OFFER_LIMIT`, `PRICE_OFFER_UNAVAILABLE`, `PRICE_OFFER_IN_USE`.
- **Your orders, without a shopper.** `Storefront.Orders.List(storeID, params)`: the orders of a store and its branches placed with any of your API keys, newest first. Use `UpdatedSince` (or `UpdatedSinceText`) to catch up after your server was down.
- **Sign a shopper out.** `Storefront.Shoppers.SignOut(storeID, opts)` ends the token at once.
- **How long a sign-in lasts.** A shopper token ends 30 minutes after its last use, at the latest 2 hours after sign-in: `ExpiresAt` and `SessionEndsAt` on `Shoppers.Verify` and `Shoppers.Me`.
- **Sell from a branch.** Stock rows have `BranchProductID` and `BranchVariantID`: quote and order with them.
- **Match payments.** `CheckoutID` and `PaymentReference` on placed orders, order lists and orders.
- **Clearer errors.** `*waysdrop.Error` has `FieldErrors` (each wrong field of a `VALIDATION_FAILED`), `NextStep` and `CorrelationID`. `CommonErrorStatus` lists the codes any `/api/*` call can return. `StorefrontErrorStatus` has every code a quote, an order, a sign-in or a price offer can answer; `PRICING_UNAVAILABLE` is 503 there, and 422 on deliveries and return quotes. `DeliveryRequestErrorStatus` has the two codes only `CreateDeliveryRequest` returns.
- **`CreateDeliveryRequest` answers are typed further:** `Engine`, `Payment` (`*DeliveryRequestPayment`) and `Quote`.
- **Deprecated:** `WalletDebitFx.Source` on `CreateMultiStopDelivery`. It is still sent; don't use it.
- Also new on Storefront answers: `ClosedUntil` on stores and branches, `ClosedUntil` and `ClosedUntilLabel` on a quote's `Opening`, `Lon()` on a branch's `Location`, `Kind` on a quote's offers and progress, and the refund states `RefundDeclined` and `RefundNeedsSupport`.
- **Secrets stay out of logs.** Printing or `log/slog` logging never shows the shopper token (`StorefrontCallOptions`, `StorefrontShopperSession`), the sign-in code (`StorefrontVerifyRequest`), the OAuth tokens and PKCE verifier (`oauth.TokenResponse`, `oauth.PkcePair`) or the pickup and receiver codes (`courier.PickupCode`, `courier.CompleteStopRequest`). Their JSON is unchanged.
- **Resend the collection link.** `ResendCollectionLink(deliveryID)` sends the pickup contact a new link to confirm the courier's code, at most 1 a minute and 5 a day per pickup. Codes: `CollectionLinkErrorStatus`.
- Docs: `STORE_NOT_TRADING` does not stop reading orders, returns, price offer reads, `Shoppers.Me` or `Shoppers.SignOut`.

## 2.4.0 (API 3.1.0) - 2026-12-23

- **Safe retries on the single-delivery create.** New `CreateDeliveryRequestWithOptions(body, CreateDeliveryRequestOptions{IdempotencyKey, Currency})` sends `Idempotency-Key` on `POST /api/request`. Use one per delivery and send the same key on every retry: a repeat returns the first delivery and charges nothing again. Never reuse a key for another delivery. The key is `^[A-Za-z0-9_.:-]{1,255}$`, checked before any request, as on the other calls. Calls without a key are unchanged, and every one of them creates a delivery. `CreateDeliveryRequest(body, currency)` keeps its signature.

## 2.3.0 (API 3.1.0) - 2026-12-21

- **Webhooks v2 verification.** `VerifyWebhookV2(rawBody, header, secrets, opts)` checks the `Waysdrop-Signature` header (`t=<unix s>,v1=<hex>[,v1=…]`, HMAC-SHA256 over `t + "." + rawBody`) in constant time (`hmac.Equal`), accepts any `v1` against any of your secrets (rotation), and refuses a timestamp more than 300 s (default) from now. `ConstructWebhookEventV2` does the same and returns the parsed `*WebhookEventV2`.
- `WebhookSignatureError` with `Reason`: `ReasonMissingHeader`, `ReasonNoSecrets`, `ReasonMalformedHeader`, `ReasonTimestampOutOfTolerance`, `ReasonSignatureMismatch` or `ReasonInvalidJSON` (the spec's six codes), and `IsWebhookSignatureError(err, reason)`.
- Tested against the spec vectors (`fixtures/webhooks/v2/signature.json`) and vectors made with the server's own signer. The legacy `VerifySignature` (`x-waysdrop-signature`) is unchanged.

## 2.2.0 (API 3.1.0)

- **Storefront API** as `client.Storefront`, grouped as `Catalogue` (stores, branches, products, offers, product sync), `Stock` (read, and set with `Expected`), `Shoppers` (sign-in code, verify, `Me`), `Orders` (quote, create, get) and `Returns` (get, quote, book). Types for every request, response and row result. Request shapes that name exactly one thing are built with constructors (`StockBySKU` / `StockByVariantID` / `StockByProductID`, `BagItemVariant` / `BagItemProduct`, `StorefrontDeliveryNow` / `StorefrontScheduledDelivery` / `StorefrontPickup`, `StorefrontPhone` / `StorefrontEmail`) and an invalid one fails before any request.
- The shopper token is passed per call (`StorefrontCallOptions{ShopperToken}`, sent as `X-Shopper-Token`); routes that need it fail without one, before any request. `Stock.Set`, `Catalogue.SyncProducts`, `Orders.Create` and `Returns.Book` need an `IdempotencyKey`, checked the same way.
- `StorefrontErrorStatus` (each Storefront `details.code` with its HTTP status). A store that is suspended, inactive or switched off is `403 STORE_NOT_TRADING` on every call except `ListStores`.
- Storefront webhook v2 types: `StorefrontWebhookEventTypes`, `StorefrontWebhookEvent`, `ParseStorefrontWebhookEvent` and `IsStorefrontWebhookEvent`.
- Docs: `expected` on a stock row is compared with the listed `available` (min(product, variant) for a variant capped by its product), read under the lock, and a `CONFLICT` row carries that current figure. The offers list holds only live offers your store pays for (audiences `EVERYONE` and `PAST_BUYERS`), so a page can be short.

## 2.1.0 (API 3.0.0)

- **Multi-stop deliveries:** `QuoteMultiStopDelivery(body)` (`POST /api/deliveries/quote`) and `CreateMultiStopDelivery(body, CreateMultiStopDeliveryOptions{IdempotencyKey, Currency})` (`POST /api/deliveries`, `Idempotency-Key` required and checked before any request). Strict request types: a quote **or** stops (`NewCreateFromQuote` / `NewCreateFromStops`), `WALLET` with `WalletCurrency` or `CHECKOUT` with `CallbackURL` (`WalletPayment` / `CheckoutPayment`), `SCHEDULED` only with a `Slot`, and a `CourierChoice` that requires each mode's id (`MarshalJSON` errors before any request).
- **Typed errors:** `RecipientPhoneRequiredError` (422 `RECIPIENT_PHONE_REQUIRED`, with `Field()`, `Reason()` and `DropoffIndex`; `errors.As` matches it and `*Error`), `MultiStopErrorStatus`, `IsCode(err, code)`, and `(*Error).Field()`, `.Reason()` and `.RetryAfter` (from `Retry-After`).
- **Money:** `MoneyWire` / `MoneyInput` in integer minor units (strings), with `ParseMinorUnits` (to `*big.Int`) and `MinorUnits` / `MinorUnitsInt64`.
- **Reads:** `DeliveryDetail` gains `Engine`, and on `V2` `Stops` (`DeliveryStop`, the same object as `delivery.stop.*` webhooks), `PlanVersion` and `Outcome` (`IsV2()`). **Breaking:** `ListDeliveriesResponse.Data` is now `[]DeliveryListItem` (the summary the API returns, with `Engine` and `StopCount`); it was typed as `[]DeliveryDetail`. `GetDelivery` percent-encodes the id.
- **Type fixes to match the server:** `DeliveryType` is `P2P | ORDER | ERRAND`; `RouteType` is the server's enum (`INTER_CITY`, `INTER_STATE`, `INTER_REGION`, `INTER_COUNTRY`, `INTER_CONTINENT`); `DeliveryStatus` has the server's thirteen values. The constants are new; the existing string fields keep their type.

## 2.0.0 (API 3.0.0)

- **Breaking:** the module path is now `github.com/WaysdropHQ/waysdrop-go-sdk/v2` (Go semantic import versioning; it also matches the repository, which the old `github.com/waysdrop/waysdrop-go` path did not). Update imports to `github.com/WaysdropHQ/waysdrop-go-sdk/v2` and `.../v2/oauth`.
- **Breaking:** `DeliveryPackage.Size` is removed (the API answers a body carrying `size` with `400 PACKAGE_SIZE_REMOVED`).
- `PackageWeightInput` / `PackageWeightUnit` for the package body's `weight` (`{value, unit}`, required on create), and `DeliveryPackage.WeightDetail`.
- `(*Error).Code()`: the API's machine-readable code from `details.code`.

## 1.2.0

- Public API key validation (`wsp_pub_live_` / `wsp_pub_staging_`)
- `InferKeyType`, updated `InferBaseURL` for public keys
- `GetPaymentByExternalReference`

## 1.1.0

- OAuth subpackage `github.com/waysdrop/waysdrop-go/oauth`

## 1.0.1

- Comprehensive README with full API reference and examples

## 1.0.0

- Initial release: Partner API client (18 endpoints) + webhook verify/parse
- Typed response structs for all Partner API methods
