# waysdrop-go

Official Waysdrop SDK for Go 1.22+.

Partner API (`/api/*`), webhook helpers, and **OAuth** (Sign in with Waysdrop). OAuth is in subpackage `github.com/WaysdropHQ/waysdrop-go-sdk/v2/oauth`.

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

Errors are `*waysdrop.Error`.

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

| Method                                  | HTTP                                            | Returns                          |
| --------------------------------------- | ----------------------------------------------- | -------------------------------- |
| `GetWallet(currency)`                   | `GET /api/wallet`                               | `MerchantWallet, error`          |
| `CreatePaymentCheckout(body, currency)` | `POST /api/payments/checkout`                   | `PaymentCheckoutResponse, error` |
| `GetPaymentByExternalReference(ref)`    | `GET /api/payments/by-external-reference/{ref}` | `map[string]any, error`          |

Include `externalReference` in checkout / delivery bodies for idempotent reconciliation.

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

See [OAuth docs](https://docs.waysdrop.com/get-started/oauth).

---

## License

MIT
