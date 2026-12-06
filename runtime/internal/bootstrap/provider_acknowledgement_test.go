package bootstrap

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestProviderConfigurationAndItsReceiptCommitTogether(t *testing.T) {
	const providerID = "openai-compatible"
	upstream := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	launchKey, err := provider.NewAPIKey("launch-provider-key")
	if err != nil {
		t.Fatal(err)
	}
	launchEndpoint, err := provider.NewBaseURL(upstream.URL + "/original")
	if err != nil {
		t.Fatal(err)
	}
	cfg.environmentCredential, err = provider.NewEnvironmentCredential(providerID, launchKey, launchEndpoint)
	if err != nil {
		t.Fatal(err)
	}
	host := poMCPOpen(t, cfg)
	activateModelProviders(host)
	update := func(path string) protocol.UpdateProviderRequest {
		return protocol.UpdateProviderRequest{Provider: providerID,
			BaseURL: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: new(upstream.URL + path)},
		}
	}
	connection := func() protocol.Provider {
		t.Helper()
		providers, err := host.api.ListProviders(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range providers.Data {
			if entry.ID == providerID {
				return entry
			}
		}
		t.Fatalf("provider %q is missing", providerID)
		return protocol.Provider{}
	}
	endpoint := func() string {
		t.Helper()
		entry := connection()
		if entry.BaseURL == nil {
			t.Fatalf("provider %q has no configured endpoint", providerID)
		}
		return *entry.BaseURL
	}
	host.must(delivery.ProvidersUpdate, update("/original"), "establish-provider-endpoint")
	clear := protocol.UpdateProviderRequest{Provider: providerID,
		BaseURL: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigClear},
	}
	if result := host.Endpoint().Invoke(t.Context(), delivery.ProvidersUpdate, clear, protocol.CallMetadata{IdempotencyKey: "clear-required-endpoint"}); !errors.Is(result.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("clear the required endpoint = %v, want invalid_params", result.Failure)
	}
	if actual := endpoint(); actual != upstream.URL+"/original" {
		t.Fatalf("provider endpoint after rejected edit = %q, want the original", actual)
	}
	const key = "replace-provider-endpoint"
	request := update("/replacement")
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	refused := host.Endpoint().Invoke(t.Context(), delivery.ProvidersUpdate, request, protocol.CallMetadata{IdempotencyKey: key})
	allowReceipt()
	if refused.Failure == nil {
		t.Fatal("replaced the endpoint despite a refused receipt")
	}
	if actual := endpoint(); actual != upstream.URL+"/original" {
		t.Fatalf("provider endpoint after a refused receipt = %q, want the original", actual)
	}
	host.must(delivery.ProvidersUpdate, request, key)
	host.must(delivery.ProvidersUpdate, update("/newer"), "change-provider-again")
	original := host.must(delivery.ProvidersUpdate, request, key).(*protocol.Provider)
	if current := endpoint(); original.BaseURL == nil || *original.BaseURL != upstream.URL+"/replacement" || current != upstream.URL+"/newer" {
		t.Fatalf("replay = %+v, standing provider endpoint = %q", original, current)
	}

	host.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Provider: providerID,
		APIKey: &protocol.ProviderConfigChange{Type: protocol.ProviderConfigSet, Value: new("stored-provider-key")},
	}, "save-provider-key")
	clear.APIKey = &protocol.ProviderConfigChange{Type: protocol.ProviderConfigClear}
	const resetKey = "remove-saved-provider-connection"
	allowReceipt = refuseCommandReceipt(t, cfg.stores.DataDirectory)
	refusedReset := host.Endpoint().Invoke(t.Context(), delivery.ProvidersUpdate, clear, protocol.CallMetadata{IdempotencyKey: resetKey})
	allowReceipt()
	beforeReset := connection()
	if refusedReset.Failure == nil || beforeReset.BaseURL == nil || *beforeReset.BaseURL != upstream.URL+"/newer" ||
		beforeReset.Credential == nil || beforeReset.Credential.Source != protocol.ProviderKeySourceStored {
		t.Fatalf("refused reset changed the connection: %+v, refusal = %v", beforeReset, refusedReset.Failure)
	}
	reset := host.must(delivery.ProvidersUpdate, clear, resetKey).(*protocol.Provider)
	for _, entry := range []protocol.Provider{*reset, connection()} {
		if entry.BaseURL != nil || entry.Credential != nil || entry.Configured {
			t.Fatalf("cleared connection retained a destination or key: %+v", entry)
		}
	}
	configured := host.must(delivery.ProvidersUpdate, update("/original"), "reconnect-to-original-endpoint").(*protocol.Provider)
	if !configured.Configured || configured.Credential == nil || configured.Credential.Source != protocol.ProviderKeySourceEnv {
		t.Fatalf("reconnecting to the launch endpoint lost its scoped key: %+v", configured)
	}
	replayed := host.must(delivery.ProvidersUpdate, clear, resetKey).(*protocol.Provider)
	if replayed.Configured || replayed.BaseURL != nil || replayed.Credential != nil || endpoint() != upstream.URL+"/original" {
		t.Fatalf("replaying the reset modified the new connection: %+v", replayed)
	}
}
