package waysdrop_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

const (
	whT    int64 = 1764064800
	whBody       = `{"id":"evt_1","type":"ping"}`
	whS1         = "whsec_test_secret_1"
	whS2         = "whsec_test_secret_2"
	whSig1       = "2d8c9de56f2119e98f2d7a387ed72076c1ac7cc613657e59acbcd83540bc523f"
)

type whSpecFile struct {
	DefaultToleranceSec int64      `json:"defaultToleranceSec"`
	ErrorCodes          []string   `json:"errorCodes"`
	Signing             []whSigned `json:"signing"`
	Verification        []whCase   `json:"verification"`
}

type whSigned struct {
	Name      string   `json:"name"`
	Secrets   []string `json:"secrets"`
	Timestamp int64    `json:"timestamp"`
	RawBody   string   `json:"rawBody"`
	Header    string   `json:"header"`
	RawHex    string   `json:"rawBodyHex"`
}

type whCase struct {
	Name      string   `json:"name"`
	Header    string   `json:"header"`
	Secrets   []string `json:"secrets"`
	Now       int64    `json:"now"`
	RawBody   string   `json:"rawBody"`
	Tolerance int64    `json:"toleranceSec"`
	Expected  string   `json:"expected"`
}

func whLoad(t *testing.T, name string, out any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("tests", "fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
}

func whAt(sec int64) *waysdrop.VerifyWebhookV2Options {
	return &waysdrop.VerifyWebhookV2Options{Now: func() int64 { return sec }}
}

// whSign is an independent signer (the server's algorithm), for generated cases.
func whSign(secrets []string, t string, body []byte) string {
	parts := []string{"t=" + t}
	for _, s := range secrets {
		mac := hmac.New(sha256.New, []byte(s))
		mac.Write([]byte(t + "."))
		mac.Write(body)
		parts = append(parts, "v1="+hex.EncodeToString(mac.Sum(nil)))
	}
	return strings.Join(parts, ",")
}

func whOutcome(err error) string {
	if err == nil {
		return "OK"
	}
	var sigErr *waysdrop.WebhookSignatureError
	if !errors.As(err, &sigErr) {
		return "NOT_A_SIGNATURE_ERROR: " + err.Error()
	}
	return string(sigErr.Reason)
}

func whVerify(body, header string, secrets []string, opts *waysdrop.VerifyWebhookV2Options) string {
	return whOutcome(waysdrop.VerifyWebhookV2([]byte(body), header, secrets, opts))
}

func whWant(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %s, want %s", label, got, want)
	}
}

func TestWebhookV2_ReasonsMatchSpec(t *testing.T) {
	var spec whSpecFile
	whLoad(t, "webhook-v2-signature.json", &spec)
	got := []string{
		string(waysdrop.ReasonMissingHeader), string(waysdrop.ReasonNoSecrets),
		string(waysdrop.ReasonMalformedHeader), string(waysdrop.ReasonTimestampOutOfTolerance),
		string(waysdrop.ReasonSignatureMismatch), string(waysdrop.ReasonInvalidJSON),
	}
	want := append([]string(nil), spec.ErrorCodes...)
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reasons %v, spec %v", got, want)
	}
	if spec.DefaultToleranceSec != waysdrop.WebhookV2DefaultToleranceSeconds {
		t.Fatalf("default tolerance %d", spec.DefaultToleranceSec)
	}
}

func TestWebhookV2_SpecSigningVectors(t *testing.T) {
	var spec whSpecFile
	whLoad(t, "webhook-v2-signature.json", &spec)
	for _, v := range spec.Signing {
		t.Run(v.Name, func(t *testing.T) {
			whWant(t, "verify", whVerify(v.RawBody, v.Header, v.Secrets, whAt(v.Timestamp)), "OK")
			if got := whSign(v.Secrets, fmt.Sprint(v.Timestamp), []byte(v.RawBody)); got != v.Header {
				t.Errorf("signer %s != fixture header %s", got, v.Header)
			}
		})
	}
}

func TestWebhookV2_SpecVerificationVectors(t *testing.T) {
	var spec whSpecFile
	whLoad(t, "webhook-v2-signature.json", &spec)
	for _, v := range spec.Verification {
		t.Run(v.Name, func(t *testing.T) {
			tol := v.Tolerance
			opts := &waysdrop.VerifyWebhookV2Options{ToleranceSeconds: &tol, Now: func() int64 { return v.Now }}
			_, err := waysdrop.ConstructWebhookEventV2([]byte(v.RawBody), v.Header, v.Secrets, opts)
			whWant(t, v.Name, whOutcome(err), v.Expected)
		})
	}
}

