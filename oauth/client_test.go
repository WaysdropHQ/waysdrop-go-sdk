package oauth_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/oauth"
)

type oauthFixture struct {
	CodeVerifier  string `json:"code_verifier"`
	CodeChallenge string `json:"code_challenge"`
	ClientID      string `json:"clientId"`
	RedirectURI   string `json:"redirectUri"`
	Discovery     struct {
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		Issuer                string `json:"issuer"`
	} `json:"discovery"`
	TokenResponse struct {
		AccessToken string `json:"access_token"`
	} `json:"tokenResponse"`
	UserInfo struct {
		Sub string `json:"sub"`
	} `json:"userInfo"`
}

func loadFixture(t *testing.T) oauthFixture {
	t.Helper()
	path := filepath.Join("testdata", "oauth.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fx oauthFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	return fx
}

func TestValidateClientID(t *testing.T) {
	fx := loadFixture(t)
	if err := oauth.ValidateClientID("bad"); err == nil {
		t.Fatal("expected error")
	}
	if err := oauth.ValidateClientID(fx.ClientID); err != nil {
		t.Fatal(err)
	}
}

func TestPkceVector(t *testing.T) {
	fx := loadFixture(t)
	if got := oauth.GenerateCodeChallenge(fx.CodeVerifier, "S256"); got != fx.CodeChallenge {
		t.Fatalf("challenge mismatch: %s", got)
	}
}

func TestBuildAuthorizeURL(t *testing.T) {
	fx := loadFixture(t)
	pkce, err := oauth.GeneratePkcePair()
	if err != nil {
		t.Fatal(err)
	}
	url, err := oauth.BuildAuthorizeURL(fx.Discovery.AuthorizationEndpoint, fx.ClientID, fx.RedirectURI, "openid profile", "xyz", &pkce)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(url, "client_id=") || !strings.Contains(url, "code_challenge=") {
		t.Fatalf("missing params: %s", url)
	}
}

func TestInferIssuer(t *testing.T) {
	fx := loadFixture(t)
	if oauth.InferIssuer(fx.ClientID) != "https://staging-api.waysdrop.com" {
		t.Fatal("staging issuer mismatch")
	}
}
