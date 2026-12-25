package delivery

import (
	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func presentProvider(info modelapp.ProviderSummary) (protocol.Provider, error) {
	out := protocol.Provider{
		ID: info.ID, Name: info.ID, Version: info.Version, Enabled: info.Enabled,
		Configured: info.Configured, BaseURL: info.BaseURL, Credential: protocol.SecretState{Configured: info.HasKey},
	}
	if profile := info.Profile; profile != nil {
		contract, err := modelprovider.Contract()
		if err != nil {
			return protocol.Provider{}, err
		}
		source := profile.Implementation.Source
		meta := profile.Metadata
		out.Profile = &protocol.ProviderProfile{
			Source:             protocol.Source{InstallationID: source.InstallationID, Release: source.Release, ContributionID: source.Contribution, Contract: contract.Config().Reference, ContractDigest: contract.Identity().Digest().String()},
			CredentialRequired: meta.RequiresAPIKey(), EmbeddingCapable: meta.Embedding().Supported(), Endpoint: protocol.EndpointFixed,
		}
		if model, present := meta.Embedding().DefaultModel(); present {
			out.Profile.DefaultEmbeddingModel = &model
		}
		if profile.Endpoint.Example != "" {
			out.Profile.EndpointPolicy = &profile.Endpoint
			out.Profile.Endpoint = protocol.EndpointConfigurable
		}
		if meta.RequiresConfiguredEndpoint() {
			out.Profile.Endpoint = protocol.EndpointRequired
		}
	}
	if info.Source != "" {
		source, known := connectionSources.wire(info.Source)
		if !known {
			return protocol.Provider{}, runtimeProduced("an unknown connection source", nil)
		}
		out.ConnectionSource = source
	}
	return out, nil
}

var connectionSources = wireVocabulary[provider.ConnectionSource, protocol.ProviderConnectionSource]{
	{provider.ConnectionSaved, protocol.ProviderConnectionSaved},
	{provider.ConnectionManaged, protocol.ProviderConnectionManaged},
	{provider.ConnectionLaunch, protocol.ProviderConnectionLaunch},
}
