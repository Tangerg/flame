package bootstrap

import (
	"context"
	"errors"
	"iter"
	"slices"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
)

// scriptedProviders let one script answer for every model. They publish the
// models of a few real providers, without prices.
type scriptedProviders struct {
	model chat.Model
	// facts replace what is published about one model.
	facts *catalog.Model
}

func scriptedSource() plugin.ContributionSource {
	return plugin.ContributionSource{
		Installation: testsupport.Must(identity.ParseInstallation("5c21bdbe-6b3e-4bd8-9f39-9c8e4f1d2a10")),
		Release:      framevalue.Hash([]byte("scripted providers")), Contribution: "providers",
		Contract: modelprovider.Reference, ContractDigest: testsupport.Must(modelprovider.Contract()).Identity().Digest(),
	}
}

func (p scriptedProviders) profile(id string) models.ProviderProfile {
	published := catalog.Models(id)
	for index := range published {
		published[index].Pricing = nil
	}
	if p.facts != nil {
		published = append(slices.DeleteFunc(published, func(model catalog.Model) bool { return model.ID == p.facts.ID }), *p.facts)
	}
	profile := modelprovider.Profile{ID: id, Authentication: modelprovider.KeyOptional, ModelSource: modelprovider.EndpointModels, Models: published}
	if len(published) > 0 {
		profile.ModelSource, profile.DefaultModel = modelprovider.BundledModels, published[0].ID
	}
	return models.ProviderProfile{Profile: profile, Implementation: provider.Implementation{Source: scriptedSource()}}
}

func (p scriptedProviders) Offers(_ context.Context, filter string) (map[string]models.Offer, error) {
	offers := make(map[string]models.Offer)
	for _, id := range []string{"anthropic", "openai", "deepseek", "alibaba"} {
		if filter == "" || filter == id {
			offers[id] = models.Offered(p.profile(id))
		}
	}
	return offers, nil
}

func (scriptedProviders) CheckSource(_ context.Context, _ string, source plugin.ContributionSource) error {
	if source != scriptedSource() {
		return models.ErrProviderChanged
	}
	return nil
}

func (scriptedProviders) ListModels(context.Context, plugin.ContributionSource, modelprovider.Connection) ([]string, error) {
	return nil, errors.New("unexpected model discovery")
}

func (scriptedProviders) Verify(context.Context, plugin.ContributionSource, modelprovider.Connection) error {
	return errors.New("unexpected connection verification")
}

func (p scriptedProviders) ResolveChat(_ context.Context, selection flamemodel.Selection) (modeladapter.Chat, error) {
	streamer, streams := p.model.(chat.Streamer)
	if !streams {
		streamer = chat.StreamerFunc(func(ctx context.Context, request *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
			return testsupport.StreamResponse(p.model.Call(ctx, request))
		})
	}
	return modeladapter.NewChat(modeladapter.ChatConfig{Selection: selection, Provider: p.profile(selection.Provider()), Streamer: streamer})
}

func (scriptedProviders) Pending(context.Context, flamemodel.Selection) error { return nil }

func (scriptedProviders) ResolveEmbedding(context.Context, flamemodel.Selection) (modeladapter.Embedding, error) {
	return modeladapter.Embedding{}, errors.New("unexpected embedding")
}
