package delivery

import (
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func presentProvider(info models.ProviderSummary) protocol.Provider {
	out := protocol.Provider{
		ID: info.ID, Name: info.ID, Version: info.Version, Enabled: info.Enabled,
		Configured: info.Configured, BaseURL: info.BaseURL, Credential: protocol.SecretState{Configured: info.HasKey},
	}
	if profile := info.Profile; profile != nil {
		out.Profile = &protocol.ProviderProfile{
			Source: presentBindingSource(profile.Implementation.Source), Endpoint: protocol.EndpointFixed,
			InteractiveOnly:    profile.InteractiveOnly,
			CredentialRequired: profile.Authentication == modelprovider.KeyRequired, EmbeddingCapable: profile.Embedding != nil,
		}
		if profile.Embedding != nil && profile.Embedding.DefaultModel != "" {
			out.Profile.DefaultEmbeddingModel = new(profile.Embedding.DefaultModel)
		}
		if profile.Endpoint.FixedURL != "" {
			out.Profile.EndpointPolicy = new(profile.Endpoint)
		}
		if profile.Endpoint.Example != "" {
			out.Profile.EndpointPolicy = new(profile.Endpoint)
			out.Profile.Endpoint = protocol.EndpointConfigurable
		}
		if profile.EndpointRequired {
			out.Profile.Endpoint = protocol.EndpointRequired
		}
	}
	if info.Source != "" {
		out.ConnectionSource = connectionSources.mustWire(info.Source)
	}
	return out
}

var connectionSources = wireVocabulary[provider.ConnectionSource, protocol.ProviderConnectionSource]{
	{provider.ConnectionSaved, protocol.ProviderConnectionSaved},
	{provider.ConnectionManaged, protocol.ProviderConnectionManaged},
	{provider.ConnectionLaunch, protocol.ProviderConnectionLaunch},
}
