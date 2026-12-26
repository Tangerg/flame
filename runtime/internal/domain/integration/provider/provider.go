package provider

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
)

var (
	errIDRequired = errors.New("provider: id is required")
	errIDInvalid  = errors.New("provider: id is invalid")
)

var ErrCredentialDestination = errors.New("provider: changing destinations requires a new credential or explicit removal")

// ConnectionSource says who set the connection of a provider.
type ConnectionSource string

const (
	ConnectionSaved ConnectionSource = "saved"
	// ConnectionManaged is a saved one whose key is a managed secret.
	ConnectionManaged ConnectionSource = "managed"
	// ConnectionLaunch comes from the configuration Flame was launched with.
	ConnectionLaunch ConnectionSource = "launch"
)

// Provider has the connection a person saved on top of the one Flame was
// launched with. The launched one is never saved, so a changed launch
// configuration takes effect at the next start.
type Provider struct {
	revision string
	disabled bool
	id       flamemodel.ProviderIdentity
	saved    Connection
	launched Connection
}

func (p Provider) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprintf(state, "Provider{id:%q, saved:%v, launched:%v}", p.ID(), p.saved, p.launched)
}

// New is a provider that nobody has changed: enabled and without a connection.
func New(id string) (Provider, error) {
	if strings.TrimSpace(id) == "" {
		return Provider{}, errIDRequired
	}
	identity, err := flamemodel.NewProviderIdentity(id)
	if err != nil {
		return Provider{}, fmt.Errorf("%w: %w", errIDInvalid, err)
	}
	return Provider{id: identity}, nil
}

func Restore(id string, saved Connection, enabled bool, revision string) (Provider, error) {
	if revision == "" {
		return Provider{}, errors.New("provider: missing stored revision")
	}
	p, err := New(id)
	if err != nil {
		return Provider{}, err
	}
	p.saved = saved
	p.disabled = !enabled
	p.revision = revision
	return p, nil
}

func (p Provider) LaunchedWith(connection Connection) Provider {
	p.launched = connection
	return p
}

func (p Provider) ID() string        { return p.id.String() }
func (p Provider) Enabled() bool     { return !p.disabled }
func (p Provider) Revision() string  { return p.revision }
func (p Provider) Saved() Connection { return p.saved }

// Kept reports whether Flame holds anything for the provider.
func (p Provider) Kept() bool { return p.revision != "" || p.launched.Present() }

// Connection is what requests use. The saved one counts as soon as it says
// something that the launched one does not.
func (p Provider) Connection() Connection {
	if p.usesLaunched() {
		return p.launched
	}
	return p.saved
}

func (p Provider) usesLaunched() bool {
	return p.launched.Present() && p.launched.covers(p.saved)
}

// Source is empty for a provider without a connection.
func (p Provider) Source() ConnectionSource {
	switch {
	case p.usesLaunched():
		return ConnectionLaunch
	case p.saved.key.managed():
		return ConnectionManaged
	case p.saved.Present():
		return ConnectionSaved
	default:
		return ""
	}
}

// Implementation is the contribution that serves a provider and receives its
// key. Distributed reports that the distribution supplied its release.
type Implementation struct {
	Source      plugin.ContributionSource
	Distributed bool
}

// Resolve against the exact admitted contribution before handing any bytes
// to a provider. A removed grant remains replaceable, never a new fallback.
func (p Provider) KeyFor(implementation Implementation) (string, error) {
	connection := p.Connection()
	slot := connection.key.slot
	if !connection.key.managed() {
		return slot.Literal(), nil
	}
	source := implementation.Source.Member()
	recipient := secret.Recipient{
		InstallationID: source.InstallationID, Release: source.Release, ContributionID: source.Contribution,
		Provider: p.ID(), BaseURL: connection.baseURL.String(),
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
