package mcp

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/httporigin"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/go-sdk/auth"
	"golang.org/x/oauth2"
)

type oauthGrantStore interface {
	LoadOAuthSession(ctx context.Context, target mcpserver.OAuthTarget) (payload []byte, binding string, found bool, err error)
	RefreshOAuthSession(ctx context.Context, server mcpserver.ID, binding string, payload []byte) error
	RemoveOAuthSession(ctx context.Context, server mcpserver.ID, binding string) error
}

type oauthSessionStore interface {
	oauthGrantStore
	BeginOAuthExchange(ctx context.Context, target mcpserver.OAuthTarget) (claim string, err error)
	CommitOAuthGrant(ctx context.Context, server mcpserver.ID, claim string, payload []byte) (binding string, err error)
}

const (
	oauthInvalidGrant       = "invalid_grant"
	oauthInvalidClient      = "invalid_client"
	oauthUnauthorizedClient = "unauthorized_client"
)

var errStoredOAuthRejected = errors.New("mcp oauth: token issuer rejected the stored grant")

type storedOAuthSession struct {
	Config storedOAuthConfig `json:"config"`
	Token  storedOAuthToken  `json:"token"`
}

type storedOAuthConfig struct {
	ClientID     string           `json:"clientId"`
	ClientSecret string           `json:"clientSecret,omitempty"`
	AuthURL      string           `json:"authUrl"`
	TokenURL     string           `json:"tokenUrl"`
	AuthStyle    oauth2.AuthStyle `json:"authStyle,omitempty"`
	RedirectURL  string           `json:"redirectUrl"`
	Scopes       []string         `json:"scopes,omitempty"`
}

type storedOAuthToken struct {
	AccessToken  string    `json:"accessToken"`
	TokenType    string    `json:"tokenType,omitempty"`
	RefreshToken string    `json:"refreshToken,omitempty"`
	Expiry       time.Time `json:"expiry,omitzero"`
}

func storedToken(token *oauth2.Token) storedOAuthToken {
	return storedOAuthToken{
		AccessToken: token.AccessToken, TokenType: token.TokenType, RefreshToken: token.RefreshToken, Expiry: token.Expiry.UTC(),
	}
}

