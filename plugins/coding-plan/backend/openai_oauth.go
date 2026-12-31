package main

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	openAIAuth     = "https://auth.openai.com"
	openAIResource = "https://api.openai.com/v1"
	dynamicClient  = "dynamic_agent_client"
	planScope      = "chatgpt.tokens.use.direct"
)

type grant struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	IDToken string `json:"id_token"`
	Type    string `json:"token_type"`
	Scope   string `json:"scope"`
	Seconds int64  `json:"expires_in"`
}

type discovery struct {
	Issuer     string `json:"issuer"`
	JWKS       string `json:"jwks_uri"`
	Revocation string `json:"revocation_endpoint"`
}

// OAuth error bodies and transport errors can contain authorization data.
// Report only the failure class, including on malformed successful responses.
func authRequest(ctx context.Context, endpoint string, form url.Values, result any) error {
	target, err := url.Parse(endpoint)
	if err != nil || target.Scheme != "https" || target.Host != "auth.openai.com" || target.User != nil {
		return errors.New("chatgpt: invalid authorization endpoint")
	}
	method := http.MethodGet
	var body io.Reader
	if form != nil {
		method = http.MethodPost
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return errors.New("chatgpt: invalid authorization request")
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("User-Agent", "Flame")
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return errAuthUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 {
		return errAuthUnavailable
	}
	const maxSize = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil || len(raw) > maxSize {
		return errAuthUnavailable
	}
	if res.StatusCode != http.StatusOK {
		if form.Get("grant_type") == "refresh_token" {
			var failure struct {
				Error string `json:"error"`
			}
			if json.Unmarshal(raw, &failure) == nil {
				switch failure.Error {
				case "invalid_grant", "invalid_refresh_token", "token_expired", "refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused":
					return errRefreshEnded
				}
			}
		}
		return modelprovider.CredentialRejected
	}
	if result == nil {
		if len(bytes.TrimSpace(raw)) != 0 {
			return errors.New("chatgpt: unexpected revocation response")
		}
		return nil
	}
	if err := json.Unmarshal(raw, result); err != nil {
		return errors.New("chatgpt: invalid authorization response")
	}
	return nil
}

var (
	errAuthUnavailable = errors.New("chatgpt: authorization service unavailable")
	errRefreshEnded    = errors.New("chatgpt: refresh token no longer valid")
)

func discoverAuth(ctx context.Context) (discovery, error) {
	var d discovery
	if err := authRequest(ctx, openAIAuth+"/.well-known/openid-configuration", nil, &d); err != nil {
		return discovery{}, err
	}
	if d.Issuer != openAIAuth {
		return discovery{}, errors.New("chatgpt: invalid issuer")
	}
	return d, nil
}

func exchange(ctx context.Context, clientID string, form url.Values, priorScope string) (grant, error) {
	form.Set("client_id", clientID)
	form.Set("resource", openAIResource)
	var tokens grant
	if err := authRequest(ctx, openAIAuth+"/api/accounts/oauth/token", form, &tokens); err != nil {
		return grant{}, err
	}
	if tokens.Access == "" || tokens.Refresh == "" || !strings.EqualFold(tokens.Type, "Bearer") || tokens.Seconds <= 0 || tokens.Seconds > 86400 {
		return grant{}, errors.New("chatgpt: invalid token set")
	}
	if tokens.Scope == "" {
		tokens.Scope = priorScope
	}
	scopes := strings.Fields(tokens.Scope)
	if !slices.Contains(scopes, planScope) || !slices.Contains(scopes, "resource.invoke") {
		return grant{}, modelprovider.NotEntitled
	}
	return tokens, nil
}

type identity struct {
	jwt.Claims
	Nonce           string `json:"nonce"`
	Email           string `json:"email"`
	AuthorizedParty string `json:"azp"`
}

func verifyIdentity(ctx context.Context, raw, clientID, nonce string) (identity, error) {
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || len(token.Headers) != 1 || token.Headers[0].KeyID == "" {
		return identity{}, modelprovider.CredentialRejected
	}
	d, err := discoverAuth(ctx)
	if err != nil {
		return identity{}, err
	}
	var keys jose.JSONWebKeySet
	if err := authRequest(ctx, d.JWKS, nil, &keys); err != nil {
		return identity{}, err
	}
	matches := keys.Key(token.Headers[0].KeyID)
	if len(matches) != 1 || !matches[0].IsPublic() || (matches[0].Use != "" && matches[0].Use != "sig") || (matches[0].Algorithm != "" && matches[0].Algorithm != "RS256") {
		return identity{}, modelprovider.CredentialRejected
	}
	var id identity
	expected := jwt.Expected{Issuer: openAIAuth, AnyAudience: jwt.Audience{clientID}, Time: time.Now()}
	if token.Claims(matches[0].Key, &id) != nil || id.ValidateWithLeeway(expected, 0) != nil ||
		id.Subject == "" || id.Expiry == nil || id.Nonce != nonce ||
		((len(id.Audience) > 1 || id.AuthorizedParty != "") && id.AuthorizedParty != clientID) {
		return identity{}, modelprovider.CredentialRejected
	}
	return id, nil
}

func revoke(ctx context.Context, clientID, refresh string) bool {
	d, err := discoverAuth(ctx)
	if err != nil {
		return false
	}
	form := url.Values{"client_id": {clientID}, "token_type_hint": {"refresh_token"}, "token": {refresh}}
	err = authRequest(ctx, d.Revocation, form, nil)
	if errors.Is(err, errAuthUnavailable) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(500 * time.Millisecond):
			err = authRequest(ctx, d.Revocation, form, nil)
		}
	}
	return err == nil
}
