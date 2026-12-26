package models

import (
	"cmp"
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
)

// ProviderProfile is what a plugin says about a provider that it serves.
type ProviderProfile struct {
	modelprovider.Profile
	Implementation provider.Implementation
}

// Connection is what a request to the provider carries. It fails while entry does
// not hold everything that the provider needs.
func (p ProviderProfile) Connection(entry provider.Provider) (modelprovider.Connection, error) {
	key, err := entry.KeyFor(p.Implementation)
	if err != nil {
		return modelprovider.Connection{}, fmt.Errorf("%w: %w", modelprovider.ErrKeyRequired, err)
	}
	connection := modelprovider.Connection{Provider: entry.ID(), APIKey: key, BaseURL: entry.Connection().BaseURL().String()}
	if err := p.Admit(connection); err != nil {
		return modelprovider.Connection{}, err
	}
	return connection, nil
}

// Reach is Connection for a request that does work. A provider that is turned off
// gets none.
func (p ProviderProfile) Reach(entry provider.Provider) (modelprovider.Connection, error) {
	if !entry.Enabled() {
		return modelprovider.Connection{}, ErrProviderDisabled
	}
	return p.Connection(entry)
}

// admitChange judges what patch has set in entry. Removing a connection and
// turning a provider off are always possible.
func (p ProviderProfile) admitChange(entry provider.Provider, patch provider.Patch) error {
	if patch.SetsKey() {
		if _, err := entry.KeyFor(p.Implementation); err != nil {
			return err
		}
	}
	if !patch.SetsConnection() {
		return nil
	}
	return p.AdmitEndpoint(entry.Connection().BaseURL().String())
}

// Offer is what the plugin chosen for a provider says about it, or why none
// serves the provider now. The zero Offer is that of an unknown provider.
type Offer struct {
	profile     *ProviderProfile
	unavailable error
}

func Offered(profile ProviderProfile) Offer { return Offer{profile: &profile} }

func Unavailable(reason error) Offer { return Offer{unavailable: reason} }

func (o Offer) Profile() (*ProviderProfile, error) {
	if o.profile == nil {
		return nil, cmp.Or(o.unavailable, ErrProviderUnsupported)
	}
	return o.profile, nil
}

// Implementations are the installed plugins that serve model providers.
type Implementations interface {
	// Offers names every provider that a plugin is chosen for, or only the given one.
	Offers(ctx context.Context, id string) (map[string]Offer, error)
	// CheckSource fails with ErrProviderChanged once another plugin or release
	// serves the provider.
	CheckSource(ctx context.Context, id string, source plugin.ContributionSource) error
	ListModels(ctx context.Context, source plugin.ContributionSource, connection modelprovider.Connection) ([]string, error)
	Verify(ctx context.Context, source plugin.ContributionSource, connection modelprovider.Connection) error
}