func encodeOAuthSession(cfg *oauth2.Config, token *oauth2.Token) ([]byte, error) {
	if cfg == nil || token == nil {
		return nil, errors.New("mcp oauth: config and token are required")
	}
	session := storedOAuthSession{
		Config: storedOAuthConfig{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			AuthURL:      cfg.Endpoint.AuthURL,
			TokenURL:     cfg.Endpoint.TokenURL,
			AuthStyle:    cfg.Endpoint.AuthStyle,
			RedirectURL:  cfg.RedirectURL,
			Scopes:       slices.Clone(cfg.Scopes),
		},
		Token: storedToken(token),
	}
	if err := session.validate(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(session)
	if err != nil {
		return nil, fmt.Errorf("mcp oauth: encode session: %w", err)
	}
	return payload, nil
}

func decodeOAuthSession(payload []byte) (*oauth2.Config, *oauth2.Token, error) {
	var session storedOAuthSession
	if err := json.Unmarshal(payload, &session, json.RejectUnknownMembers(true)); err != nil {
		return nil, nil, fmt.Errorf("mcp oauth: decode session: %w", err)
	}
	if err := session.validate(); err != nil {
		return nil, nil, err
	}
	return &oauth2.Config{
		ClientID:     session.Config.ClientID,
		ClientSecret: session.Config.ClientSecret,
		Endpoint: oauth2.Endpoint{
			AuthURL:   session.Config.AuthURL,
			TokenURL:  session.Config.TokenURL,
			AuthStyle: session.Config.AuthStyle,
		},
		RedirectURL: session.Config.RedirectURL,
		Scopes:      slices.Clone(session.Config.Scopes),
	}, &oauth2.Token{
		AccessToken:  session.Token.AccessToken,
		TokenType:    session.Token.TokenType,
		RefreshToken: session.Token.RefreshToken,
		Expiry:       session.Token.Expiry,
	}, nil
}

func (s storedOAuthSession) validate() error {
	if err := s.Config.validate(); err != nil {
		return err
	}
	return s.Token.validate()
}

func (s storedOAuthConfig) validate() error {
	if s.ClientID == "" {
		return errors.New("mcp oauth: stored client id is empty")
	}
	switch s.AuthStyle {
	case oauth2.AuthStyleAutoDetect, oauth2.AuthStyleInParams, oauth2.AuthStyleInHeader:
	default:
		return errors.New("mcp oauth: stored client authentication style is invalid")
	}
	if err := validateStoredOAuthURL("authorization URL", s.AuthURL); err != nil {
		return err
	}
	if err := validateStoredOAuthURL("token URL", s.TokenURL); err != nil {
		return err
	}
	return validateStoredOAuthURL("redirect URL", s.RedirectURL)
}

func (s storedOAuthToken) validate() error {
	if s.AccessToken == "" {
		return errors.New("mcp oauth: stored access token is empty")
	}
	return nil
}

func validateStoredOAuthURL(field, raw string) error {
	if _, err := httporigin.ParseEndpoint(raw); err != nil {
		return fmt.Errorf("mcp oauth: stored %s is not an absolute HTTP(S) URL", field)
	}
	return nil
}

type oauthSession struct {
	store   oauthGrantStore
	server  mcpserver.ID
	binding string
}

func (s *oauthSession) refresh(ctx context.Context, cfg *oauth2.Config, token *oauth2.Token) error {
	payload, err := encodeOAuthSession(cfg, token)
	if err != nil {
		return err
	}
	if err := s.store.RefreshOAuthSession(ctx, s.server, s.binding, payload); err != nil {
		return fmt.Errorf("mcp oauth: persist refreshed grant for %q: %w", s.server, err)
	}
	return nil
}

func (s *oauthSession) remove(ctx context.Context) error {
	return s.store.RemoveOAuthSession(ctx, s.server, s.binding)
}

type sessionTokenSource struct {
	mu        sync.Mutex
	ctx       context.Context
	session   *oauthSession
	config    *oauth2.Config
	source    oauth2.TokenSource
	saved     storedOAuthToken
	rejection error
}

func (s *oauthSession) tokenSource(ctx context.Context, cfg *oauth2.Config, token *oauth2.Token) oauth2.TokenSource {
	return &sessionTokenSource{
		ctx: ctx, session: s, config: cfg, source: cfg.TokenSource(ctx, token), saved: storedToken(token),
	}
}

func (s *sessionTokenSource) Token() (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rejection != nil {
		return nil, s.rejection
	}
	token, err := s.source.Token()
	if err != nil {
		if !oauthCredentialRejected(err) {
			return nil, err
		}
		s.rejection = errors.Join(mcpserver.ErrAuthorizationRequired, errStoredOAuthRejected, s.session.remove(s.ctx))
		return nil, s.rejection
	}
	updated := storedToken(token)
	if updated == s.saved {
		return token, nil
	}
	if err := s.session.refresh(s.ctx, s.config, token); err != nil {
		return nil, err
	}
	s.saved = updated
	return token, nil
}

func oauthCredentialRejected(err error) bool {
	retrieveErr, ok := errors.AsType[*oauth2.RetrieveError](err)
	if !ok {
		return false
	}
	switch retrieveErr.ErrorCode {
	case oauthInvalidGrant, oauthInvalidClient, oauthUnauthorizedClient:
		return true
	default:
		return false
	}
}

// Boot never starts an interactive browser flow; an explicit authorization attempt
// owns user interaction.
type restoredOAuthHandler struct {
	source oauth2.TokenSource
}

var _ auth.OAuthHandler = (*restoredOAuthHandler)(nil)

func (r *restoredOAuthHandler) TokenSource(context.Context) (oauth2.TokenSource, error) {
	return r.source, nil
}

func (*restoredOAuthHandler) Authorize(_ context.Context, _ *http.Request, response *http.Response) error {
	return rejectAuthorizationChallenge(response)
}

func restoreOAuthHandler(
	ctx context.Context,
	lifetime context.Context,
	store oauthGrantStore,
	target mcpserver.OAuthTarget,
) (auth.OAuthHandler, error) {
	if lifetime == nil {
		return nil, errors.New("mcp oauth: lifetime is required")
	}
	payload, binding, found, err := store.LoadOAuthSession(ctx, target)
	if err != nil {
		return nil, fmt.Errorf("mcp oauth: load session for %q: %w", target.ID(), err)
	}
	if !found {
		return nil, nil
	}
	cfg, token, err := decodeOAuthSession(payload)
	if err != nil {
		return nil, fmt.Errorf("mcp oauth: restore session for %q: %w", target.ID(), err)
	}
	session := &oauthSession{store: store, server: target.ID(), binding: binding}
	if token.RefreshToken == "" && !token.Valid() {
		if err := session.remove(ctx); err != nil {
			return nil, fmt.Errorf("mcp oauth: remove expired session for %q: %w", target.ID(), err)
		}
		return nil, nil
	}
	refresh := context.WithValue(lifetime, oauth2.HTTPClient, oauthHTTPClient())
	return &restoredOAuthHandler{source: session.tokenSource(refresh, cfg, token)}, nil
}
