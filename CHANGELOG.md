# Changelog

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
