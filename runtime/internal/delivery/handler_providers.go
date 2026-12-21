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
	providers, err := s.models.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.Provider, 0, len(providers))
	for _, provider := range providers {
		if in.Provider != "" && provider.ID != in.Provider || in.Enabled != nil && *in.Enabled != provider.Enabled {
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
	patch := provider.Patch{Enabled: in.Enabled}
	if change := in.Credential; change != nil {
		switch change.Op {
		case protocol.SecretSet:
			if change.Value == nil {
				return protocol.ErrSecretInvalid
			}
			key, err := provider.NewAPIKey(*change.Value)
			if err != nil {
				return protocol.ErrSecretInvalid
			}
			patch.APIKey = provider.Set(key)
		case protocol.SecretReference:
			if change.SecretID == "" {
				return protocol.ErrSecretInvalid
			}
			patch.APIKey = provider.Set(provider.ManagedKey(s.managedSecrets, change.SecretID))
		case protocol.SecretClear:
			if change.Value != nil {
				return protocol.ErrSecretInvalid
			}
			patch.APIKey = provider.Clear[provider.APIKey]()
		default:
			return protocol.ErrSecretInvalid
		}
	}
	if value, present := in.BaseURL.Get(); present {
		patch.BaseURL = provider.Clear[provider.BaseURL]()
		if value != nil {
			endpoint, err := provider.NewBaseURL(*value)
			if err != nil {
				return protocol.ErrEndpointForbidden
			}
			patch.BaseURL = provider.Set(endpoint)
		}
	}
	err := s.models.UpdateProvider(ctx, in.Provider, in.Version, patch, reply)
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

	start := time.Now()
	result, err := s.models.TestProvider(ctx, in.Provider, in.Version, in.Model)
	if err != nil {
		return nil, mapModelError(err)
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
