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
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	"github.com/Tangerg/scope/models/catalog"
	"go.opentelemetry.io/otel/trace"
)

type ProviderSummary struct {
	ID               string
	Version          string
	Enabled          bool
	BaseURL          *string
	CredentialSource provider.KeySource
	Configured       bool
	Profile          *ProviderProfile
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
	ProviderTestInvalidCredentials ProviderTestOutcome = "invalid_credentials"
	ProviderTestTimedOut           ProviderTestOutcome = "timeout"
)

var ErrProviderCredentialsRejected = errors.New("models: provider credentials rejected")

var ErrModelDiscoveryFailed = errors.New("models: model discovery failed")

func (c *Coordinator) ListProviders(ctx context.Context, filter string) ([]ProviderSummary, error) {
	if filter != "" {
		entry, profile, err := c.provider(ctx, filter)
		if errors.Is(err, ErrProviderUnsupported) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return []ProviderSummary{providerSummary(filter, profile, entry)}, nil
	}
	entries, err := c.providers.List(ctx)
	if err != nil {
		return nil, err
	}
	profiles, err := c.catalog.Profiles(ctx, "")
	if err != nil {
		return nil, err
	}
	byID := make(map[string]provider.Provider, len(entries))
	for _, entry := range entries {
		byID[entry.ID()] = entry
		if _, known := profiles[entry.ID()]; !known {
			profiles[entry.ID()] = nil
		}
	}
	out := make([]ProviderSummary, 0, len(profiles))
	for _, id := range slices.Sorted(maps.Keys(profiles)) {
		out = append(out, providerSummary(id, profiles[id], byID[id]))
	}
	return out, nil
}

// Configuration survives the absence or failure of its selected adapter.
func (c *Coordinator) provider(ctx context.Context, id string) (provider.Provider, *ProviderProfile, error) {
	entry, found, err := c.providers.Get(ctx, id)
	if err != nil {
		return provider.Provider{}, nil, err
	}
	profiles, err := c.catalog.Profiles(ctx, id)
	if err != nil {
		return provider.Provider{}, nil, err
	}
	profile, known := profiles[id]
	if !found {
		if !known {
			return provider.Provider{}, nil, ErrProviderUnsupported
		}
		entry, err = provider.New(id)
	}
	return entry, profile, err
}

func (c *Coordinator) activeProvider(ctx context.Context, id string) (provider.Provider, ProviderProfile, error) {
	entry, profile, err := c.provider(ctx, id)
	if err != nil {
		return provider.Provider{}, ProviderProfile{}, err
	}
	if profile == nil {
		return provider.Provider{}, ProviderProfile{}, ErrModelDiscoveryFailed
	}
	return entry, *profile, nil
}

func (c *Coordinator) UpdateProvider(ctx context.Context, id, version string, patch provider.Patch, complete operation.Reply[ProviderSummary]) error {
	_, profile, err := c.provider(ctx, id)
	if err != nil {
		return err
	}
	if profile == nil && patch.RequiresProfile() {
		return ErrModelDiscoveryFailed
	}
	if patch.Empty() {
		return fmt.Errorf("%w: provider %q has no changes", ErrProviderUpdateRequired, id)
	}
	if err := complete(ctx, func(tx context.Context) (ProviderSummary, error) {
		previous, _, err := c.providers.Get(tx, id)
		if err != nil {
			return ProviderSummary{}, err
		}
		if version != providerSummary(id, profile, previous).Version {
			return ProviderSummary{}, ErrProviderChanged
		}
		if profile != nil {
			if err := c.catalog.CheckSource(tx, id, profile.Implementation.Source); err != nil {
				return ProviderSummary{}, err
			}
		}
		entry, err := c.providers.Update(tx, id, patch, func(entry provider.Provider) error {
			if profile == nil {
				return nil
			}
			return profile.validate(entry, patch)
		})
		if err != nil {
			return ProviderSummary{}, err
		}
		return providerSummary(id, profile, entry), nil
	}); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Models})
	return nil
}

// validate checks what patch has made of entry.
func (p ProviderProfile) validate(entry provider.Provider, patch provider.Patch) error {
	if !patch.APIKey.Empty() {
		if _, err := entry.KeyFor(p.Implementation); err != nil {
			return err
		}
	}
	endpoint, configured := entry.BaseURL()
	if configured && p.Endpoint.Example == "" && !p.Metadata.RequiresConfiguredEndpoint() {
		return flamemodel.ErrEndpointOverride
	}
	if p.Metadata.RequiresConfiguredEndpoint() && !configured && !patch.ClearsConnection() && (!patch.APIKey.Empty() || !patch.BaseURL.Empty()) {
		return fmt.Errorf("%w: provider %q", ErrProviderBaseURLRequired, entry.ID())
	}
	return p.Endpoint.ValidateOverride(endpoint.String())
}

