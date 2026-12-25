package model

import (
	"context"
	"errors"
	"fmt"
	"slices"

	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/extension"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/models/catalog"
	"github.com/samber/lo"
)

type BoundProfile struct {
	modelprovider.Profile
	Implementation provider.Implementation
}

// Profile lookups return validated catalog data for exactly the selected roles.
type ProviderCapabilities interface {
	Profiles(context.Context, string) (map[string]*BoundProfile, error)
	CheckSource(context.Context, string, extension.ContributionSource) error
	Profile(context.Context, string) (BoundProfile, error)
	RemoteModels(context.Context, extension.ContributionSource, provider.Provider) ([]string, error)
	Verify(context.Context, extension.ContributionSource, provider.Provider) error
}

type Capabilities struct {
	adapters  ProviderCapabilities
	providers credentialLookup
}

func NewCapabilities(adapters ProviderCapabilities, providers credentialLookup) (*Capabilities, error) {
	if lo.IsNil(adapters) || lo.IsNil(providers) {
		return nil, errors.New("model: installed provider adapters are required")
	}
	return &Capabilities{adapters: adapters, providers: providers}, nil
}

func (c *Capabilities) Profiles(ctx context.Context, filter string) (map[string]*modelapp.ProviderProfile, error) {
	profiles, err := c.adapters.Profiles(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := make(map[string]*modelapp.ProviderProfile, len(profiles))
	for id, profile := range profiles {
		if profile == nil {
			result[id] = nil
			continue
		}
		converted, err := projectProviderProfile(*profile)
		if err != nil {
			return nil, err
		}
		result[id] = &converted
	}
	return result, nil
}

func (c *Capabilities) CheckSource(ctx context.Context, id string, source extension.ContributionSource) error {
	return c.adapters.CheckSource(ctx, id, source)
}

func projectProviderProfile(profile BoundProfile) (modelapp.ProviderProfile, error) {
	meta, err := providerMetadata(profile.Profile)
	if err != nil {
		return modelapp.ProviderProfile{}, err
	}
	return modelapp.ProviderProfile{Implementation: profile.Implementation, Metadata: meta, Models: profile.Models, Endpoint: profile.Endpoint}, nil
}

func (c *Capabilities) AdmitSelection(ctx context.Context, selection flamemodel.Selection) error {
	if err := selection.ValidateExact(); err != nil {
		return err
	}
	profile, err := c.adapters.Profile(ctx, selection.Provider())
	if err != nil {
		if errors.Is(err, modelapp.ErrProviderUnsupported) || errors.Is(err, plugin.ErrUnavailable) {
			return fmt.Errorf("%w: %w", flamemodel.ErrUnsupported, err)
		}
		return err
	}
	entry, ok, err := c.providers.Get(ctx, selection.Provider())
	if err != nil {
		return err
	}
	if ok && !entry.Enabled() {
		return fmt.Errorf("%w: %w", flamemodel.ErrUnsupported, modelapp.ErrProviderDisabled)
	}
	var metadata *catalog.Model
	for i := range profile.Models {
		if profile.Models[i].ID == selection.Model() {
			metadata = &profile.Models[i]
			break
		}
	}
	_, err = newCatalogAdmission(selection, metadata)
	return err
}

func (c *Capabilities) Probe(ctx context.Context, source extension.ContributionSource, entry provider.Provider) error {
	return providerConnectionError(c.adapters.Verify(ctx, source, entry))
}

// A model-specific probe may fail during catalog discovery, before Verify.
func providerConnectionError(err error) error {
	if refusal, ok := frame.RefusalOf(err); ok {
		switch modelprovider.FailureKind(refusal.Code) {
		case modelprovider.InvalidCredentials:
			return errors.Join(modelapp.ErrProviderCredentialsRejected, err)
		case modelprovider.Timeout:
			return errors.Join(context.DeadlineExceeded, err)
		case modelprovider.Internal, modelprovider.Canceled, modelprovider.InsufficientBalance, modelprovider.RateLimited, modelprovider.ProviderRejected, modelprovider.ProviderUnavailable:
		}
	}
	return err
}

func (c *Capabilities) ListModels(ctx context.Context, source extension.ContributionSource, entry provider.Provider) ([]string, error) {
	ids, err := c.adapters.RemoteModels(ctx, source, entry)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", modelapp.ErrModelDiscoveryFailed, providerConnectionError(err))
	}
	for _, id := range ids {
		if _, err := flamemodel.NewModelIdentity(id); err != nil {
			return nil, fmt.Errorf("%w: %w", modelapp.ErrModelDiscoveryFailed, err)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func providerMetadata(value modelprovider.Profile) (modelapp.ProviderMetadata, error) {
	authentication := modelapp.ProviderAPIKeyRequired
	if value.Authentication == modelprovider.KeyOptional {
		authentication = modelapp.ProviderAPIKeyOptional
	}
	endpoint := modelapp.ProviderEndpointOptional
	if value.EndpointRequired {
		endpoint = modelapp.ProviderEndpointRequired
	}
	source := modelapp.ProviderModelsBundled
	if value.ModelSource == modelprovider.EndpointModels {
		source = modelapp.ProviderModelsEndpoint
	}
	embedding := modelapp.NoEmbeddingCapability()
	if value.Embedding != nil {
		if value.Embedding.DefaultModel != "" {
			var err error
			embedding, err = modelapp.EmbeddingCapabilityWithDefault(value.Embedding.DefaultModel)
			if err != nil {
				return modelapp.ProviderMetadata{}, err
			}
		} else {
			embedding = modelapp.EmbeddingCapabilityWithoutDefault()
		}
	}
	return modelapp.NewProviderMetadata(value.ID, authentication, endpoint, source, embedding)
}
