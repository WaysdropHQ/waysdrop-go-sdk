package waysdrop_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

// leaks prints v every way a log line can and reports each that shows a secret:
// by value and by pointer, on its own, inside a struct, a slice and a map, and
// as a log/slog attribute.
func leaks[T any](t *testing.T, name string, v T, secrets ...string) {
	t.Helper()
	type holder struct {
		Value   T
		Pointer *T
	}
	forms := map[string]any{
		"value": v, "pointer": &v, "struct": holder{v, &v}, "pointer to struct": &holder{v, &v},
		"slice": []T{v}, "slice of pointers": []*T{&v}, "map": map[string]T{"k": v},
	}
	check := func(how, out string) {
		t.Helper()
		for _, s := range secrets {
			if strings.Contains(out, s) || strings.Contains(strings.ToLower(out), hex.EncodeToString([]byte(s))) {
				t.Errorf("%s %s shows a secret: %s", name, how, out)
			}
		}
	}
	for form, x := range forms {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%x", "%X"} {
			check(form+" "+verb, fmt.Sprintf(verb, x))
		}
		check(form+" Sprint", fmt.Sprint(x))
	}
	var out bytes.Buffer
	for _, x := range []any{v, &v} {
		slog.New(slog.NewTextHandler(&out, nil)).Info("m", "v", x)
		slog.New(slog.NewJSONHandler(&out, nil)).Info("m", "v", x)
	}
	check("slog", out.String())
}

const (
	secretToken = "SHOPPERSECRETTOKEN"
	secretCode  = "918273"
)

func TestNoStorefrontTypeShowsAShopperTokenOrSignInCode(t *testing.T) {
	leaks(t, "StorefrontCallOptions", waysdrop.StorefrontCallOptions{ShopperToken: secretToken, IdempotencyKey: "order-1"}, secretToken)
	leaks(t, "StorefrontShopperSession", waysdrop.StorefrontShopperSession{ShopperToken: secretToken, ExpiresAt: "2026-12-10T10:30:00.000Z"}, secretToken)
	leaks(t, "StorefrontVerifyRequest", waysdrop.StorefrontVerifyRequest{Contact: waysdrop.StorefrontEmail("a@example.com"), LoginID: "l1", Code: secretCode}, secretCode)
}

func TestNoMerchantTypeShowsTheKey(t *testing.T) {
	client := merchantClient(t, waysdrop.Options{})
	leaks(t, "Client", *client, apiKey)
	leaks(t, "Options", waysdrop.Options{APIKey: apiKey}, apiKey)
	leaks(t, "StorefrontAPI", *client.Storefront, apiKey)
	leaks(t, "StorefrontOrders", *client.Storefront.Orders, apiKey)
}

func TestPrintingKeepsWhatIsNotSecret(t *testing.T) {
	options := waysdrop.StorefrontCallOptions{ShopperToken: secretToken, IdempotencyKey: "order-1"}
	session := waysdrop.StorefrontShopperSession{ShopperToken: secretToken, ExpiresAt: "2026-12-10T10:30:00.000Z", CanOrder: true}
	for out, want := range map[string][]string{
		fmt.Sprintf("%+v", options):                          {"ShopperToken:[redacted]", "IdempotencyKey:order-1"},
		fmt.Sprintf("%+v", session):                          {"ShopperToken:[redacted]", "CanOrder:true"},
		session.String():                                     {"ShopperToken:[redacted]", "ExpiresAt:2026-12-10T10:30:00.000Z"},
		fmt.Sprintf("%+v", waysdrop.StorefrontCallOptions{}): {"ShopperToken: "},
	} {
		for _, part := range want {
			if !strings.Contains(out, part) {
				t.Errorf("%q lacks %q", out, part)
			}
		}
	}
}

// Merchants save the session, and the request bodies go to the API: JSON is not redacted.
func TestJSONOfTheSessionAndSignInBodyIsUnchanged(t *testing.T) {
	for want, v := range map[string]any{
		`{"shopperToken":"SHOPPERSECRETTOKEN","expiresAt":"e","sessionEndsAt":"s","canOrder":true}`: waysdrop.StorefrontShopperSession{ShopperToken: secretToken, ExpiresAt: "e", SessionEndsAt: "s", CanOrder: true},
		`{"code":"918273","email":"a@example.com","loginId":"l1"}`:                                  waysdrop.StorefrontVerifyRequest{Contact: waysdrop.StorefrontEmail("a@example.com"), LoginID: "l1", Code: secretCode},
	} {
		got, err := json.Marshal(v)
		if err != nil || string(got) != want {
			t.Errorf("%s %v, want %s", got, err, want)
		}
	}
}
