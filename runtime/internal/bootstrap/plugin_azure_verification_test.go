package bootstrap

import (
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestAzureProviderVerifiesTheResourceAndRunsTheSelectedDeployment(t *testing.T) {
	const providerID = "azureopenai"
	const validKey = "resource-test-key"
	const rejectedKey = "resource-rejected-key"
	const deployment = "team-chat"
	const maxTokens = int64(128)

	var modelReads, generations atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		credential := request.Header.Get("Authorization")
		switch request.Method + " " + request.URL.Path {
		case http.MethodGet + " /openai/v1/models":
			modelReads.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if credential == "Bearer "+rejectedKey {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = fmt.Fprint(w, `{"error":{"type":"invalid_request_error","code":"invalid_api_key","message":"rejected"}}`)
				return
			}
			if credential != "Bearer "+validKey {
				t.Error("credential probe did not use the captured API key")
			}
			_, _ = fmt.Fprint(w, `{"object":"list","data":[{"id":"resource-model","object":"model","created":1,"owned_by":"azure"}]}`)
		case http.MethodPost + " /openai/v1/chat/completions":
			generations.Add(1)
			var input struct {
				Model               string `json:"model"`
				MaxCompletionTokens int64  `json:"max_completion_tokens"`
				MaxTokens           *int64 `json:"max_tokens"`
			}
			if err := json.UnmarshalRead(request.Body, &input); err != nil || input.Model != deployment || input.MaxCompletionTokens != maxTokens || input.MaxTokens != nil || credential != "Bearer "+validKey {
				t.Errorf("unexpected Azure deployment request: %+v, %v", input, err)
				http.Error(w, "invalid deployment request", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "data: "+`{"id":"azure-reply","model":"served-model","choices":[{"index":0,"delta":{"role":"assistant","content":"deployment reply"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`+"\n\ndata: [DONE]\n\n")
		default:
			t.Errorf("unexpected Azure request %s %s", request.Method, request.URL.Path)
			http.NotFound(w, request)
		}
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(providerID, deployment)
	cfg.maintenance = noMaintenance{}
	runtime := poMCPOpen(t, cfg)
	activateModelProviders(runtime)
	endpoint := upstream.URL + "/openai/v1"
	ctx := t.Context()
	configure := func(key, command string) {
		runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, providerID).Version,
			Provider:   providerID,
			Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: &key},
			BaseURL:    protocol.Set(endpoint),
		}, command)
	}
	configure(validKey, fixtureCommandKey("configure-valid"))
	result, err := runtime.api.command[*protocol.Probe](ctx, "providers.test", protocol.TestProviderRequest{Provider: providerID, Version: providerConfig(runtime, providerID).Version})
	if err != nil || result.State != protocol.ProbeReachable || modelReads.Load() != 1 || generations.Load() != 0 {
		t.Fatalf("Azure credential probe = %+v, %v, model reads = %d, generations = %d", result, err, modelReads.Load(), generations.Load())
	}
	catalog, err := runtime.api.query[*protocol.Page[protocol.ModelInfo]](ctx, "models.list", protocol.ListModelsRequest{Provider: providerID})
	if err != nil || len(catalog.Data) != 0 || modelReads.Load() != 1 {
		t.Fatalf("resource models affected deployment discovery: %+v, %v, upstream reads = %d", catalog, err, modelReads.Load())
	}

	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Azure deployment"}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Answer the question."}}, &protocol.RunOptions{RunSettings: protocol.RunSettings{GenerationParams: protocol.GenerationParams{MaxOutputTokens: new(maxTokens)}}})
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "Azure deployment reply")
	run, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed || generations.Load() != 1 {
		t.Fatalf("Azure deployment Run = %+v, %v, generations = %d", run, err, generations.Load())
	}

	configure(rejectedKey, fixtureCommandKey("configure-rejected"))
	result, err = runtime.api.command[*protocol.Probe](ctx, "providers.test", protocol.TestProviderRequest{Provider: providerID, Version: providerConfig(runtime, providerID).Version})
	if err != nil || result.State != protocol.ProbeInvalidCredentials || modelReads.Load() != 2 || generations.Load() != 1 {
		t.Fatalf("Azure credential rejection = %+v, %v, model reads = %d, generations = %d", result, err, modelReads.Load(), generations.Load())
	}
}

func TestAzureDeploymentDirectoryMatchesCanonicalResource(t *testing.T) {
	const providerID = "azureopenai"
	const deployment = "team-chat"
	const declaredResource = "https://MODEL-GATEWAY.example:443/team/openai/v1"

	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	runtime := poMCPOpen(t, cfg)
	installed := activateModelProviders(runtime)
	directory, err := json.Marshal(map[string][]string{declaredResource: {deployment}})
	if err != nil {
		t.Fatal(err)
	}
	runtime.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{
		ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Selected.Digest}, Version: runtime.installation(installed.ID).Version,
		Inputs: map[string]protocol.SecretEdit{
			"azure-deployments": {Op: protocol.SecretSet, Value: new(string(directory))},
		},
	}, "declare-azure-deployment")

	ctx := t.Context()
	for _, test := range []struct {
		resource string
		want     []string
	}{
		{resource: "https://model-gateway.example/team/openai/v1", want: []string{deployment}},
		{resource: "https://model-gateway.example/other/openai/v1"},
		{resource: "https://model-gateway.example:8443/team/openai/v1"},
	} {
		runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, providerID).Version,
			Provider:   providerID,
			Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("resource-test-key")},
			BaseURL:    protocol.Set(test.resource),
		}, fixtureCommandKey(test.resource))
		catalog, err := runtime.api.query[*protocol.Page[protocol.ModelInfo]](ctx, "models.list", protocol.ListModelsRequest{Provider: providerID})
		if err != nil {
			t.Fatal(err)
		}
		var discovered []string
		for _, model := range catalog.Data {
			discovered = append(discovered, model.Model)
		}
		if !slices.Equal(discovered, test.want) {
			t.Fatalf("deployments for %s = %v, want %v", test.resource, discovered, test.want)
		}
	}
}
