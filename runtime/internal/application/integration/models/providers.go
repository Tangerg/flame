package models

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/scope/models/catalog"
	"go.opentelemetry.io/otel/trace"
)

type ProviderSummary struct {
	ID         string
	Version    string
	Enabled    bool
	BaseURL    *string
	HasKey     bool
	Source     provider.ConnectionSource
	Configured bool
	// Profile is nil while no plugin serves the provider.
	Profile *ProviderProfile
}

var (
	ErrProviderChanged  = errors.New("models: provider source or configuration changed")
	ErrProviderDisabled = errors.New("models: provider disabled")
)

type ProviderTestOutcome string

const (
	ProviderTestSucceeded          ProviderTestOutcome = "succeeded"
	ProviderTestNotConfigured      ProviderTestOutcome = "not_configured"
	ProviderTestFailed             ProviderTestOutcome = "failed"
	ProviderTestUnsupported        ProviderTestOutcome = "unsupported"
	ProviderTestNotEntitled        ProviderTestOutcome = "not_entitled"
	ProviderTestQuotaExhausted     ProviderTestOutcome = "quota_exhausted"
	ProviderTestInvalidCredentials ProviderTestOutcome = "invalid_credentials"
	ProviderTestTimedOut           ProviderTestOutcome = "timeout"
)

var ErrProviderCredentialsRejected = errors.New("models: provider credentials rejected")

var ErrDiscoveryFailed = errors.New("models: model discovery failed")

func (c *Coordinator) ListProviders(ctx context.Context, filter string) ([]ProviderSummary, error) {
	if filter != "" {
		entry, offer, err := c.provider(ctx, filter)
		if errors.Is(err, ErrProviderUnsupported) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return []ProviderSummary{providerSummary(filter, offer, entry)}, nil
	}
	entries, err := c.providers.List(ctx)
	if err != nil {
		return nil, err
	}
	offers, err := c.implementations.Offers(ctx, "")
	if err != nil {
		return nil, err
	}
	byID := make(map[string]provider.Provider, len(entries))
	for _, entry := range entries {
		byID[entry.ID()] = entry
		if _, known := offers[entry.ID()]; !known {
			offers[entry.ID()] = Offer{}
		}
	}
	out := make([]ProviderSummary, 0, len(offers))
	for _, id := range slices.Sorted(maps.Keys(offers)) {
		out = append(out, providerSummary(id, offers[id], byID[id]))
	}
	return out, nil
}

// provider joins what Flame holds for a provider with what its plugin offers. A
// connection survives the absence and the failure of the plugin.
func (c *Coordinator) provider(ctx context.Context, id string) (provider.Provider, Offer, error) {
	entry, err := c.providers.Get(ctx, id)
	if err != nil {
		return provider.Provider{}, Offer{}, err
	}
	offers, err := c.implementations.Offers(ctx, id)
	if err != nil {
		return provider.Provider{}, Offer{}, err
	}
	offer, known := offers[id]
	if !known && !entry.Kept() {
		return provider.Provider{}, Offer{}, ErrProviderUnsupported
	}
	return entry, offer, nil
}

// active is the provider while a plugin serves it.
func (c *Coordinator) active(ctx context.Context, id string) (provider.Provider, ProviderProfile, error) {
	entry, offer, err := c.provider(ctx, id)
	if err != nil {
		return provider.Provider{}, ProviderProfile{}, err
	}
	profile, err := offer.Profile()
	if err != nil {
		return provider.Provider{}, ProviderProfile{}, err
	}
	return entry, *profile, nil
}

func (c *Coordinator) UpdateProvider(ctx context.Context, id, version string, patch provider.Patch, complete operation.Reply[ProviderSummary]) error {
	_, offer, err := c.provider(ctx, id)
	if err != nil {
		return err
	}
	profile, unavailable := offer.Profile()
	if unavailable != nil && patch.RequiresProfile() {
		return unavailable
	}
	if patch.Empty() {
		return fmt.Errorf("%w: provider %q has no changes", ErrProviderUpdateRequired, id)
	}
	if err := complete(ctx, func(ctx context.Context) (ProviderSummary, error) {
		if profile != nil {
			if err := c.implementations.CheckSource(ctx, id, profile.Implementation.Source); err != nil {
				return ProviderSummary{}, err
			}
		}
		entry, err := c.providers.Update(ctx, id, func(entry provider.Provider) (provider.Provider, error) {
			if version != providerSummary(id, offer, entry).Version {
				return provider.Provider{}, ErrProviderChanged
			}
			next, err := entry.Apply(patch)
			if err != nil || profile == nil {
				return next, err
			}
			return next, profile.admitChange(next, patch)
		})
		if err != nil {
			return ProviderSummary{}, err
		}
		return providerSummary(id, offer, entry), nil
	}); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Models})
	return nil
}

