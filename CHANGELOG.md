# Changelog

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