func TestWebhookV2_ServerSignerVectors(t *testing.T) {
	var file struct {
		Vectors []whSigned `json:"vectors"`
	}
	whLoad(t, "webhook-v2-server-vectors.json", &file)
	if len(file.Vectors) == 0 {
		t.Fatal("no vectors")
	}
	for _, v := range file.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			bytes, err := hex.DecodeString(v.RawHex)
			if err != nil {
				t.Fatal(err)
			}
			if string(bytes) != v.RawBody {
				t.Fatalf("rawBodyHex does not match rawBody")
			}
			// Bytes, and a slice that sits at an offset of a larger array.
			padded := append(append([]byte{1, 2, 3}, bytes...), 9, 9, 9, 9)
			for _, body := range [][]byte{bytes, padded[3 : 3+len(bytes)]} {
				if err := waysdrop.VerifyWebhookV2(body, v.Header, v.Secrets, whAt(v.Timestamp)); err != nil {
					t.Errorf("all secrets: %v", err)
				}
			}
			for _, s := range v.Secrets {
				whWant(t, "secret alone", whVerify(v.RawBody, v.Header, []string{s}, whAt(v.Timestamp)), "OK")
			}
		})
	}
}

func TestWebhookV2_TamperedBodyAndWrongSecret(t *testing.T) {
	header := fmt.Sprintf("t=%d,v1=%s", whT, whSig1)
	whWant(t, "appended space", whVerify(whBody+" ", header, []string{whS1}, whAt(whT)), "SIGNATURE_MISMATCH")
	flipped := []byte(whBody)
	flipped[5] ^= 1
	whWant(t, "flipped bit", whVerify(string(flipped), header, []string{whS1}, whAt(whT)), "SIGNATURE_MISMATCH")
	whWant(t, "wrong secret", whVerify(whBody, header, []string{"whsec_wrong"}, whAt(whT)), "SIGNATURE_MISMATCH")
}

func TestWebhookV2_Tolerance(t *testing.T) {
	header := fmt.Sprintf("t=%d,v1=%s", whT, whSig1)
	s1 := []string{whS1}
	whWant(t, "+300", whVerify(whBody, header, s1, whAt(whT+300)), "OK")
	whWant(t, "-300", whVerify(whBody, header, s1, whAt(whT-300)), "OK")
	whWant(t, "+301", whVerify(whBody, header, s1, whAt(whT+301)), "TIMESTAMP_OUT_OF_TOLERANCE")
	whWant(t, "-301", whVerify(whBody, header, s1, whAt(whT-301)), "TIMESTAMP_OUT_OF_TOLERANCE")
	ten := int64(10)
	custom := &waysdrop.VerifyWebhookV2Options{ToleranceSeconds: &ten, Now: func() int64 { return whT + 11 }}
	whWant(t, "custom 10 at +11", whVerify(whBody, header, s1, custom), "TIMESTAMP_OUT_OF_TOLERANCE")
	// Default clock: a header from 2025 is long expired; a fresh one verifies.
	whWant(t, "default clock, old", whVerify(whBody, header, s1, nil), "TIMESTAMP_OUT_OF_TOLERANCE")
	fresh := whSign(s1, fmt.Sprint(time.Now().Unix()), []byte(whBody))
	whWant(t, "default clock, fresh", whVerify(whBody, fresh, s1, nil), "OK")
	// Milliseconds from a caller fail closed.
	whWant(t, "milliseconds", whVerify(whBody, header, s1, whAt(whT*1000)), "TIMESTAMP_OUT_OF_TOLERANCE")
	// No overflow at the extremes.
	whWant(t, "min int64", whVerify(whBody, header, s1, whAt(math.MinInt64)), "TIMESTAMP_OUT_OF_TOLERANCE")
	huge := int64(math.MaxInt64)
	wide := &waysdrop.VerifyWebhookV2Options{ToleranceSeconds: &huge, Now: func() int64 { return whT + 5 }}
	whWant(t, "max tolerance", whVerify(whBody, header, s1, wide), "OK")
}

