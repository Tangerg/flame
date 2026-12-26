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

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/go-sdk/auth"
	"github.com/Tangerg/scope/httpguard"
	"golang.org/x/oauth2"
)

type oauthGrantStore interface {
	LoadOAuthSession(ctx context.Context, target mcpserver.OAuthTarget) (payload []byte, binding string, found bool, err error)
	RefreshOAuthSession(ctx context.Context, server mcpserver.Name, binding string, payload []byte) error
	RemoveOAuthSession(ctx context.Context, server mcpserver.Name, binding string) error
}

type oauthSessionStore interface {
	oauthGrantStore
	BeginOAuthExchange(ctx context.Context, target mcpserver.OAuthTarget) (claim string, err error)
	CommitOAuthGrant(ctx context.Context, server mcpserver.Name, claim string, payload []byte) (binding string, err error)
}

const (
	oauthInvalidGrant       = "invalid_grant"
	oauthInvalidClient      = "invalid_client"
	oauthUnauthorizedClient = "unauthorized_client"
	oauthRefreshTimeout     = 30 * time.Second
)

var (
	errStoredOAuthRejected = errors.New("mcp oauth: token issuer rejected the stored grant")
	errStoredOAuthExpired  = errors.New("mcp oauth: grant expired without a refresh token")
)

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
	if _, err := httpguard.ParseEndpoint(raw); err != nil {
		return fmt.Errorf("mcp oauth: stored %s is not an absolute HTTP(S) URL", field)
	}
	return nil
}

type oauthSession struct {
	store   oauthGrantStore
	server  mcpserver.Name
	binding string
}

type oauthExchange struct {
	store  oauthSessionStore
	server mcpserver.Name
	claim  string
}

func (e oauthExchange) commit(ctx context.Context, cfg *oauth2.Config, token *oauth2.Token) (*oauthSession, error) {
	payload, err := encodeOAuthSession(cfg, token)
	if err != nil {
		return nil, err
	}
	binding, err := e.store.CommitOAuthGrant(ctx, e.server, e.claim, payload)
	if err != nil {
		return nil, fmt.Errorf("mcp oauth: commit grant for %q: %w", e.server, err)
	}
	return &oauthSession{store: e.store, server: e.server, binding: binding}, nil
}

func (s *oauthSession) saveRotation(ctx context.Context, cfg *oauth2.Config, token *oauth2.Token) error {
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
	lifetime context.Context
	config   *oauth2.Config

	mu          sync.Mutex
	session     *oauthSession
	current     *oauth2.Token
	pendingSave bool
	rejection   error
	refresh     *tokenRefresh
}

type tokenRefresh struct {
	done  chan struct{}
	token *oauth2.Token
	err   error
}

func (s *oauthSession) tokenSource(lifetime context.Context, cfg *oauth2.Config, token *oauth2.Token) *sessionTokenSource {
	return &sessionTokenSource{lifetime: lifetime, session: s, config: cfg, current: token}
}

func (s *sessionTokenSource) Token() (*oauth2.Token, error) {
	return s.token(s.lifetime)
}

func (s *sessionTokenSource) admit(ctx context.Context, exchange oauthExchange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, err := exchange.commit(ctx, s.config, s.current)
	if err != nil {
		return err
	}
	s.session = session
	return nil
}

func (s *sessionTokenSource) token(ctx context.Context) (*oauth2.Token, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.rejection != nil {
		err := s.rejection
		s.mu.Unlock()
		return nil, err
	}
	// Before admission the issued token only proves the candidate connection.
	if s.session == nil || (!s.pendingSave && s.current.Valid()) {
		token := s.current
		s.mu.Unlock()
		return token, nil
	}
	refresh := s.refresh
	if refresh == nil {
		refresh = &tokenRefresh{done: make(chan struct{})}
		s.refresh = refresh
		go s.renew(refresh, s.current, s.pendingSave)
	}
	s.mu.Unlock()
	select {
	case <-refresh.done:
		return refresh.token, refresh.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *sessionTokenSource) renew(refresh *tokenRefresh, token *oauth2.Token, pendingSave bool) {
	// The issuer can rotate the grant even when the request waiting for it leaves.
	ctx, cancel := context.WithTimeout(s.lifetime, oauthRefreshTimeout)
	defer cancel()
	var err, rejection error
	if pendingSave {
		err = s.session.saveRotation(ctx, s.config, token)
		pendingSave = err != nil
	}
	if err == nil && !token.Valid() {
		var rotated *oauth2.Token
		rotated, err = s.rotate(ctx, token)
		switch err {
		case nil:
			token = rotated
			err = s.session.saveRotation(ctx, s.config, token)
			pendingSave = err != nil
		case errStoredOAuthExpired, errStoredOAuthRejected:
			token = nil
			rejection = errors.Join(mcpserver.ErrAuthorizationRequired, err, s.session.remove(ctx))
			err = rejection
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.current, s.pendingSave, s.rejection = token, pendingSave, rejection
	if err == nil {
		refresh.token = token
	}
	refresh.err = err
	s.refresh = nil
	close(refresh.done)
}

func (s *sessionTokenSource) rotate(ctx context.Context, previous *oauth2.Token) (*oauth2.Token, error) {
	if previous.RefreshToken == "" {
		return nil, errStoredOAuthExpired
	}
	token, err := s.config.TokenSource(ctx, previous).Token()
	if oauthCredentialRejected(err) {
		return nil, errStoredOAuthRejected
	}
	return token, err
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
func (*sessionTokenSource) Authorize(_ context.Context, _ *http.Request, response *http.Response) error {
	return rejectAuthorizationChallenge(response)
}

func (s *sessionTokenSource) TokenSource(ctx context.Context) (oauth2.TokenSource, error) {
	token, err := s.token(ctx)
	if err != nil {
		return nil, err
	}
	return oauth2.StaticTokenSource(token), nil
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
		return nil, fmt.Errorf("mcp oauth: load session for %q: %w", target.Name, err)
	}
	if !found {
		return nil, nil
	}
	cfg, token, err := decodeOAuthSession(payload)
	if err != nil {
		return nil, fmt.Errorf("mcp oauth: restore session for %q: %w", target.Name, err)
	}
	session := &oauthSession{store: store, server: target.Name, binding: binding}
	refresh := context.WithValue(lifetime, oauth2.HTTPClient, oauthHTTPClient())
	return session.tokenSource(refresh, cfg, token), nil
}