// TestProvider tests the connection as patch would change it, and saves nothing.
func (c *Coordinator) TestProvider(ctx context.Context, id, version, model string, patch provider.Patch) (ProviderTestOutcome, error) {
	entry, profile, err := c.active(ctx, id)
	if err != nil {
		return "", err
	}
	if providerSummary(id, Offered(profile), entry).Version != version {
		return "", ErrProviderChanged
	}
	switch {
	case !patch.Empty():
		// Answers can be tested before they are saved and the provider is turned on.
		patch.Enabled = new(true)
		if entry, err = entry.Apply(patch); err != nil {
			return "", err
		}
		if err := profile.admitChange(entry, patch); err != nil {
			return "", err
		}
	case !entry.Enabled():
		return ProviderTestNotConfigured, nil
	}
	connection, err := profile.Connection(entry)
	if err != nil {
		return ProviderTestNotConfigured, nil
	}
	probeContext, cancelProbe := context.WithTimeout(ctx, providerProbeTimeout)
	defer cancelProbe()
	probeErr := c.probe(probeContext, profile, connection, model)
	if errors.Is(probeErr, ErrProviderChanged) {
		return "", ErrProviderChanged
	}
	if contextErr := ctx.Err(); contextErr != nil {
		return "", contextErr
	}
	if probeErr != nil {
		trace.SpanFromContext(ctx).RecordError(probeErr)
		slog.WarnContext(ctx, "models: provider test failed", telemetry.ProviderID(id), telemetry.Error(probeErr))
		switch {
		case errors.Is(probeErr, context.DeadlineExceeded):
			return ProviderTestTimedOut, nil
		case errors.Is(probeErr, modelprovider.VerificationUnsupported):
			return ProviderTestUnsupported, nil
		case errors.Is(probeErr, modelprovider.NotEntitled):
			return ProviderTestNotEntitled, nil
		case errors.Is(probeErr, modelprovider.QuotaExhausted):
			return ProviderTestQuotaExhausted, nil
		case errors.Is(probeErr, ErrProviderCredentialsRejected):
			return ProviderTestInvalidCredentials, nil
		}
		return ProviderTestFailed, nil
	}
	return ProviderTestSucceeded, nil
}

func (c *Coordinator) probe(ctx context.Context, profile ProviderProfile, connection modelprovider.Connection, model string) error {
	if model != "" {
		offered := profile.Models
		if profile.ModelSource == modelprovider.EndpointModels {
			var err error
			if offered, err = c.discover(ctx, profile, connection); err != nil {
				return err
			}
		}
		if !slices.ContainsFunc(offered, func(m catalog.Model) bool { return m.ID == model }) {
			return flamemodel.ErrUnsupported
		}
	}
	return c.implementations.Verify(ctx, profile.Implementation.Source, connection)
}

type Catalog struct {
	Models  []catalog.Model
	Enabled bool
}

func (c *Coordinator) ListModels(ctx context.Context, providerID string) (Catalog, error) {
	entry, profile, err := c.active(ctx, providerID)
	if err != nil {
		return Catalog{}, err
	}
	if profile.ModelSource == modelprovider.BundledModels {
		return Catalog{Models: profile.Models, Enabled: entry.Enabled()}, nil
	}
	if !entry.Enabled() {
		return Catalog{}, nil
	}
	connection, err := profile.Connection(entry)
	if err != nil {
		return Catalog{}, err
	}
	models, err := c.discover(ctx, profile, connection)
	if contextErr := ctx.Err(); contextErr != nil {
		return Catalog{}, contextErr
	}
	if err != nil {
		return Catalog{}, fmt.Errorf("models: discover provider %q: %w", providerID, err)
	}
	return Catalog{Models: models, Enabled: true}, nil
}

// discover lists the models of an endpoint with what is published about them.
func (c *Coordinator) discover(ctx context.Context, profile ProviderProfile, connection modelprovider.Connection) ([]catalog.Model, error) {
	ids, err := c.implementations.ListModels(ctx, profile.Implementation.Source, connection)
	if err != nil {
		return nil, err
	}
	models := make([]catalog.Model, 0, len(ids))
	for _, id := range ids {
		facts, published := profile.Model(id)
		if !published {
			facts = catalog.Model{ID: id}
		}
		models = append(models, facts)
	}
	return models, nil
}

func providerSummary(id string, offer Offer, entry provider.Provider) ProviderSummary {
	connection := entry.Connection()
	endpoint := connection.BaseURL()
	summary := ProviderSummary{ID: id, Enabled: entry.Enabled(), HasKey: connection.APIKey().Present(), Source: entry.Source()}
	if endpoint.Present() {
		summary.BaseURL = new(endpoint.String())
	}
	var source plugin.ContributionSource
	if profile, err := offer.Profile(); err == nil {
		_, incomplete := profile.Connection(entry)
		source, summary.Profile, summary.Configured = profile.Implementation.Source, profile, incomplete == nil
	}
	// Revision rotates on credential edits. Never fingerprint a secret into a public tag.
	summary.Version = identity.DigestStrings("provider", id, entry.Revision(), source.Installation.String(), source.Release.String(), source.Contribution.String(), endpoint.String(), string(summary.Source)).String()
	return summary
}
