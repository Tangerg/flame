package delivery

import (
	"fmt"

	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func presentProvider(info modelapp.ProviderSummary) (protocol.Provider, error) {
	contract, err := modelprovider.Contract()
	if err != nil {
		return protocol.Provider{}, err
	}
	source := info.Source
	out := protocol.Provider{
		ID: info.ID, Name: info.ID, Version: info.Version, Enabled: info.Enabled,
		Source:     protocol.Source{InstallationID: source.InstallationID, Release: source.Release, ContributionID: source.Contribution, Contract: contract.Config().Reference, ContractDigest: contract.Identity().Digest().String()},
		Configured: info.Configured, BaseURL: info.BaseURL, CredentialRequired: info.RequiresAPIKey,
		EmbeddingCapable: info.EmbeddingCapable, DefaultEmbeddingModel: info.DefaultEmbeddingModel,
		Endpoint: protocol.EndpointFixed,
	}
	if info.Endpoint.Example != "" {
		out.EndpointPolicy = &info.Endpoint
		out.Endpoint = protocol.EndpointConfigurable
	}
	if info.RequiresBaseURL {
		out.Endpoint = protocol.EndpointRequired
	}
	if info.CredentialSource != "" {
		out.CredentialSource, err = presentProviderKeySource(info.CredentialSource)
		if err != nil {
			return protocol.Provider{}, err
		}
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
