package provider

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/scope/httpguard"
)

var (
	errAPIKeyInvalid  = errors.New("provider: API key cannot have surrounding whitespace or contain control characters")
	errBaseURLInvalid = errors.New("provider: base URL must be an absolute HTTP(S) URL without credentials, query, or fragment")
)

// No String method, so formatting a Provider cannot print a key.
type APIKey struct {
	slot secret.Value
}

func NewAPIKey(value string) (APIKey, error) {
	if strings.TrimSpace(value) == "" {
		return APIKey{}, errors.New("provider: API key is required")
	}
	if strings.TrimSpace(value) != value || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return APIKey{}, errAPIKeyInvalid
	}
	return APIKey{slot: secret.Plain(value)}, nil
}

func ManagedKey(registry secret.Registry, id string) APIKey {
	return APIKey{slot: registry.Reference(id)}
}

func (k APIKey) Present() bool        { return k.slot.Present() }
func (k APIKey) Stored() secret.Value { return k.slot }
func (k APIKey) managed() bool        { return k.slot.ReferenceID() != "" }

func (k APIKey) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte(secret.Redacted))
}

type BaseURL struct {
	value string
}

func NewBaseURL(value string) (BaseURL, error) {
	if strings.ContainsRune(value, '\\') ||
		strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return BaseURL{}, errBaseURLInvalid
	}
	endpoint, err := httpguard.ParseEndpoint(value)
	if err != nil || endpoint.HasQuery() || endpoint.HasFragment() {
		return BaseURL{}, errBaseURLInvalid
	}
	parsed := endpoint.URL()
	parsed.Host = strings.ToLower(parsed.Host)
	normalized := parsed.String()
	return BaseURL{value: strings.TrimRight(normalized, "/")}, nil
}

func (u BaseURL) Present() bool  { return u.value != "" }
func (u BaseURL) String() string { return u.value }

// Connection is where requests go and the key that goes with them. A key belongs
// to the address it was entered for, so the two are saved and removed as one.
type Connection struct {
	baseURL BaseURL
	key     APIKey
}

func NewConnection(baseURL BaseURL, key APIKey) Connection {
	return Connection{baseURL: baseURL, key: key}
}

func (c Connection) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprintf(state, "Connection{baseURL:%q, key:%s}", c.baseURL.String(), secret.Presence(c.key.Present()))
}

func (c Connection) Present() bool    { return c != Connection{} }
func (c Connection) BaseURL() BaseURL { return c.baseURL }
func (c Connection) APIKey() APIKey   { return c.key }

// At is the connection at another address. Its key stays behind.
func (c Connection) At(baseURL BaseURL) Connection {
	if baseURL == c.baseURL {
		return c
	}
	return Connection{baseURL: baseURL}
}

func (c Connection) WithKey(key APIKey) Connection {
	c.key = key
	return c
}

// covers reports whether other says nothing that this connection does not.
func (c Connection) covers(other Connection) bool {
	return !other.key.Present() && (!other.baseURL.Present() || other.baseURL == c.baseURL)
}
