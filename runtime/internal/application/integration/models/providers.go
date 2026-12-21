package models

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	"github.com/Tangerg/scope/models/catalog"
	"go.opentelemetry.io/otel/trace"
)

type ProviderSummary struct {
	Version               string
	Source                extension.ContributionSource
	Enabled               bool
	ID                    string
	BaseURL               *string
	CredentialSource      provider.KeySource
	Configured            bool
	RequiresAPIKey        bool
	Endpoint              flamemodel.EndpointPolicy
	RequiresBaseURL       bool
	EmbeddingCapable      bool
	DefaultEmbeddingModel *string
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

func (c *Coordinator) ListProviders(ctx context.Context) ([]ProviderSummary, error) {
	entries, err := c.providers.List(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]provider.Provider, len(entries))
	for _, entry := range entries {
		byID[entry.ID()] = entry
	}
	metadata, err := c.catalog.Profiles(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(metadata, func(first, second ProviderProfile) int { return cmp.Compare(first.Metadata.ID(), second.Metadata.ID()) })
	out := make([]ProviderSummary, 0, len(metadata))
	for _, meta := range metadata {
		out = append(out, providerSummary(meta, byID[meta.Metadata.ID()]))
	}
	return out, nil
}

func (c *Coordinator) UpdateProvider(ctx context.Context, id, version string, patch provider.Patch, complete operation.Reply[ProviderSummary]) error {
	profile, err := c.catalog.Profile(ctx, id)
	if err != nil {
		return err
	}
	if patch.Empty() {
		return fmt.Errorf("%w: provider %q has no changes", ErrProviderUpdateRequired, id)
	}
	if err := complete(ctx, func(tx context.Context) (ProviderSummary, error) {
		previous, _, err := c.providers.Get(tx, id)
		if err != nil {
			return ProviderSummary{}, err
		}
		if version != providerSummary(profile, previous).Version {
			return ProviderSummary{}, ErrProviderChanged
		}
		entry, err := c.providers.Update(tx, id, patch, func(entry provider.Provider) error {
			if !patch.APIKey.Empty() {
				if _, err := entry.KeyFor(profile.Source); err != nil {
					return err
				}
			}
			return profile.validateEndpoint(entry, patch)
		})
		if err != nil {
			return ProviderSummary{}, err
		}
		return providerSummary(profile, entry), nil
	}); err != nil {
		return err
	}
	c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Models})
	return nil
}

func (p ProviderProfile) validateEndpoint(entry provider.Provider, patch provider.Patch) error {
	endpoint, configured := entry.BaseURL()
	if configured && p.Endpoint.Example == "" && !p.Metadata.RequiresConfiguredEndpoint() {
		return flamemodel.ErrEndpointOverride
	}
	if p.Metadata.RequiresConfiguredEndpoint() && !configured && !patch.ClearsConnection() && (!patch.APIKey.Empty() || !patch.BaseURL.Empty()) {
		return fmt.Errorf("%w: provider %q", ErrProviderBaseURLRequired, entry.ID())
	}
	return p.Endpoint.ValidateOverride(endpoint.String())
}

func (c *Coordinator) TestProvider(ctx context.Context, id, version, model string) (ProviderTestOutcome, error) {
	profile, err := c.catalog.Profile(ctx, id)
	if err != nil {
		return "", err
	}
	entry, err := c.entry(ctx, id)
	if err != nil {
		return "", err
	}
	if providerSummary(profile, entry).Version != version {
		return "", ErrProviderChanged
	}
	if !entry.Enabled() || !profile.configurationSatisfied(entry) {
		return ProviderTestNotConfigured, nil
	}
	probeContext, cancelProbe := context.WithTimeout(ctx, c.probeTimeout)
	defer cancelProbe()
	probeErr := c.checkConnection(probeContext, profile, entry, model)
	c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Models})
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
			ids, err := c.lister.ListModels(ctx, profile.Source, entry)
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
	return c.prober.Probe(ctx, profile.Source, entry)
}

type Catalog struct {
	Models  []catalog.Model
	Enabled bool
}

func (c *Coordinator) ListModels(ctx context.Context, providerID string) (Catalog, error) {
	profile, err := c.catalog.Profile(ctx, providerID)
	if err != nil {
		return Catalog{}, err
	}
	entry, err := c.entry(ctx, providerID)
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
	ids, err := c.lister.ListModels(ctx, profile.Source, entry)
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

func (c *Coordinator) entry(ctx context.Context, id string) (provider.Provider, error) {
	entry, ok, err := c.providers.Get(ctx, id)
	if err != nil || ok {
		return entry, err
	}
	return provider.New(id)
}

func (c *Coordinator) configuredProvider(ctx context.Context, id string) (ProviderMetadata, provider.Provider, error) {
	profile, err := c.catalog.Profile(ctx, id)
	if err != nil {
		return ProviderMetadata{}, provider.Provider{}, err
	}
	entry, err := c.entry(ctx, id)
	if err != nil {
		return ProviderMetadata{}, provider.Provider{}, err
	}
	if !entry.Enabled() {
		return ProviderMetadata{}, provider.Provider{}, ErrProviderDisabled
	}
	if !profile.configurationSatisfied(entry) {
		return ProviderMetadata{}, provider.Provider{}, fmt.Errorf("%w: provider %q", ErrProviderUnconfigured, id)
	}
	return profile.Metadata, entry, nil
}

func providerSummary(profile ProviderProfile, entry provider.Provider) ProviderSummary {
	meta := profile.Metadata
	var baseURL *string
	if configuredBaseURL, present := entry.BaseURL(); present {
		value := configuredBaseURL.String()
		baseURL = &value
	}
	credential, _ := entry.Credential()
	keySource, _ := credential.Source()
	source := profile.Source
	endpoint, _ := entry.BaseURL()
	// Rotate the revision on every write, including a credential-only edit. Never fingerprint a secret into a public tag.
	version := sha256.Sum256(fmt.Appendf(nil, "%q", []string{meta.ID(), entry.Revision(), source.InstallationID, source.Release, source.Contribution, endpoint.String(), string(keySource)}))
	var defaultEmbeddingModel *string
	if value, present := meta.Embedding().DefaultModel(); present {
		defaultEmbeddingModel = &value
	}
	return ProviderSummary{
		ID:               meta.ID(),
		BaseURL:          baseURL,
		CredentialSource: keySource,
		Version:          fmt.Sprintf("%x", version), Source: source, Enabled: entry.Enabled(),
		Configured:            profile.configurationSatisfied(entry),
		RequiresAPIKey:        meta.RequiresAPIKey(),
		Endpoint:              profile.Endpoint,
		RequiresBaseURL:       meta.RequiresConfiguredEndpoint(),
		EmbeddingCapable:      meta.Embedding().Supported(),
		DefaultEmbeddingModel: defaultEmbeddingModel,
	}
}
