package oauth_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/oauth"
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
	secretClient   = "CLIENTSECRETVALUE"
	secretAccess   = "ACCESSSECRETVALUE"
	secretRefresh  = "REFRESHSECRETVALUE"
	secretVerifier = "VERIFIERSECRETVALUE"
)

func TestNoOAuthTypeShowsASecret(t *testing.T) {
	options := oauth.ClientOptions{ClientID: "wdo_staging_" + strings.Repeat("a", 32), ClientSecret: secretClient}
	client, err := oauth.NewClient(options)
	if err != nil {
		t.Fatal(err)
	}
	leaks(t, "Client", *client, secretClient)
	leaks(t, "ClientOptions", options, secretClient)
	leaks(t, "TokenResponse", oauth.TokenResponse{AccessToken: secretAccess, RefreshToken: secretRefresh, TokenType: "Bearer"}, secretAccess, secretRefresh)
	leaks(t, "PkcePair", oauth.PkcePair{CodeVerifier: secretVerifier, CodeChallenge: "challenge", CodeChallengeMethod: "S256"}, secretVerifier)
	// With "plain" the challenge is the verifier.
	leaks(t, "plain PkcePair", oauth.PkcePair{CodeVerifier: secretVerifier, CodeChallenge: secretVerifier, CodeChallengeMethod: "plain"}, secretVerifier)
}

// Apps save the tokens, so their JSON is not redacted.
func TestJSONOfTheTokensIsUnchanged(t *testing.T) {
	got, err := json.Marshal(oauth.TokenResponse{AccessToken: secretAccess, RefreshToken: secretRefresh, TokenType: "Bearer", ExpiresIn: 60, Scope: "openid"})
	want := `{"access_token":"ACCESSSECRETVALUE","token_type":"Bearer","expires_in":60,"refresh_token":"REFRESHSECRETVALUE","scope":"openid"}`
	if err != nil || string(got) != want {
		t.Fatal(string(got), err)
	}
}
