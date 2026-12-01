package runtimebinding

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/models"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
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
	_, err = connection.UpdateProvider(t.Context(), models.UpdateProvider{
		Provider: "openai-compatible",
		BaseURL:  &models.ValueChange{Kind: protocol.ProviderConfigSet, Value: unavailable.URL + "/v1"},
		APIKey:   &models.ValueChange{Kind: protocol.ProviderConfigSet, Value: "test-key"},
	})
	if err != nil {
		t.Fatal(err)
	}
	partial, err := connection.ListModels(t.Context())
	if !errors.Is(err, protocol.ErrProviderError) || len(partial) != len(available) {
		t.Fatalf("provider failure hid the working catalog: %d models, %v", len(partial), err)
	}
}