func TestWebhookV2_LeadingZeroTimestamp(t *testing.T) {
	whWant(t, "t=0T with the server's signature",
		whVerify(whBody, fmt.Sprintf("t=0%d,v1=%s", whT, whSig1), []string{whS1}, whAt(whT)), "SIGNATURE_MISMATCH")
	signed := whSign([]string{whS1}, fmt.Sprintf("0%d", whT), []byte(whBody))
	whWant(t, "header signed over 0T.", whVerify(whBody, signed, []string{whS1}, whAt(whT)), "OK")
}

func TestWebhookV2_Rotation(t *testing.T) {
	header := whSign([]string{whS1, whS2}, fmt.Sprint(whT), []byte(whBody))
	for _, secrets := range [][]string{{whS1}, {whS2}, {whS1, whS2}, {whS2, whS1}, {"whsec_x", whS2}} {
		whWant(t, fmt.Sprint(secrets), whVerify(whBody, header, secrets, whAt(whT)), "OK")
	}
	// Header from before the rotation; the receiver already holds both secrets.
	pre := whSign([]string{whS1}, fmt.Sprint(whT), []byte(whBody))
	whWant(t, "pre-rotation header", whVerify(whBody, pre, []string{whS2, whS1}, whAt(whT)), "OK")
	whWant(t, "two wrong secrets", whVerify(whBody, header, []string{"whsec_x", "whsec_y"}, whAt(whT)), "SIGNATURE_MISMATCH")
}

func TestWebhookV2_MalformedHeaders(t *testing.T) {
	cases := []string{
		"garbage",
		"t=",
		"v1=" + whSig1,
		fmt.Sprintf("t=%d", whT),
		fmt.Sprintf("t=%d,", whT),
		fmt.Sprintf(",t=%d,v1=%s", whT, whSig1),
		fmt.Sprintf("t=%d,=x,v1=%s", whT, whSig1),
		fmt.Sprintf("t=%d,v1", whT),
		"t=-1,v1=" + whSig1,
		"t=1.5,v1=" + whSig1,
		"t=0x10,v1=" + whSig1,
		"t=1234567890123,v1=" + whSig1,
		fmt.Sprintf("t=%d,t=%d,v1=%s", whT, whT, whSig1),
		fmt.Sprintf("t= %d,v1=%s", whT, whSig1),
		fmt.Sprintf("t=%d, v1=%s", whT, whSig1),
		fmt.Sprintf("t=%d,v1=%s", whT, whSig1[1:]),
		fmt.Sprintf("t=%d,v1=%s0", whT, whSig1),
		fmt.Sprintf("t=%d,v1=%s", whT, strings.ToUpper(whSig1)),
		fmt.Sprintf("t=%d,v1=%s", whT, strings.Repeat("z", 64)),
		fmt.Sprintf("t=%d,v1=%s,", whT, whSig1) + strings.Repeat("x", 1024),
		fmt.Sprintf("t=%d\n,v1=%s", whT, whSig1),
		fmt.Sprintf("t=%d,v1=%s\n", whT, whSig1),
		fmt.Sprintf("t=%d,v1=%s,x=\u00e9", whT, whSig1),                            // non-ASCII byte
		fmt.Sprintf("t=%d,v1=%s,x=%s", whT, whSig1, strings.Repeat("\u00e9", 300)), // over 1024 bytes
		fmt.Sprintf("t=\u0661\u0662,v1=%s", whSig1),                                // Arabic-Indic digits
	}
	for _, h := range cases {
		whWant(t, h, whVerify(whBody, h, []string{whS1}, whAt(whT)), "MALFORMED_HEADER")
	}
}

func TestWebhookV2_ParsingSkipsUnknownAndCapsAtEight(t *testing.T) {
	zeros := strings.Repeat("0", 64)
	s1 := []string{whS1}
	whWant(t, "unknown schemes and keys",
		whVerify(whBody, fmt.Sprintf("v2=ab,t=%d,x=y,v1=%s,v1=%s", whT, zeros, whSig1), s1, whAt(whT)), "OK")
	build := func(decoys int) string {
		parts := []string{fmt.Sprintf("t=%d", whT)}
		for i := 0; i < decoys; i++ {
			parts = append(parts, "v1="+zeros)
		}
		return strings.Join(append(parts, "v1="+whSig1), ",")
	}
	whWant(t, "eight decoys then the real one", whVerify(whBody, build(8), s1, whAt(whT)), "SIGNATURE_MISMATCH")
	whWant(t, "seven decoys then the real one", whVerify(whBody, build(7), s1, whAt(whT)), "OK")
}

