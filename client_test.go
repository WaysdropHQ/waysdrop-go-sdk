package waysdrop_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

type signatureFixture struct {
	APIKey    string `json:"apiKey"`
	RawBody   string `json:"rawBody"`
	Signature string `json:"signature"`
}

func loadFixture(t *testing.T) signatureFixture {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "tests", "fixtures", "signature.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f signatureFixture
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestValidateAPIKey(t *testing.T) {
	if err := waysdrop.ValidateAPIKey("bad"); err == nil {
		t.Fatal("expected error")
	}
	f := loadFixture(t)
	if err := waysdrop.ValidateAPIKey(f.APIKey); err != nil {
		t.Fatal(err)
	}
	if err := waysdrop.ValidateAPIKey("wsp_pub_staging_" + strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
}

func TestInferKeyType(t *testing.T) {
	f := loadFixture(t)
	typ, err := waysdrop.InferKeyType(f.APIKey)
	if err != nil || typ != "secret" {
		t.Fatalf("got %q err=%v", typ, err)
	}
	typ, err = waysdrop.InferKeyType("wsp_pub_live_" + strings.Repeat("a", 64))
	if err != nil || typ != "public" {
		t.Fatalf("got %q err=%v", typ, err)
	}
}

func TestVerifySignature(t *testing.T) {
	f := loadFixture(t)
	if !waysdrop.VerifySignature([]byte(f.RawBody), f.Signature, f.APIKey) {
		t.Fatal("expected valid signature")
	}
	if waysdrop.VerifySignature([]byte(f.RawBody), "bad", f.APIKey) {
		t.Fatal("expected invalid signature")
	}
}

func TestParseWebhook(t *testing.T) {
	f := loadFixture(t)
	envelope, err := waysdrop.ParseWebhook([]byte(f.RawBody))
	if err != nil {
		t.Fatal(err)
	}
	if envelope.Event != "p2p.delivery.created" {
		t.Fatalf("unexpected event %s", envelope.Event)
	}
	if envelope.Data["trackingId"] != "P2P-TEST-001" {
		t.Fatalf("unexpected data %+v", envelope.Data)
	}
}

func TestInferBaseURL(t *testing.T) {
	f := loadFixture(t)
	if waysdrop.InferBaseURL(f.APIKey) != "https://staging-api.waysdrop.com" {
		t.Fatal("staging url mismatch")
	}
}

func TestErrorCode(t *testing.T) {
	err := &waysdrop.Error{StatusCode: 400, Details: map[string]any{"code": "PACKAGE_SIZE_REMOVED", "field": "size"}}
	if err.Code() != "PACKAGE_SIZE_REMOVED" {
		t.Fatalf("code = %q", err.Code())
	}
	if (&waysdrop.Error{}).Code() != "" {
		t.Fatal("want empty code without details")
	}
}

func TestDeliveryPackageWeightDetail(t *testing.T) {
	var p waysdrop.DeliveryPackage
	raw := `{"id":"p1","name":"Rice","quantity":1,"weight":"22.67962","size":"LARGE","weightDetail":{"kg":"22.67962","display":{"value":"50","unit":"lb"}}}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if p.WeightDetail == nil || p.WeightDetail.Display.Value != "50" || p.WeightDetail.Display.Unit != waysdrop.PackageWeightPound {
		t.Fatalf("weightDetail = %+v", p.WeightDetail)
	}
	body, err := json.Marshal(map[string]any{"name": "Rice", "quantity": 1, "weight": waysdrop.PackageWeightInput{Value: "50", Unit: waysdrop.PackageWeightPound}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"weight":{"value":"50","unit":"lb"}`) {
		t.Fatalf("body = %s", body)
	}
}
