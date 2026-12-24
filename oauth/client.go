package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var clientIDPattern = regexp.MustCompile(`^wdo_(live|staging)_[a-f0-9]{32}$`)

type Error struct {
	StatusCode       int
	ErrorCode        string
	ErrorDescription string
	Message          string
}

func (e *Error) Error() string {
	if e.ErrorDescription != "" {
		return e.ErrorDescription
	}
	if e.Message != "" {
		return e.Message
	}
	return "oauth request failed"
}

type DiscoveryDocument struct {
	Issuer                            string   `json:"issuer"`
	AuthorizationEndpoint             string   `json:"authorization_endpoint"`
	TokenEndpoint                     string   `json:"token_endpoint"`
	UserinfoEndpoint                  string   `json:"userinfo_endpoint"`
	RevocationEndpoint                string   `json:"revocation_endpoint"`
	ResponseTypesSupported            []string `json:"response_types_supported"`
	GrantTypesSupported               []string `json:"grant_types_supported"`
	SubjectTypesSupported             []string `json:"subject_types_supported"`
	TokenEndpointAuthMethodsSupported []string `json:"token_endpoint_auth_methods_supported"`
	CodeChallengeMethodsSupported     []string `json:"code_challenge_methods_supported"`
	ScopesSupported                   []string `json:"scopes_supported"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

type ProfileSummary struct {
	ID           string  `json:"id"`
	Name         *string `json:"name,omitempty"`
	Tag          *string `json:"tag,omitempty"`
	Description  *string `json:"description,omitempty"`
	ProfilePhoto *string `json:"profile_photo,omitempty"`
}

type UserInfo struct {
	Sub             string           `json:"sub"`
	Email           *string          `json:"email,omitempty"`
	EmailVerified   *bool            `json:"email_verified,omitempty"`
	Name            *string          `json:"name,omitempty"`
	Picture         *string          `json:"picture,omitempty"`
	Phone           *string          `json:"phone,omitempty"`
	PhoneVerified   *bool            `json:"phone_verified,omitempty"`
	PersonalProfile *ProfileSummary  `json:"personal_profile,omitempty"`
	StoreProfiles   []ProfileSummary `json:"store_profiles,omitempty"`
	CourierProfiles []ProfileSummary `json:"courier_profiles,omitempty"`
}

type PkcePair struct {
	CodeVerifier        string
	CodeChallenge       string
	CodeChallengeMethod string
}

type ClientOptions struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	Issuer       string
	Timeout      time.Duration
	HTTPClient   *http.Client
}

type Client struct {
	clientID     string
	clientSecret secretValue
	redirectURI  string
	issuer       string
	httpClient   *http.Client
	discovery    *discoveryCache
}

func InferIssuer(clientID string) string {
	if strings.HasPrefix(clientID, "wdo_staging_") {
		return "https://staging-api.waysdrop.com"
	}
	if strings.HasPrefix(clientID, "wdo_live_") {
		return "https://api.waysdrop.com"
	}
	return "https://staging-api.waysdrop.com"
}

func ValidateClientID(clientID string) error {
	if !clientIDPattern.MatchString(clientID) {
		return errors.New("invalid OAuth client ID format: expected wdo_live_… or wdo_staging_… with 32 hex chars")
	}
	return nil
}

func GenerateCodeVerifier(length int) (string, error) {
	buf := make([]byte, length)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf)[:length], nil
}

func GenerateCodeChallenge(codeVerifier string, method string) string {
	if method == "plain" {
		return codeVerifier
	}
	sum := sha256.Sum256([]byte(codeVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func GeneratePkcePair() (PkcePair, error) {
	verifier, err := GenerateCodeVerifier(64)
	if err != nil {
		return PkcePair{}, err
	}
	return PkcePair{
		CodeVerifier:        verifier,
		CodeChallenge:       GenerateCodeChallenge(verifier, "S256"),
		CodeChallengeMethod: "S256",
	}, nil
}

func BuildAuthorizeURL(authorizationEndpoint, clientID, redirectURI, scope, state string, pkce *PkcePair) (string, error) {
	u, err := url.Parse(authorizationEndpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	if scope == "" {
		scope = "openid profile email"
	}
	q.Set("scope", scope)
	if state != "" {
		q.Set("state", state)
	}
	if pkce != nil {
		q.Set("code_challenge", pkce.CodeChallenge)
		q.Set("code_challenge_method", pkce.CodeChallengeMethod)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func NewClient(opts ClientOptions) (*Client, error) {
	if err := ValidateClientID(opts.ClientID); err != nil {
		return nil, err
	}
	// Empty: a public app, which has no secret.
	if !isPlainSecret(opts.ClientSecret) {
		return nil, errors.New("waysdrop: the client secret has a space, a line break or another character that can't be in it. Copy it again")
	}
	issuer := opts.Issuer
	if issuer == "" {
		issuer = InferIssuer(opts.ClientID)
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	if err := checkIssuer(strings.TrimRight(issuer, "/")); err != nil {
		return nil, err
	}
	return &Client{
		discovery:    &discoveryCache{},
		clientID:     opts.ClientID,
		clientSecret: newSecretValue(opts.ClientSecret),
		redirectURI:  opts.RedirectURI,
		issuer:       strings.TrimRight(issuer, "/"),
		httpClient:   safeHTTPClient(opts.HTTPClient, timeout),
	}, nil
}

func (c *Client) GetDiscovery() (*DiscoveryDocument, error) {
	if doc := c.discovery.get(); doc != nil {
		return doc, nil
	}
	var doc DiscoveryDocument
	if err := c.requestJSON(http.MethodGet, "/oauth/.well-known/openid-configuration", nil, nil, &doc); err != nil {
		return nil, err
	}
	return c.discovery.keep(&doc), nil
}

func (c *Client) BuildAuthorizeURL(scope, state string, pkce *PkcePair) (string, error) {
	return BuildAuthorizeURL(c.issuer+"/oauth/authorize", c.clientID, c.redirectURI, scope, state, pkce)
}

func (c *Client) ExchangeCode(code, codeVerifier string) (*TokenResponse, error) {
	body := map[string]string{
		"grant_type":   "authorization_code",
		"code":         code,
		"redirect_uri": c.redirectURI,
		"client_id":    c.clientID,
	}
	if secret := c.clientSecret.reveal(); secret != "" {
		body["client_secret"] = secret
	}
	if codeVerifier != "" {
		body["code_verifier"] = codeVerifier
	}
	var out TokenResponse
	if err := c.requestJSON(http.MethodPost, "/oauth/token", body, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) RefreshToken(refreshToken string) (*TokenResponse, error) {
	body := map[string]string{
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
		"client_id":     c.clientID,
	}
	if secret := c.clientSecret.reveal(); secret != "" {
		body["client_secret"] = secret
	}
	var out TokenResponse
	if err := c.requestJSON(http.MethodPost, "/oauth/token", body, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) RevokeToken(token string) error {
	body := map[string]string{
		"token":     token,
		"client_id": c.clientID,
	}
	if secret := c.clientSecret.reveal(); secret != "" {
		body["client_secret"] = secret
	}
	return c.requestJSON(http.MethodPost, "/oauth/revoke", body, nil, &map[string]bool{})
}

func (c *Client) GetUserInfo(accessToken string) (*UserInfo, error) {
	// Refused here and not repeated: an HTTP library can put a bad header in its error text.
	if !isPlainSecret(accessToken) {
		return nil, errors.New("waysdrop: the access token has a space, a line break or another character that can't be in it. Pass it exactly as the token response gave it")
	}
	headers := map[string]string{"Authorization": "Bearer " + accessToken}
	var out UserInfo
	if err := c.requestJSON(http.MethodGet, "/oauth/userinfo", nil, headers, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) requestJSON(method, path string, body map[string]string, headers map[string]string, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = strings.NewReader(string(b))
	}
	req, err := http.NewRequest(method, c.issuer+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return &Error{StatusCode: res.StatusCode, Message: fmt.Sprintf("The answer is a redirect (status %d). It is not followed, because your client secret or token would go along.", res.StatusCode)}
	}
	// Neither the body nor a parser's words about it are repeated: we don't know who wrote it.
	notOurs := &Error{StatusCode: res.StatusCode, Message: fmt.Sprintf("The answer (status %d) is not from the Waysdrop API.", res.StatusCode)}
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return notOurs
	}
	if res.StatusCode >= 400 {
		var payload map[string]any
		if json.Unmarshal(raw, &payload) != nil || payload == nil {
			return notOurs
		}
		oerr := &Error{StatusCode: res.StatusCode}
		if v, ok := payload["error"].(string); ok {
			oerr.ErrorCode = v
		}
		if v, ok := payload["error_description"].(string); ok {
			oerr.ErrorDescription = v
		}
		if v, ok := payload["message"].(string); ok {
			oerr.Message = v
		}
		return oerr
	}
	if len(raw) == 0 {
		return nil
	}
	if json.Unmarshal(raw, out) != nil {
		return notOurs
	}
	return nil
}
