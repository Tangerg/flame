package delivery

import (
	"context"
	"errors"
	"strconv"
	"time"

	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ListProviders(ctx context.Context, in protocol.ListProvidersRequest) (*protocol.Page[protocol.Provider], error) {
	providers, err := s.models.ListProviders(ctx, in.Provider)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.Provider, 0, len(providers))
	for _, provider := range providers {
		if in.Enabled != nil && *in.Enabled != provider.Enabled {
			continue
		}
		wire, err := presentProvider(provider)
		if err != nil {
			return nil, err
		}
		out = append(out, wire)
	}
	enabled := ""
	if in.Enabled != nil {
		enabled = strconv.FormatBool(*in.Enabled)
	}
	return catalogPage(ctx, s, out, providersList, in.PageQuery, []string{in.Provider, enabled}, func(p protocol.Provider) string { return p.ID })
}

func (s *Handler) commitProviderUpdate(ctx context.Context, in protocol.UpdateProviderRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(configured modelapp.ProviderSummary) ([]byte, error) {
		out, err := presentProvider(configured)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(outcome.method, &out)
	})
	patch, err := s.connectionPatch(in.BaseURL, in.Credential)
	if err != nil {
		return err
	}
	patch.Enabled = in.Enabled
	return providerProblem(s.models.UpdateProvider(ctx, in.Provider, in.Version, patch, reply))
}

func (s *Handler) connectionPatch(address protocol.PatchValue[string], credential *protocol.SecretEdit) (provider.Patch, error) {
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
			patch.APIKey = provider.Set(provider.ManagedKey(s.managedSecrets, credential.SecretID))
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
	if errors.Is(err, provider.ErrCredentialDestination) {
		return protocol.ErrSecretInvalid
	}
	return mapModelError(err)
}

var providerStates = wireVocabulary[modelapp.ProviderTestOutcome, protocol.ProbeState]{
	{modelapp.ProviderTestSucceeded, protocol.ProbeReachable},
	{modelapp.ProviderTestNotConfigured, protocol.ProbeNotConfigured},
	{modelapp.ProviderTestInvalidCredentials, protocol.ProbeInvalidCredentials},
	{modelapp.ProviderTestTimedOut, protocol.ProbeTimedOut},
	{modelapp.ProviderTestFailed, protocol.ProbeFailed},
}

func (s *Handler) testProvider(ctx context.Context, in protocol.TestProviderRequest) (*protocol.Probe, error) {
	patch, err := s.connectionPatch(in.BaseURL, in.Credential)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	result, err := s.models.TestProvider(ctx, in.Provider, in.Version, in.Model, patch)
	if err != nil {
		return nil, providerProblem(err)
	}
	state, ok := providerStates.wire(result)
	if !ok {
		return nil, protocol.ErrInternal
	}
	return newProbe(protocol.Ref{Type: "provider", ID: in.Provider}, state, start), nil
}

func newProbe(target protocol.Ref, state protocol.ProbeState, start time.Time) *protocol.Probe {
	end := time.Now()
	return &protocol.Probe{Target: target, State: state, CheckedAt: end.UTC(), LatencyMS: new(end.Sub(start).Milliseconds()), Capabilities: []string{}}
}