// TestProvider tests the connection as patch would change it, and saves nothing.
func (c *Coordinator) TestProvider(ctx context.Context, id, version, model string, patch provider.Patch) (ProviderTestOutcome, error) {
	entry, profile, err := c.activeProvider(ctx, id)
	if err != nil {
		return "", err
	}
	if providerSummary(id, &profile, entry).Version != version {
		return "", ErrProviderChanged
	}
	switch {
	case !patch.Empty():
		// Answers can be tested before they are saved and the provider is turned on.
		patch.Enabled = new(true)
		if entry, err = entry.Apply(patch); err != nil {
			return "", err
		}
		if err := profile.validate(entry, patch); err != nil {
			return "", err
		}
	case !entry.Enabled():
		return ProviderTestNotConfigured, nil
	}
	if !profile.configurationSatisfied(entry) {
		return ProviderTestNotConfigured, nil
	}
	probeContext, cancelProbe := context.WithTimeout(ctx, c.probeTimeout)
	defer cancelProbe()
	probeErr := c.checkConnection(probeContext, profile, entry, model)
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
		case errors.Is(probeErr, ErrProviderCredentialsRejected):
			return ProviderTestInvalidCredentials, nil
		}
		return ProviderTestFailed, nil
	}
	return ProviderTestSucceeded, nil
}

func (c *Coordinator) checkConnection(ctx context.Context, profile ProviderProfile, entry provider.Provider, model string) error {
	if model != "" {
		if profile.Metadata.DiscoversModelsAtEndpoint() {
			ids, err := c.lister.ListModels(ctx, profile.Implementation.Source, entry)
			if err != nil {
				return err
			}
			if !slices.Contains(ids, model) {
				return flamemodel.ErrUnsupported
			}
		} else if !slices.ContainsFunc(profile.Models, func(m catalog.Model) bool { return m.ID == model }) {
			return flamemodel.ErrUnsupported
		}
	}
	return c.prober.Probe(ctx, profile.Implementation.Source, entry)
}

type Catalog struct {
	Models  []catalog.Model
	Enabled bool
}

func (c *Coordinator) ListModels(ctx context.Context, providerID string) (Catalog, error) {
	entry, profile, err := c.activeProvider(ctx, providerID)
	if err != nil {
		return Catalog{}, err
	}
	enabled := entry.Enabled()
	if !enabled || !profile.Metadata.DiscoversModelsAtEndpoint() {
		return Catalog{Models: profile.Models, Enabled: enabled}, nil
	}
	if !profile.configurationSatisfied(entry) {
		return Catalog{}, ErrProviderUnconfigured
	}
	ids, err := c.lister.ListModels(ctx, profile.Implementation.Source, entry)
	if contextErr := ctx.Err(); contextErr != nil {
		return Catalog{}, contextErr
	}
	if err != nil {
		return Catalog{}, fmt.Errorf("models: discover provider %q: %w", providerID, err)
	}
	known := make(map[string]catalog.Model, len(profile.Models))
	for _, model := range profile.Models {
		known[model.ID] = model
	}
	out := make([]catalog.Model, 0, len(ids))
	for _, id := range ids {
		model, ok := known[id]
		if !ok {
			model = catalog.Model{ID: id}
		}
		out = append(out, model)
	}
	return Catalog{Models: out, Enabled: enabled}, nil
}

func (c *Coordinator) configuredProvider(ctx context.Context, id string) (ProviderMetadata, provider.Provider, error) {
	entry, profile, err := c.activeProvider(ctx, id)
	if err != nil {
		return ProviderMetadata{}, provider.Provider{}, err
	}
	if !entry.Enabled() {
		return ProviderMetadata{}, provider.Provider{}, ErrProviderDisabled
	}
	if err := profile.missingConfiguration(entry); err != nil {
		return ProviderMetadata{}, provider.Provider{}, fmt.Errorf("%w: provider %q", err, id)
	}
	return profile.Metadata, entry, nil
}

func providerSummary(id string, profile *ProviderProfile, entry provider.Provider) ProviderSummary {
	endpoint, present := entry.BaseURL()
	credential, _ := entry.Credential()
	keySource, _ := credential.Source()
	summary := ProviderSummary{ID: id, Profile: profile, Enabled: entry.Enabled(), CredentialSource: keySource}
	if present {
		summary.BaseURL = new(endpoint.String())
	}
	var source extension.ContributionSource
	if profile != nil {
		source = profile.Implementation.Source
		summary.Configured = profile.configurationSatisfied(entry)
	}
	// Revision rotates on credential edits. Never fingerprint a secret into a public tag.
	summary.Version = identity.DigestStrings("provider", id, entry.Revision(), source.InstallationID, source.Release, source.Contribution, endpoint.String(), string(keySource)).String()
	return summary
}
