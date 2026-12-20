package runtimebinding

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestModelPickerListsConfiguredProvidersAndKeepsHealthyCatalogs(t *testing.T) {
	configureIntegrationRuntime(t)
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(unavailable.Close)
	t.Setenv("FLAME_BASEURL", unavailable.URL)
	connection := openIntegrationRuntime(t, t.TempDir())
	available, err := connection.ListModels(t.Context())
	if err != nil || len(available) == 0 {
		t.Fatalf("configured model catalog = %d models, %v", len(available), err)
	}
	for _, model := range available {
		if model.Provider != "anthropic" {
			t.Fatalf("picker advertised unconfigured provider %q", model.Provider)
		}
	}
	provider, err := connection.Provider(t.Context(), "openai-compatible")
	if err != nil {
		t.Fatal(err)
	}
	_, err = connection.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{
		Provider: provider.ID, Version: provider.Version, BaseURL: protocol.Set(unavailable.URL + "/v1"),
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
	})
	if err != nil {
		t.Fatal(err)
	}
	partial, err := connection.ListModels(t.Context())
	if !errors.Is(err, protocol.ErrCatalogUnavailable) || len(partial) != len(available) {
		t.Fatalf("provider failure hid the working catalog: %d models, %v", len(partial), err)
	}
}
