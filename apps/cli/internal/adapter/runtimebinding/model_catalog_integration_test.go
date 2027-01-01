package runtimebinding

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestModelPickerFollowsAnEmptyPageWhenModelsLeaveTheCatalog(t *testing.T) {
	const size = pagination.MaximumPageSize
	var rows, want []string
	for i := range 2*size + 1 {
		id := fmt.Sprintf("model-%04d", i)
		rows = append(rows, fmt.Sprintf(`{"object":"model","id":%q}`, id))
		if i < size || i == 2*size {
			want = append(want, id)
		}
	}
	var reads atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		models := rows
		if reads.Add(1) > 1 {
			models = slices.Concat(rows[:size], rows[2*size:])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"object":"list","data":[%s]}`, strings.Join(models, ","))
	}))
	t.Cleanup(provider.Close)
	t.Setenv("FLAME_PROVIDER", "openai-compatible")
	t.Setenv("FLAME_APIKEY", "test-key")
	t.Setenv("FLAME_MODEL", want[0])
	t.Setenv("FLAME_BASEURL", provider.URL+"/v1")
	connection := openIntegrationRuntime(t, t.TempDir())
	catalog, err := connection.ListModels(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, model := range catalog.Models {
		got = append(got, model.Model)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("model picker after the middle page disappeared = %v, want %v", got, want)
	}
	if n := reads.Load(); n != 3 {
		t.Fatalf("provider catalog reads = %d, want one per page including the empty middle page", n)
	}
}

func TestModelPickerListsConfiguredProvidersAndKeepsHealthyCatalogs(t *testing.T) {
	configureIntegrationRuntime(t)
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(unavailable.Close)
	t.Setenv("FLAME_BASEURL", unavailable.URL)
	connection := openIntegrationRuntime(t, t.TempDir())
	available, err := connection.ListModels(t.Context())
	if err != nil || len(available.Models) == 0 {
		t.Fatalf("configured model catalog = %d models, %v", len(available.Models), err)
	}
	for _, model := range available.Models {
		if model.Provider != "anthropic" {
			t.Fatalf("picker advertised unconfigured provider %q", model.Provider)
		}
	}
	provider, known := available.Provider("openai-compatible")
	if !known {
		t.Fatal("the catalog leaves out a provider that could be connected")
	}
	_, err = connection.UpdateProvider(t.Context(), protocol.UpdateProviderRequest{
		Provider: provider.ID, Version: provider.Version, BaseURL: protocol.Set(unavailable.URL + "/v1"),
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
	})
	if err != nil {
		t.Fatal(err)
	}
	partial, err := connection.ListModels(t.Context())
	if !errors.Is(err, protocol.ErrCatalogUnavailable) || len(partial.Models) != len(available.Models) {
		t.Fatalf("provider failure hid the working catalog: %d models, %v", len(partial.Models), err)
	}
}
