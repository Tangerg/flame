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
	Source extension.ContributionSource
}

// Profile lookups return validated catalog data for exactly the selected roles.
type ProviderCapabilities interface {
	Profiles(context.Context) ([]BoundProfile, error)
	Profile(context.Context, string) (BoundProfile, error)
	RemoteModels(context.Context, extension.ContributionSource, modelprovider.Connection) ([]string, error)
	Verify(context.Context, extension.ContributionSource, modelprovider.Connection) error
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

func (c *Capabilities) Profiles(ctx context.Context) ([]modelapp.ProviderProfile, error) {
	profiles, err := c.adapters.Profiles(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]modelapp.ProviderProfile, 0, len(profiles))
	for _, profile := range profiles {
		converted, err := projectProviderProfile(profile)
		if err != nil {
			return nil, err
		}
		result = append(result, converted)
	}
	return result, nil
}

func (c *Capabilities) Profile(ctx context.Context, id string) (modelapp.ProviderProfile, error) {
	profile, err := c.adapters.Profile(ctx, id)
	if err != nil {
		return modelapp.ProviderProfile{}, err
	}
	return projectProviderProfile(profile)
}

func projectProviderProfile(profile BoundProfile) (modelapp.ProviderProfile, error) {
	meta, err := providerMetadata(profile.Profile)
	if err != nil {
		return modelapp.ProviderProfile{}, err
	}
	return modelapp.ProviderProfile{Source: profile.Source, Metadata: meta, Models: profile.Models, Endpoint: profile.Endpoint}, nil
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

	connection, err := connectionFromProvider(entry.ID(), entry)
	if err != nil {
		return err
	}
	if err := c.adapters.Verify(ctx, source, connection); err != nil {
		if refusal, ok := frame.RefusalOf(err); ok {
			switch modelprovider.FailureKind(refusal.Code) {
			case modelprovider.InvalidCredentials:
				return errors.Join(modelapp.ErrProviderCredentialsRejected, err)
			case modelprovider.Timeout:
				return errors.Join(context.DeadlineExceeded, err)
			case modelprovider.Internal, modelprovider.Canceled, modelprovider.RateLimited, modelprovider.ProviderRejected, modelprovider.ProviderUnavailable:
			}
		}
		return err
	}
	return nil
}

func (c *Capabilities) ListModels(ctx context.Context, source extension.ContributionSource, entry provider.Provider) ([]string, error) {
	connection, err := connectionFromProvider(entry.ID(), entry)
	if err != nil {
		return nil, err
	}
	ids, err := c.adapters.RemoteModels(ctx, source, connection)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", modelapp.ErrModelDiscoveryFailed, err)
	}
	for _, id := range ids {
		if _, err := flamemodel.NewModelIdentity(id); err != nil {
			return nil, err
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
