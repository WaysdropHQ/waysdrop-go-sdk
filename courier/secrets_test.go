package courier_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier"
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
	secretKey  = "wsc_test_SECRETCOURIERKEY"
	secretCode = "918273"
	secretQR   = "SECRETQRTEXT"
)

func TestNoCourierTypeShowsTheKeyOrACode(t *testing.T) {
	client, err := courier.NewCourierClient(courier.Options{APIKey: secretKey})
	if err != nil {
		t.Fatal(err)
	}
	leaks(t, "CourierClient", *client, secretKey)
	leaks(t, "Options", courier.Options{APIKey: secretKey}, secretKey)
	leaks(t, "PickupCode", courier.PickupCode{StopID: "s1", Code: secretCode, QRText: secretQR}, secretCode, secretQR)
	leaks(t, "CompleteStopRequest", courier.CompleteStopRequest{RiderID: "r1", Code: secretCode}, secretCode)
}

// The codes still travel as they are.
func TestJSONOfTheCodesIsUnchanged(t *testing.T) {
	for part, v := range map[string]any{
		`"qrText":"SECRETQRTEXT"`: courier.PickupCode{Code: secretCode, QRText: secretQR},
		`"code":"918273"`:         courier.CompleteStopRequest{Code: secretCode},
	} {
		got, err := json.Marshal(v)
		if err != nil || !strings.Contains(string(got), part) {
			t.Errorf("%s %v, want %s", got, err, part)
		}
	}
}