func TestWebhookV2_CheckOrder(t *testing.T) {
	good := fmt.Sprintf("t=%d,v1=%s", whT, whSig1)
	whWant(t, "no header, no secrets", whVerify(whBody, "", nil, whAt(whT)), "MISSING_HEADER")
	whWant(t, "garbage, no secrets", whVerify(whBody, "garbage", nil, whAt(whT)), "NO_SECRETS")
	for _, none := range [][]string{nil, {}, {""}, {"", ""}} {
		whWant(t, fmt.Sprintf("%q", none), whVerify(whBody, good, none, whAt(whT)), "NO_SECRETS")
	}
	whWant(t, "time before MAC",
		whVerify(whBody, "t=1,v1="+strings.Repeat("0", 64), []string{whS1}, whAt(whT)), "TIMESTAMP_OUT_OF_TOLERANCE")
}

func TestWebhookV2_BadOptionsAreNotAPass(t *testing.T) {
	header := fmt.Sprintf("t=%d,v1=%s", whT, whSig1)
	minusOne := int64(-1)
	opts := &waysdrop.VerifyWebhookV2Options{ToleranceSeconds: &minusOne, Now: func() int64 { return whT }}
	err := waysdrop.VerifyWebhookV2([]byte(whBody), header, []string{whS1}, opts)
	if err == nil {
		t.Fatal("negative tolerance passed")
	}
	var sigErr *waysdrop.WebhookSignatureError
	if errors.As(err, &sigErr) {
		t.Fatalf("bad options must be a plain error, got %v", sigErr.Reason)
	}
}

func TestWebhookV2_ErrorsNeverCarrySecretsHeaderOrBody(t *testing.T) {
	secret, body := "whsec_do_not_leak_me", "secret body text"
	header := fmt.Sprintf("t=%d,v1=%s", whT, whSig1)
	err := waysdrop.VerifyWebhookV2([]byte(body), header, []string{secret}, whAt(whT))
	if err == nil {
		t.Fatal("should fail")
	}
	encoded, _ := json.Marshal(err)
	text := fmt.Sprintf("%s %v %+v %#v %s", err.Error(), err, err, err, encoded)
	for _, leak := range []string{secret, whSig1, body, header} {
		if strings.Contains(text, leak) {
			t.Errorf("error text contains %q", leak)
		}
	}
	if !waysdrop.IsWebhookSignatureError(err, waysdrop.ReasonSignatureMismatch) {
		t.Error("IsWebhookSignatureError should match SIGNATURE_MISMATCH")
	}
	if waysdrop.IsWebhookSignatureError(err, waysdrop.ReasonNoSecrets) {
		t.Error("IsWebhookSignatureError should not match NO_SECRETS")
	}
}

func TestWebhookV2_ConstructReturnsParsedEvent(t *testing.T) {
	var spec whSpecFile
	whLoad(t, "webhook-v2-signature.json", &spec)
	for _, v := range spec.Signing {
		if v.Name != "ping-fixture-body" {
			continue
		}
		event, err := waysdrop.ConstructWebhookEventV2([]byte(v.RawBody), v.Header, v.Secrets, whAt(v.Timestamp))
		if err != nil {
			t.Fatal(err)
		}
		if event.Type != "ping" || event.Sequence != 24 {
			t.Fatalf("type %q sequence %d", event.Type, event.Sequence)
		}
		var data struct {
			Object struct {
				Object string `json:"object"`
			} `json:"object"`
		}
		if err := json.Unmarshal(event.Data, &data); err != nil || data.Object.Object != "ping" {
			t.Fatalf("data %s: %v", event.Data, err)
		}
		return
	}
	t.Fatal("ping-fixture-body vector not found")
}

func TestWebhookV2_ConstructSignedButNotJSON(t *testing.T) {
	for _, body := range []string{"not json", "", "{", `{"id":"e"} x`, "\uFEFF{}", "{\"id\":\"\xff\"}", `{"sequence":NaN}`} {
		header := whSign([]string{whS1}, fmt.Sprint(whT), []byte(body))
		_, err := waysdrop.ConstructWebhookEventV2([]byte(body), header, []string{whS1}, whAt(whT))
		whWant(t, fmt.Sprintf("%q", body), whOutcome(err), "INVALID_JSON")
	}
	event, err := waysdrop.ConstructWebhookEventV2([]byte("not json"), fmt.Sprintf("t=%d,v1=%s", whT, whSig1), []string{whS1}, whAt(whT))
	if event != nil {
		t.Error("event returned for an unsigned body")
	}
	whWant(t, "unsigned not json verifies first", whOutcome(err), "SIGNATURE_MISMATCH")
}

