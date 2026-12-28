package delivery

import (
	"context"
	"errors"
	"strconv"

	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *handler) ListProviders(ctx context.Context, in protocol.ListProvidersRequest) (*protocol.Page[protocol.Provider], error) {
	providers, err := s.Models.ListProviders(ctx, in.Provider)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.Provider, 0, len(providers))
	for _, provider := range providers {
		if in.Enabled != nil && *in.Enabled != provider.Enabled {
			continue
		}
		out = append(out, presentProvider(provider))
	}
	enabled := ""
	if in.Enabled != nil {
		enabled = strconv.FormatBool(*in.Enabled)
	}
	return catalogPage(ctx, s, out, providersList, in.PageQuery, []string{in.Provider, enabled}, func(p protocol.Provider) string { return p.ID })
}

func (s *handler) commitProviderUpdate(ctx context.Context, in protocol.UpdateProviderRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(configured modelapp.ProviderSummary) ([]byte, error) {
		return encodeAtomicResult(outcome.method, new(presentProvider(configured)))
	})
	patch, err := s.connectionPatch(in.BaseURL, in.Credential)
	if err != nil {
		return err
	}
	patch.Enabled = in.Enabled
	return providerProblem(s.Models.UpdateProvider(ctx, in.Provider, in.Version, patch, reply))
}

func (s *handler) connectionPatch(address protocol.PatchValue[string], credential *protocol.SecretEdit) (provider.Patch, error) {
	var patch provider.Patch
	if credential != nil {
		switch credential.Op {
		case protocol.SecretSet:
			if credential.Value == nil {
				return provider.Patch{}, protocol.ErrSecretInvalid
			}
			key, err := provider.NewAPIKey(*credential.Value)
			if err != nil {
				return provider.Patch{}, protocol.ErrSecretInvalid
			}
			patch.APIKey = provider.Set(key)
		case protocol.SecretReference:
			if credential.SecretID == "" {
				return provider.Patch{}, protocol.ErrSecretInvalid
			}
			patch.APIKey = provider.Set(provider.ManagedKey(s.ManagedSecrets, credential.SecretID))
		case protocol.SecretClear:
			if credential.Value != nil {
				return provider.Patch{}, protocol.ErrSecretInvalid
			}
			patch.APIKey = provider.Clear[provider.APIKey]()
		default:
			return provider.Patch{}, protocol.ErrSecretInvalid
		}
	}
	if value, present := address.Get(); present {
		patch.BaseURL = provider.Clear[provider.BaseURL]()
		if value != nil {
			endpoint, err := provider.NewBaseURL(*value)
			if err != nil {
				return provider.Patch{}, protocol.ErrEndpointForbidden
			}
			patch.BaseURL = provider.Set(endpoint)
		}
	}
	return patch, nil
}

func providerProblem(err error) error {
	switch {
	case errors.Is(err, provider.ErrCredentialDestination):
		return protocol.ErrSecretInvalid
	case errors.Is(err, modelprovider.ErrEndpointRequired), errors.Is(err, flamemodel.ErrEndpointOverride):
		return protocol.ErrEndpointForbidden
	default:
		return mapModelError(err)
	}
}

var providerStates = wireVocabulary[modelapp.ProviderTestOutcome, protocol.ProbeState]{
	{modelapp.ProviderTestSucceeded, protocol.ProbeReachable},
	{modelapp.ProviderTestNotConfigured, protocol.ProbeNotConfigured},
	{modelapp.ProviderTestInvalidCredentials, protocol.ProbeInvalidCredentials},
	{modelapp.ProviderTestTimedOut, protocol.ProbeTimedOut},
	{modelapp.ProviderTestFailed, protocol.ProbeFailed},
}

func (s *handler) testProvider(ctx context.Context, in protocol.TestProviderRequest) (*protocol.Probe, error) {
	patch, err := s.connectionPatch(in.BaseURL, in.Credential)
	if err != nil {
		return nil, err
	}
	result, err := s.Models.TestProvider(ctx, in.Provider, in.Version, in.Model, patch)
	if err != nil {
		return nil, providerProblem(err)
	}
	return &protocol.Probe{State: providerStates.mustWire(result)}, nil
}
