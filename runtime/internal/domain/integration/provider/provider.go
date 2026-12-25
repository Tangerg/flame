package provider

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/httpguard"
)

var (
	errIDRequired      = errors.New("provider: id is required")
	errIDInvalid       = errors.New("provider: id is invalid")
	errAPIKeyInvalid   = errors.New("provider: API key cannot have surrounding whitespace or contain control characters")
	errBaseURLInvalid  = errors.New("provider: base URL must be an absolute HTTP(S) URL without credentials, query, or fragment")
	errChangeCorrupted = errors.New("provider: change is corrupted")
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
func (k APIKey) Present() bool { return k.slot.Present() }

func (k APIKey) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte(secret.Redacted))
}

func (k APIKey) Stored() secret.Value { return k.slot }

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

type KeySource string

const (
	KeyStored      KeySource = "stored"
	KeyManaged     KeySource = "managed"
	KeyEnvironment KeySource = "environment"
)

type Credential struct {
	key    APIKey
	source KeySource
}

func (c Credential) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte(secret.Presence(c.Configured())))
}

func storedCredential(key APIKey) Credential {
	if !key.Present() {
		return Credential{}
	}
	if key.slot.ReferenceID() != "" {
		return Credential{key: key, source: KeyManaged}
	}
	return Credential{key: key, source: KeyStored}
}

func environmentCredential(key APIKey) Credential {
	if !key.Present() {
		return Credential{}
	}
	return Credential{key: key, source: KeyEnvironment}
}

func (c Credential) Configured() bool { return c.key.Present() }

func (c Credential) APIKey() (APIKey, bool) {
	return c.key, c.Configured()
}

func (c Credential) Source() (KeySource, bool) {
	if !c.Configured() {
		var absent KeySource
		return absent, false
	}
	return c.source, true
}

type Provider struct {
	revision   string
	disabled   bool
	id         flamemodel.ProviderIdentity
	credential Credential
	baseURL    BaseURL
}

func (p Provider) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprintf(
		state,
		"Provider{id:%q, credential:%v, baseURL:%q}",
		p.ID(),
		p.credential,
		p.baseURL.String(),
	)
}

func New(id string) (Provider, error) {
	return NewConfigured(id, APIKey{}, BaseURL{})
}

func NewConfigured(id string, key APIKey, baseURL BaseURL) (Provider, error) {
	if strings.TrimSpace(id) == "" {
		return Provider{}, errIDRequired
	}
	identity, err := flamemodel.NewProviderIdentity(id)
	if err != nil {
		return Provider{}, fmt.Errorf("%w: %w", errIDInvalid, err)
	}
	return Provider{id: identity, credential: storedCredential(key), baseURL: baseURL}, nil
}

func Restore(id string, key APIKey, baseURL BaseURL, enabled bool, revision string) (Provider, error) {
	if revision == "" {
		return Provider{}, errors.New("provider: missing stored revision")
	}
	p, err := NewConfigured(id, key, baseURL)
	if err != nil {
		return Provider{}, err
	}
	p.disabled = !enabled
	p.revision = revision
	return p, nil
}

func (p Provider) Enabled() bool    { return !p.disabled }
func (p Provider) Revision() string { return p.revision }

func (p Provider) ID() string { return p.id.String() }

func (p Provider) BaseURL() (BaseURL, bool) {
	return p.baseURL, p.baseURL.Present()
}

func (p Provider) Credential() (Credential, bool) {
	return p.credential, p.credential.Configured()
}

func (p Provider) APIKey() (APIKey, bool) {
	return p.credential.APIKey()
}

// Implementation is the installed contribution that serves a provider and
// receives its key. Distributed reports that the distribution supplied its release.
type Implementation struct {
	Source      extension.ContributionSource
	Distributed bool
}

