package delivery

import (
	"context"
	"errors"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (h *handler) ListProviders(ctx context.Context, in protocol.ListProvidersRequest) (*protocol.Page[protocol.Provider], error) {
	providers, err := h.Models.ListProviders(ctx, in.Provider)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.Provider, 0, len(providers))
	for _, configured := range providers {
		if in.Enabled != nil && *in.Enabled != configured.Enabled {
			continue
		}
		out = append(out, presentProvider(configured))
	}
	enabled := ""
	if in.Enabled != nil {
		enabled = strconv.FormatBool(*in.Enabled)
	}
	return catalogPage(ctx, h, out, providersList, in.PageQuery, []string{in.Provider, enabled}, func(p protocol.Provider) string { return p.ID })
}

func (h *handler) commitProviderUpdate(ctx context.Context, in protocol.UpdateProviderRequest, outcome atomicOutcome) error {
	reply := atomicReply(outcome.complete, func(configured models.ProviderSummary) ([]byte, error) {
		return encodeAtomicResult(outcome.method, new(presentProvider(configured)))
	})
	patch, err := h.connectionPatch(in.BaseURL, in.Credential)
	if err != nil {
		return err
	}
	patch.Enabled = in.Enabled
	return wireModelProviderError(h.Models.UpdateProvider(ctx, in.Provider, in.Version, patch, reply))
}

func (h *handler) connectionPatch(address protocol.PatchValue[string], credential *protocol.SecretEdit) (provider.Patch, error) {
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
			patch.APIKey = provider.Set(provider.ManagedKey(h.ManagedSecrets, credential.SecretID))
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

func wireModelProviderError(err error) error {
	switch {
	case errors.Is(err, provider.ErrCredentialDestination):
		return protocol.ErrSecretInvalid
	case errors.Is(err, modelprovider.ErrEndpointRequired), errors.Is(err, flamemodel.ErrEndpointOverride):
		return protocol.ErrEndpointForbidden
	default:
		return wireModelError(err)
	}
}

var providerStates = wireVocabulary[models.ProviderTestOutcome, protocol.ProbeState]{
	{models.ProviderTestSucceeded, protocol.ProbeReachable},
	{models.ProviderTestNotConfigured, protocol.ProbeNotConfigured},
	{models.ProviderTestUnsupported, protocol.ProbeUnsupported},
	{models.ProviderTestNotEntitled, protocol.ProbeNotEntitled},
	{models.ProviderTestQuotaExhausted, protocol.ProbeQuotaExhausted},
	{models.ProviderTestInvalidCredentials, protocol.ProbeInvalidCredentials},
	{models.ProviderTestTimedOut, protocol.ProbeTimedOut},
	{models.ProviderTestFailed, protocol.ProbeFailed},
}

func (h *handler) testProvider(ctx context.Context, in protocol.TestProviderRequest) (*protocol.Probe, error) {
	patch, err := h.connectionPatch(in.BaseURL, in.Credential)
	if err != nil {
		return nil, err
	}
	result, err := h.Models.TestProvider(ctx, in.Provider, in.Version, in.Model, patch)
	if err != nil {
		return nil, wireModelProviderError(err)
	}
	return &protocol.Probe{State: providerStates.mustWire(result)}, nil
}
