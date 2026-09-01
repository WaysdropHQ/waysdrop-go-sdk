# waysdrop-go

Official Waysdrop **Partner API** SDK for Go 1.22+.

```bash
go get github.com/waysdrop/waysdrop-go
```

## Client

```go
package main

import (
    "log"
    "github.com/waysdrop/waysdrop-go"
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

API keys default to staging (`wsp_staging_` → `https://staging-api.waysdrop.com`) or live (`wsp_live_` → `https://api.waysdrop.com`). Errors are `*waysdrop.Error`.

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

### Deliveries

| Method                                     | HTTP                           | Returns                         |
| ------------------------------------------ | ------------------------------ | ------------------------------- |
| `CreateDeliveryRequest(body, currency)`    | `POST /api/request`            | `CreateDeliveryResponse, error` |
| `CancelDeliveryRequest(deliveryID)`        | `POST /api/request/:id/cancel` | `CancelDeliveryResponse, error` |
| `ListDeliveries(params map[string]string)` | `GET /api/deliveries`          | `ListDeliveriesResponse, error` |
| `GetDelivery(deliveryID, currency)`        | `GET /api/deliveries/:id`      | `DeliveryDetail, error`         |

### Wallet & payments

| Method                                  | HTTP                          | Returns                          |
| --------------------------------------- | ----------------------------- | -------------------------------- |
| `GetWallet(currency)`                   | `GET /api/wallet`             | `MerchantWallet, error`          |
| `CreatePaymentCheckout(body, currency)` | `POST /api/payments/checkout` | `PaymentCheckoutResponse, error` |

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

---

## License

MIT
