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
	cfg.connections = map[string]provider.Connection{providerID: provider.NewConnection(launchEndpoint, launchKey)}
	host := poMCPOpen(t, cfg)
	activateModelProviders(host)
	update := func(path string) protocol.UpdateProviderRequest {
		return protocol.UpdateProviderRequest{Version: providerConfig(host, providerID).Version, Provider: providerID,
			BaseURL: protocol.Set(upstream.URL + path),
		}
	}
	connection := func() protocol.Provider { return providerConfig(host, providerID) }
	endpoint := func() string {
		t.Helper()
		entry := connection()
		if entry.BaseURL == nil {
			t.Fatalf("provider %q has no configured endpoint", providerID)
		}
		return *entry.BaseURL
	}
	requireLaunched := func(entry protocol.Provider) {
		t.Helper()
		if entry.BaseURL == nil || *entry.BaseURL != upstream.URL+"/original" || !entry.Credential.Configured || !entry.Configured || entry.ConnectionSource != protocol.ProviderConnectionLaunch {
			t.Fatalf("connection = %+v, want the one of the launch", entry)
		}
	}
	const key = "replace-provider-endpoint"
	request := update("/replacement")
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	refused := host.Endpoint().Invoke(t.Context(), delivery.ProvidersUpdate, request, protocol.CommandOptions{IdempotencyKey: key})
	allowReceipt()
	if refused.Failure == nil {
		t.Fatal("replaced the endpoint despite a refused receipt")
	}
	requireLaunched(connection())
	host.must(delivery.ProvidersUpdate, request, key)
	host.must(delivery.ProvidersUpdate, update("/newer"), fixtureCommandKey("change-provider-again"))
	original := host.must(delivery.ProvidersUpdate, request, key).(*protocol.Provider)
	if current := endpoint(); original.BaseURL == nil || *original.BaseURL != upstream.URL+"/replacement" || current != upstream.URL+"/newer" {
		t.Fatalf("replay = %+v, standing provider endpoint = %q", original, current)
	}

	host.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(host, providerID).Version, Provider: providerID,
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("stored-provider-key")},
	}, fixtureCommandKey("save-provider-key"))
	if result := host.Endpoint().Invoke(t.Context(), delivery.ProvidersUpdate, request, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("stale-provider-edit")}); !errors.Is(result.Failure, protocol.ErrSourceChanged) {
		t.Fatalf("stale edit = %v, want source_changed", result.Failure)
	}
	if result := host.Endpoint().Invoke(t.Context(), delivery.ProvidersUpdate, update("/different"), protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("forward-previous-key")}); !errors.Is(result.Failure, protocol.ErrSecretInvalid) {
		t.Fatalf("forward saved key = %v, want secret_invalid", result.Failure)
	}
	if endpoint() != upstream.URL+"/newer" {
		t.Fatal("rejected edit changed the destination")
	}
	disabled := host.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Provider: providerID, Version: connection().Version, Enabled: new(false)}, fixtureCommandKey("disable-provider")).(*protocol.Provider)
	if disabled.Enabled || !disabled.Credential.Configured || !disabled.Configured {
		t.Fatalf("disabled provider lost its configuration: %+v", disabled)
	}
	if probe, err := host.api.command[*protocol.Probe](t.Context(), "providers.test", protocol.TestProviderRequest{Provider: providerID, Version: disabled.Version}); err != nil || probe.State != protocol.ProbeNotConfigured {
		t.Fatalf("probe disabled provider: %+v, %v", probe, err)
	}
	host.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Provider: providerID, Version: disabled.Version, Enabled: new(true)}, fixtureCommandKey("enable-provider"))
	reset := protocol.UpdateProviderRequest{Provider: providerID, Version: connection().Version,
		BaseURL: protocol.Clear[string](), Credential: &protocol.SecretEdit{Op: protocol.SecretClear},
	}
	const resetKey = "remove-saved-provider-connection"
	allowReceipt = refuseCommandReceipt(t, cfg.stores.DataDirectory)
	refusedReset := host.Endpoint().Invoke(t.Context(), delivery.ProvidersUpdate, reset, protocol.CommandOptions{IdempotencyKey: resetKey})
	allowReceipt()
	beforeReset := connection()
	if refusedReset.Failure == nil || beforeReset.BaseURL == nil || *beforeReset.BaseURL != upstream.URL+"/newer" ||
		!beforeReset.Credential.Configured || beforeReset.ConnectionSource != protocol.ProviderConnectionSaved {
		t.Fatalf("refused reset changed the connection: %+v, refusal = %v", beforeReset, refusedReset.Failure)
	}
	requireLaunched(*host.must(delivery.ProvidersUpdate, reset, resetKey).(*protocol.Provider))
	requireLaunched(connection())
	host.must(delivery.ProvidersUpdate, update("/again"), fixtureCommandKey("save-another-connection"))
	requireLaunched(*host.must(delivery.ProvidersUpdate, reset, resetKey).(*protocol.Provider))
	if endpoint() != upstream.URL+"/again" {
		t.Fatal("replaying the reset removed the newer connection")
	}
}

func providerConfig(r *poMCPRuntime, id string) protocol.Provider {
	r.t.Helper()
	page, err := r.api.query[*protocol.Page[protocol.Provider]](r.t.Context(), "providers.list", protocol.ListProvidersRequest{Provider: id})
	if err != nil {
		r.t.Fatal(err)
	}
	if len(page.Data) != 1 || page.Data[0].ID != id {
		r.t.Fatalf("expected exactly one provider %q, got %+v", id, page)
	}
	return page.Data[0]
}