// Resolve against the exact admitted contribution before handing any bytes
// to a provider. A removed grant remains replaceable, never a new fallback.
func (p Provider) KeyFor(implementation Implementation) (string, error) {
	slot := p.credential.key.slot
	if slot.ReferenceID() == "" {
		return slot.Literal(), nil
	}
	source := implementation.Source
	recipient := secret.Recipient{
		InstallationID: source.InstallationID, Release: source.Release, ContributionID: source.Contribution,
		Provider: p.ID(), BaseURL: p.baseURL.String(),
	}
	key, ok := slot.Resolve(recipient)
	if !ok && implementation.Distributed {
		recipient.Release = secret.DistributionRelease
		key, ok = slot.Resolve(recipient)
	}
	if !ok {
		return "", ErrCredentialDestination
	}
	if _, err := NewAPIKey(key); err != nil {
		return "", ErrCredentialDestination
	}
	return key, nil
}

type changeKind uint8

const (
	changePreserve changeKind = iota
	changeSet
	changeClear
)

type Change[T any] struct {
	kind  changeKind
	value T
}

func (c Change[T]) Format(state fmt.State, _ rune) {
	label := "invalid"
	switch c.kind {
	case changePreserve:
		label = "preserve"
	case changeSet:
		label = "set"
	case changeClear:
		label = "clear"
	}
	_, _ = fmt.Fprintf(state, "Change{%s}", label)
}

func Set[T any](value T) Change[T] {
	return Change[T]{kind: changeSet, value: value}
}

func Clear[T any]() Change[T] { return Change[T]{kind: changeClear} }

func (c Change[T]) Empty() bool { return c.kind == changePreserve }

func (c Change[T]) Resolve(current T) (T, error) {
	switch c.kind {
	case changePreserve:
		return current, nil
	case changeSet:
		return c.value, nil
	case changeClear:
		var cleared T
		return cleared, nil
	default:
		var cleared T
		return cleared, errChangeCorrupted
	}
}

type Patch struct {
	Enabled *bool
	APIKey  Change[APIKey]
	BaseURL Change[BaseURL]
}

func (p Patch) Empty() bool { return p.Enabled == nil && p.APIKey.Empty() && p.BaseURL.Empty() }

// Removing a saved destination or disabling it needs no live adapter.
func (p Patch) RequiresProfile() bool {
	return p.APIKey.kind == changeSet || p.BaseURL.kind == changeSet || p.Enabled != nil && *p.Enabled
}

func (p Patch) ClearsConnection() bool {
	return p.APIKey.kind == changeClear && p.BaseURL.kind == changeClear
}

func (p Patch) validate() error {
	if p.APIKey.kind == changeSet && !p.APIKey.value.Present() {
		return fmt.Errorf("%w: set API key", errChangeCorrupted)
	}
	if p.BaseURL.kind == changeSet && !p.BaseURL.value.Present() {
		return fmt.Errorf("%w: set base URL", errChangeCorrupted)
	}
	if p.APIKey.kind > changeClear || p.BaseURL.kind > changeClear {
		return errChangeCorrupted
	}
	return nil
}

var ErrCredentialDestination = errors.New("provider: changing destinations requires a new credential or explicit removal")

func (p Provider) Apply(patch Patch) (Provider, error) {
	if err := patch.validate(); err != nil {
		return Provider{}, err
	}
	switch patch.APIKey.kind {
	case changePreserve:
	case changeSet:
		p.credential = storedCredential(patch.APIKey.value)
	case changeClear:
		p.credential = Credential{}
	default:
		return Provider{}, errChangeCorrupted
	}
	baseURL, err := patch.BaseURL.Resolve(p.baseURL)
	if err != nil {
		return Provider{}, err
	}
	if baseURL != p.baseURL && patch.APIKey.Empty() && p.credential.Configured() {
		// The key of the environment belongs to the address that came with it.
		if p.credential.source != KeyEnvironment {
			return Provider{}, ErrCredentialDestination
		}
		p.credential = Credential{}
	}
	if patch.Enabled != nil {
		p.disabled = !*patch.Enabled
	}
	p.baseURL = baseURL
	return p, nil
}
