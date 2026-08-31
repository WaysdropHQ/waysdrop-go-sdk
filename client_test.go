package waysdrop_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/waysdrop/waysdrop-go"
)

type signatureFixture struct {
	APIKey    string `json:"apiKey"`
	RawBody   string `json:"rawBody"`
	Signature string `json:"signature"`
}

func loadFixture(t *testing.T) signatureFixture {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..", "waysdrop-api-spec", "fixtures")
	data, err := os.ReadFile(filepath.Join(root, "signature.json"))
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