func TestWebhookV2_PropertyRandomRoundTrip(t *testing.T) {
	rnd := rand.New(rand.NewSource(0x5eed)) // seeded: a failure is reproducible
	randBytes := func(n int) []byte {
		b := make([]byte, n)
		rnd.Read(b)
		return b
	}
	for i := 0; i < 300; i++ {
		body := randBytes(rnd.Intn(512))
		secrets := make([]string, 1+rnd.Intn(3))
		for j := range secrets {
			secrets[j] = "whsec_" + hex.EncodeToString(randBytes(32))
		}
		tt := rnd.Int63n(1 << 31)
		text := fmt.Sprint(tt)
		header := whSign(secrets, text, body)
		skew := int64(rnd.Intn(601) - 300)
		one := []string{secrets[rnd.Intn(len(secrets))]}
		if err := waysdrop.VerifyWebhookV2(body, header, one, whAt(tt+skew)); err != nil {
			t.Fatalf("case %d: round trip failed: %v", i, err)
		}
		if len(body) > 0 {
			tampered := append([]byte(nil), body...)
			tampered[rnd.Intn(len(tampered))] ^= 1 << uint(rnd.Intn(8))
			whWant(t, "flipped bit", whOutcome(waysdrop.VerifyWebhookV2(tampered, header, secrets, whAt(tt))), "SIGNATURE_MISMATCH")
		}
		appended := append(append([]byte(nil), body...), byte(rnd.Intn(256)))
		whWant(t, "appended byte", whOutcome(waysdrop.VerifyWebhookV2(appended, header, secrets, whAt(tt))), "SIGNATURE_MISMATCH")
		whWant(t, "changed secret", whOutcome(waysdrop.VerifyWebhookV2(body, header, []string{secrets[0] + "x"}, whAt(tt))), "SIGNATURE_MISMATCH")
		moved := strings.Replace(header, "t="+text, fmt.Sprintf("t=%d", tt+1), 1)
		whWant(t, "t+1", whOutcome(waysdrop.VerifyWebhookV2(body, moved, secrets, whAt(tt))), "SIGNATURE_MISMATCH")
	}
}

func TestWebhookV2_LegacyVerifySignatureUnchanged(t *testing.T) {
	key := "wsp_staging_" + strings.Repeat("a", 64)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(whBody))
	sig := hex.EncodeToString(mac.Sum(nil))
	if !waysdrop.VerifySignature([]byte(whBody), sig, key) {
		t.Error("legacy signature should verify")
	}
	if waysdrop.VerifySignature([]byte(whBody), fmt.Sprintf("t=%d,v1=%s", whT, sig), key) {
		t.Error("a v2 header must not pass the legacy verifier")
	}
}

// Known, null and unknown delivery methods all come through.
func TestWebhookDeliveryMethod(t *testing.T) {
	known := func(m waysdrop.DeliveryMethod) *waysdrop.DeliveryMethod { return &m }
	cases := map[string]*waysdrop.DeliveryMethod{
		`"courier"`:   known(waysdrop.DeliveryMethodCourier),
		`"warehouse"`: known(waysdrop.DeliveryMethodWarehouse),
		`"store"`:     known(waysdrop.DeliveryMethodStore),
		`"drone"`:     known(waysdrop.DeliveryMethod("drone")),
		`null`:        nil,
	}
	for sent, want := range cases {
		body := []byte(`{"id":"evt_m","type":"delivery.collected","data":{"object":{"object":"delivery","id":"d1","method":` + sent + `}}}`)
		var event waysdrop.WebhookEventV2
		var data struct {
			Object struct {
				Method *waysdrop.DeliveryMethod `json:"method"`
			} `json:"object"`
		}
		if err := json.Unmarshal(body, &event); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(event.Data, &data); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(data.Object.Method, want) {
			t.Errorf("method %s: got %v", sent, data.Object.Method)
		}
	}
}
