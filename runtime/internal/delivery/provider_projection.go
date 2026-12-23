package delivery

import (
	"fmt"

	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func presentProvider(info modelapp.ProviderSummary) (protocol.Provider, error) {
	out := protocol.Provider{
		ID: info.ID, Name: info.ID, Version: info.Version, Enabled: info.Enabled,
		Configured: info.Configured, BaseURL: info.BaseURL,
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
	if info.CredentialSource != "" {
		source, err := presentProviderKeySource(info.CredentialSource)
		if err != nil {
			return protocol.Provider{}, err
		}
		out.CredentialSource = source
		out.Credential.Configured = true
	}
	return out, nil
}

func presentProviderKeySource(source provider.KeySource) (protocol.ProviderKeySource, error) {
	switch source {
	case provider.KeyStored:
		return protocol.ProviderKeySourceStored, nil
	case provider.KeyManaged:
		return protocol.ProviderKeySourceManaged, nil
	case provider.KeyEnvironment:
		return protocol.ProviderKeySourceEnv, nil
	default:
		return "", fmt.Errorf("providers: unsupported key source %q", source)
	}
}
