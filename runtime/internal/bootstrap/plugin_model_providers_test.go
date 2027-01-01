package bootstrap

import (
	"bytes"
	json "encoding/json/v2"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/models/catalog"
)

func activateModelProviders(r *poMCPRuntime) *installedFixture {
	r.t.Helper()
	return activateProviderPackage(r, filepath.Join(firstPartyPackages, "providers"))
}

func activateProviderPackage(r *poMCPRuntime, source string) *installedFixture {
	r.t.Helper()
	installed := r.installAndInspect(source, fixtureCommandKey("provider-install"))
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("provider-enable"))
	installed = r.pluginInstallation(installed.ID)
	for _, contribution := range installed.Details.Contributions {
		for i, role := range contribution.Roles {
			r.must(delivery.BindingsChoose, r.choose(role, installed.ID, contribution.ID), fixtureCommandKey(fmt.Sprintf("select-model-provider-%s-%d", installed.ID, i)))
		}
	}
	return installed
}

func TestInstalledModelProviderAbsenceAndDisablementLeaveManagementAvailable(t *testing.T) {
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	r := poMCPOpen(t, cfg)
	empty := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "needs a provider"}}, fixtureCommandKey("without-provider")).(*protocol.SessionInfo)
	start := protocol.StartRunRequest{Target: existingTarget(empty), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Use the configured provider."}}}
	r.mustFail(delivery.RunsStart, start, "start-without-provider", protocol.ErrModelUnavailable)
	installed := activateModelProviders(r)
	historical := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "historical session"}}, fixtureCommandKey("with-provider")).(*protocol.SessionInfo)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable-provider"))
	start.Target = existingTarget(historical)
	r.mustFail(delivery.RunsStart, start, "start-without-enabled-provider", protocol.ErrPluginUnavailable)
	page := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard])
	expected := map[string]string{empty.ID: empty.Title, historical.ID: historical.Title}
	for _, current := range page.Data {
		if title, found := expected[current.ID]; !found || current.Title != title || current.LastActivityAt != current.CreatedAt {
			t.Fatalf("rejected opening changed history: %+v", current)
		}
		delete(expected, current.ID)
	}
	if len(expected) != 0 {
		t.Fatalf("provider withdrawal removed sessions: %v", expected)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("enable-provider-again"))
	r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "enabled again"}}, "with-reenabled-provider")
}

const (
	compatibleProvider = "openai-compatible"
	askingDelta        = `{"role":"assistant","tool_calls":[{"index":0,"id":"question","type":"function","function":{"name":"ask_user","arguments":"{\"questions\":[{\"question\":\"Continue?\"}]}"}}]}`
	finishingDelta     = `{"role":"assistant","content":"done"}`
)

type compatibleUpstream struct {
	*httptest.Server
	key   string
	calls atomic.Int32
}

// serveCompatibleModel gives every request that carries its key the same reply.
func serveCompatibleModel(t *testing.T, key, delta, finish string) *compatibleUpstream {
	t.Helper()
	upstream := &compatibleUpstream{key: key}
	upstream.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		upstream.calls.Add(1)
		if request.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, "unknown key", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"id\":\"reply\",\"model\":\"model-test\",\"choices\":[{\"index\":0,\"delta\":%s,\"finish_reason\":%q}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2,\"total_tokens\":7}}\n\ndata: [DONE]\n\n", delta, finish)
	}))
	t.Cleanup(upstream.Close)
	return upstream
}

func (r *poMCPRuntime) connectCompatibleModel(upstream *compatibleUpstream, label string) {
	r.t.Helper()
	r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(r, compatibleProvider).Version,
		Provider:   compatibleProvider,
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: &upstream.key},
		BaseURL:    protocol.Set(upstream.URL),
	}, fixtureCommandKey(label))
}

func compatibleModelConfig(t *testing.T) assemblyConfig {
	t.Helper()
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(compatibleProvider, "model-test")
	cfg.approvalMode = approval.ModeYolo
	return cfg
}

func TestWaitingRunReachesItsProviderAsItIsNow(t *testing.T) {
	asks := serveCompatibleModel(t, "first-key", askingDelta, "tool_calls")
	finishes := serveCompatibleModel(t, "second-key", finishingDelta, "stop")
	cfg := compatibleModelConfig(t)
	r := poMCPOpen(t, cfg)
	first := activateModelProviders(r)
	r.connectCompatibleModel(asks, "connect-first")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "outlive the first provider"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "Ask before continuing.", fixtureCommandKey("start"))
	r.pendingRequest(runID, protocol.RequestQuestion)

	r.connectCompatibleModel(finishes, "connect-second")
	r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, false), fixtureCommandKey("disable-first"))
	r.must(delivery.PluginsUninstall, r.retiredInstallation(first.ID), fixtureCommandKey("uninstall-first"))
	r = reopenPluginRuntime(t, r, &cfg)
	answer := replyTo(r.pendingRequest(runID, protocol.RequestQuestion), "Yes")
	r.mustFail(delivery.RunsRespond, answer, fixtureCommandKey("answer-without-provider"), protocol.ErrPluginUnavailable)

	second := r.installAndInspect(filepath.Join(firstPartyPackages, "providers"), fixtureCommandKey("install-second"))
	r.must(delivery.PluginsSetEnablement, r.enablement(second.ID, true), fixtureCommandKey("enable-second"))
	r.must(delivery.BindingsChoose, r.choose(extension.ModelProviderRole(compatibleProvider), second.ID, "model-provider"), fixtureCommandKey("choose-second"))
	r.respond(answer, fixtureCommandKey("answer"))
	finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed || asks.calls.Load() != 1 || finishes.calls.Load() != 1 {
		t.Fatalf("answered Run = %+v, calls to the first provider = %d, to the second = %d", finished, asks.calls.Load(), finishes.calls.Load())
	}

	kept := os.DirFS(filepath.Join(cfg.stores.DataDirectory, "plugins", "data"))
	if err := fs.WalkDir(kept, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(kept, path)
		if err == nil && (bytes.Contains(data, []byte(asks.key)) || bytes.Contains(data, []byte(finishes.key))) {
			t.Errorf("%s holds an API key", path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestWaitingRunAdmitsTheNextRequestWithTheSelectedRelease(t *testing.T) {
	run, calls := answerWithRevisedProvider(t, catalog.Model{Limits: catalog.Limits{MaxInputTokens: 1}})
	if run.Outcome.Kind != runoutcome.Failed || run.Outcome.Problem == nil || run.Outcome.Problem.Code != protocol.ProblemModelInputTooLarge || run.Usage.Calls != 1 || calls != 0 {
		t.Fatalf("outcome = %+v, problem = %+v, usage = %+v, second provider calls = %d", run.Outcome, run.Outcome.Problem, run.Usage, calls)
	}
}

func TestWaitingRunChargesThePriceOfTheSelectedRelease(t *testing.T) {
	run, calls := answerWithRevisedProvider(t, catalog.Model{Pricing: catalog.PricingSchedule{{OutputPer1M: 125_000}}})
	want := protocol.Money{Currency: "USD", Amount: "0.25"}
	if run.Outcome.Kind != runoutcome.Completed || run.Usage.Calls != 2 || run.Usage.Priced != 1 || run.Usage.Cost == nil || *run.Usage.Cost != want || calls != 1 {
		t.Fatalf("outcome = %+v, usage = %+v, cost = %+v, second provider calls = %d", run.Outcome, run.Usage, run.Usage.Cost, calls)
	}
}

func answerWithRevisedProvider(t *testing.T, model catalog.Model) (protocol.Run, int32) {
	t.Helper()
	asks := serveCompatibleModel(t, "first-key", askingDelta, "tool_calls")
	finishes := serveCompatibleModel(t, "second-key", finishingDelta, "stop")
	r := poMCPOpen(t, compatibleModelConfig(t))
	installed := activateModelProviders(r)
	r.connectCompatibleModel(asks, "first-provider")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Provider revision"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "Ask before continuing.", fixtureCommandKey("start"))
	answer := replyTo(r.pendingRequest(runID, protocol.RequestQuestion), "Yes")

	profiles, err := modelprovider.ProfilesMethod()
	if err != nil {
		t.Fatal(err)
	}
	candidate, file := probeFirstParty(t, "providers", messageFault{method: profiles.Method().Name(), mode: "replace-response"})
	model.ID = "model-test"
	model.ToolCall = true
	model.Modalities = catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}}
	published := modelprovider.Profile{ID: compatibleProvider, Authentication: modelprovider.KeyRequired, EndpointRequired: true, ModelSource: modelprovider.EndpointModels, Models: []catalog.Model{model}}
	if err := published.Validate(); err != nil {
		t.Fatal(err)
	}
	reply, err := json.Marshal([]modelprovider.Profile{published})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, reply, 0o600); err != nil {
		t.Fatal(err)
	}
	staged := r.must(delivery.PluginsStage, r.stage(installed.ID, candidate), fixtureCommandKey("stage")).(*protocol.PluginInstallation)
	r.must(delivery.PluginsSelect, selectStaged(staged), fixtureCommandKey("choose"))
	r.connectCompatibleModel(finishes, "next-provider")
	r.respond(answer, fixtureCommandKey("answer"))
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	if run.Outcome == nil || asks.calls.Load() != 1 {
		t.Fatalf("first provider calls = %d, outcome = %+v", asks.calls.Load(), run.Outcome)
	}
	return run, finishes.calls.Load()
}

func TestPreparedRequestCannotCrossAProviderRelease(t *testing.T) {
	r := poMCPOpen(t, compatibleModelConfig(t))
	installed := activateModelProviders(r)
	original := serveCompatibleModel(t, "first-key", finishingDelta, "stop")
	r.connectCompatibleModel(original, "connect-original")
	staged := stageCommandReplacement(t, r, installed, filepath.Join(firstPartyPackages, "providers"))

	// The first observer has the admitted request, before it reaches the provider.
	entered, proceed := make(chan struct{}), make(chan struct{})
	var first sync.Once
	trace := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		first.Do(func() {
			close(entered)
			select {
			case <-proceed:
			case <-request.Context().Done():
			}
		})
		w.WriteHeader(http.StatusNoContent)
	}))
	defer trace.Close()
	release := sync.OnceFunc(func() { close(proceed) })
	defer release()
	contract, err := pluginsdk.ModelObserverContract()
	if err != nil {
		t.Fatal(err)
	}
	observer := installCallContributor(t, r, fixturePath("call-contributor"), "outer", trace.URL, contract)
	r.must(delivery.BindingsCompose, r.compose(contract.Config().Reference, observer.source("contributor")), fixtureCommandKey("compose"))
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Provider release at dispatch"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	pending := r.startText(session.ID, "Reply once.", fixtureCommandKey("start"))
	select {
	case <-entered:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("the model observer did not receive the request")
	}
	replacement := serveCompatibleModel(t, "second-key", finishingDelta, "stop")
	r.must(delivery.PluginsSelect, selectStaged(staged.PluginInstallation), fixtureCommandKey("choose"))
	r.connectCompatibleModel(replacement, "connect-next")
	release()
	awaitBoundary(t, pending, "provider changed during observation")
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, pending.rootID), "").(*protocol.RunDetail).Run
	if run.Outcome == nil || run.Outcome.Kind != runoutcome.Failed || run.Outcome.Problem == nil || run.Outcome.Problem.Code != protocol.ProblemModelUnavailable ||
		run.Usage.Calls != 0 || original.calls.Load() != 0 || replacement.calls.Load() != 0 {
		t.Fatalf("outcome = %+v, usage = %+v, original calls = %d, replacement calls = %d", run.Outcome, run.Usage, original.calls.Load(), replacement.calls.Load())
	}
}

func TestRunEndsAtTheRequestItsProviderCanNoLongerTake(t *testing.T) {
	for _, test := range []struct {
		name   string
		turned func(*poMCPRuntime, *installedFixture)
		reason string
	}{
		{name: "provider_turned_off", reason: compatibleProvider + " is turned off", turned: func(r *poMCPRuntime, _ *installedFixture) {
			r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(r, compatibleProvider).Version, Provider: compatibleProvider, Enabled: new(false)}, fixtureCommandKey("turn-provider-off"))
		}},
		{name: "plugin_turned_off", reason: "Model providers is turned off", turned: func(r *poMCPRuntime, installed *installedFixture) {
			r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("turn-plugin-off"))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			asks := serveCompatibleModel(t, "test-key", askingDelta, "tool_calls")
			r := poMCPOpen(t, compatibleModelConfig(t))
			installed := activateModelProviders(r)
			r.connectCompatibleModel(asks, "connect")
			session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: test.name}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
			runID := r.runText(session.ID, "Ask before continuing.", fixtureCommandKey("start"))
			answer := replyTo(r.pendingRequest(runID, protocol.RequestQuestion), "Yes")

			test.turned(r, installed)
			r.respond(answer, fixtureCommandKey("answer"))
			ended := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
			if ended.Outcome == nil || ended.Outcome.Kind != runoutcome.Failed || ended.Outcome.Problem == nil ||
				ended.Outcome.Problem.Code != protocol.ProblemModelUnavailable || ended.Outcome.Problem.Message != "model "+compatibleProvider+"/model-test is not usable: "+test.reason || asks.calls.Load() != 1 {
				t.Fatalf("answered Run = %+v, problem = %+v, provider calls = %d", ended, ended.Outcome.Problem, asks.calls.Load())
			}
		})
	}
}

func TestSelectedModelAdaptersCoexistPerProvider(t *testing.T) {
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	r := poMCPOpen(t, cfg)
	first := activateModelProviders(r)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Work with the available provider"}}, fixtureCommandKey("provider-session")).(*protocol.SessionInfo)
	other := r.installAndInspect(filepath.Join(firstPartyPackages, "providers"), fixtureCommandKey("other-install"))
	r.must(delivery.PluginsSetEnablement, r.enablement(other.ID, true), fixtureCommandKey("other-enable"))
	r.must(delivery.BindingsChoose, r.choose(extension.ModelProviderRole("openai"), other.ID, "model-provider"), fixtureCommandKey("other-openai"))
	r.must(delivery.PluginsSetEnablement, r.enablement(first.ID, false), fixtureCommandKey("withdraw-first"))
	var available []protocol.Provider
	query := protocol.ListProvidersRequest{PageQuery: protocol.PageQuery{Limit: new(10)}}
	for {
		page := r.must("providers.list", query, "").(*protocol.Page[protocol.Provider])
		for _, entry := range page.Data {
			if entry.Profile != nil {
				available = append(available, entry)
			} else if entry.Configured {
				t.Fatalf("withdrawn provider reported ready: %s", entry.ID)
			}
		}
		if page.NextCursor == "" {
			break
		}
		query.Cursor = page.NextCursor
	}
	if len(available) != 1 || available[0].ID != "openai" || available[0].Profile.Source.InstallationID != other.ID {
		t.Fatalf("available providers after withdrawal = %+v", available)
	}
	upstream := httptest.NewServer(http.HandlerFunc(serveCompletedResponses))
	t.Cleanup(upstream.Close)
	r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(r, "openai").Version,
		Provider:   "openai",
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, "configure-available-provider")
	memory := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	ctx := t.Context()
	started, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Finish this run."}}, &protocol.RunOptions{Model: &protocol.SessionModel{Provider: "openai", Model: completedResponsesModel}})
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "Run with the utility provider withdrawn")
	finished, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, started.RunID))
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run using the available provider = %+v, %v", finished, err)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(memory.ID, false), "disable-before-uninstall")
	r.must(delivery.PluginsUninstall, r.retiredInstallation(memory.ID), "remove-memory-after-run")
}

func TestOnlyADispatchedModelCallIsRecorded(t *testing.T) {
	var exchanges atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch {
		case strings.HasSuffix(request.URL.Path, "/responses/input_tokens"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"object":"response.input_tokens","input_tokens":16}`)
		case strings.HasSuffix(request.URL.Path, "/responses"):
			exchanges.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, request)
		}
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai", "gpt-5.6-sol")
	runtime := poMCPOpen(t, cfg)
	activateModelProviders(runtime)
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, "openai").Version,
		Provider:   "openai",
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, fixtureCommandKey("configure-provider"))

	for _, test := range []struct {
		name      string
		params    *protocol.RunOptions
		wantCalls int
	}{
		{name: "preparation_refused", params: &protocol.RunOptions{RunSettings: protocol.RunSettings{GenerationParams: protocol.GenerationParams{Stop: []string{"end"}}}}},
		{name: "dispatched_without_a_response", wantCalls: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			wantDispatch := test.wantCalls != 0
			priorExchanges := exchanges.Load()
			session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: test.name}})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Answer the question."}}, test.params)
			if err != nil {
				t.Fatal(err)
			}
			current := awaitBoundary(t, events, "model exchange to settle").Info.Current
			if len(current.Unresolved) != 0 || !current.Start.Allowed() {
				t.Fatalf("a model call without a response holds the session: %+v, start = %+v", current.Unresolved, current.Start)
			}
			settled, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
			if err != nil || settled.Run.Status != protocol.RunStatusFinished || settled.Run.Outcome == nil || settled.Run.Outcome.Kind != runoutcome.Failed {
				t.Fatalf("Run = %+v, %v, want failed", settled, err)
			}
			calls := runtime.api.modelCalls(t, started.SessionKey, started.RunID)
			if len(calls) != test.wantCalls || settled.Run.Usage.Calls != int64(test.wantCalls) {
				t.Fatalf("model calls = %+v, usage = %+v, want %d", calls, settled.Run.Usage, test.wantCalls)
			}
			if wantDispatch && calls[0].State != protocol.ModelCallUnknown {
				t.Fatalf("model call without an answer = %+v", calls[0])
			}
			if dispatched := exchanges.Load() > priorExchanges; dispatched != wantDispatch {
				t.Fatalf("upstream received a generation request = %t, want %t", dispatched, wantDispatch)
			}
		})
	}
}

func TestFailedModelCallLeavesTheSessionReady(t *testing.T) {
	var respond http.HandlerFunc
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) { respond(w, request) }))
	t.Cleanup(upstream.Close)
	refuse := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "not now", status) }
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection("openai", completedResponsesModel)
	r := poMCPOpen(t, cfg)
	activateModelProviders(r)
	r.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(r, "openai").Version,
		Provider:   "openai",
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, fixtureCommandKey("configure-provider"))

	for _, test := range []struct {
		name    string
		respond http.HandlerFunc
		problem string
	}{
		{name: "unavailable", respond: refuse(http.StatusServiceUnavailable), problem: protocol.ProblemProviderUnavailable},
		{name: "gateway_timeout", respond: refuse(http.StatusGatewayTimeout), problem: protocol.ProblemTimeout},
		{name: "failure_stated_in_the_stream", problem: protocol.ProblemProviderUnavailable, respond: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: %s\n\n", `{"type":"response.failed","response":{"id":"response","status":"failed","error":{"code":"server_error","message":"overloaded"}}}`)
		}},
		{name: "connection_lost_during_the_reply", problem: protocol.ProblemReplyInterrupted, respond: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: %s\n\n", `{"type":"response.created","response":{"id":"response","status":"in_progress"}}`)
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}},
		{name: "no_connection", problem: protocol.ProblemProviderUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			if respond = test.respond; respond == nil {
				upstream.Close()
			}
			ctx := t.Context()
			session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: test.name}})
			if err != nil {
				t.Fatal(err)
			}
			_, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Answer the question."}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			info := awaitBoundary(t, events, test.name).Info
			current, last := info.Current, info.LastRoot
			if last == nil || last.Outcome.Kind != runoutcome.Failed || last.Outcome.Problem == nil || last.Outcome.Problem.Code != test.problem {
				t.Fatalf("Run outcome = %+v, want failure %s", last, test.problem)
			}
			if len(current.Unresolved) != 0 || !current.Start.Allowed() {
				t.Fatalf("a failed model call blocked the session: %+v, start = %+v", last, current.Start)
			}
		})
	}
}

func TestInstalledModelStreamRequiresMatchingReceipt(t *testing.T) {
	const providerID = "openai-compatible"
	stream, err := modelprovider.StreamMethod()
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := modelprovider.NewStreamReceipt(completedTextResponse("different response"), nil)
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	source, replyFile := probeFirstParty(t, "providers", messageFault{method: stream.Method().Name(), mode: "replace-response"})
	if err := os.WriteFile(replyFile, replacement, 0o600); err != nil {
		t.Fatal(err)
	}
	var dispatched atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		dispatched.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"id\":\"stream\",\"model\":\"model-test\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"delivered response\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2,\"total_tokens\":7}}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(providerID, "model-test")
	runtime := poMCPOpen(t, cfg)
	installed := runtime.installAndInspect(source, fixtureCommandKey("install-provider"))
	runtime.must(delivery.PluginsSetEnablement, runtime.enablement(installed.ID, true), fixtureCommandKey("enable-provider"))
	runtime.must(delivery.BindingsChoose, runtime.choose(extension.ModelProviderRole(providerID), installed.ID, "model-provider"), fixtureCommandKey("select-provider"))
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, providerID).Version,
		Provider:   providerID,
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, fixtureCommandKey("configure-provider"))
	ctx := t.Context()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Mismatched stream receipt"}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Answer the question."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "inconsistent provider stream to settle")
	settled, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || settled.Run.Status != protocol.RunStatusFinished || settled.Run.Outcome == nil || settled.Run.Outcome.Kind != runoutcome.Failed {
		t.Fatalf("Run accepted an inconsistent receipt: %+v, %v", settled, err)
	}
	calls := runtime.api.modelCalls(t, started.SessionKey, started.RunID)
	if dispatched.Load() != 1 || len(calls) != 1 || settled.Run.Usage.Calls != 1 {
		t.Fatalf("dispatches = %d, model calls = %+v, usage = %+v", dispatched.Load(), calls, settled.Run.Usage)
	}
	if calls[0].State != protocol.ModelCallUnknown || calls[0].Response != nil {
		t.Fatalf("model call accepted unconfirmed output: %+v", calls[0])
	}
}

func TestEditingProviderResultsLeavesInstalledModelDefaultsIntact(t *testing.T) {
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = nil
	r := poMCPOpen(t, cfg)
	activateModelProviders(r)

	const id = "openai"
	page := r.must("providers.list", protocol.ListProvidersRequest{Provider: id}, "").(*protocol.Page[protocol.Provider])
	if len(page.Data) != 1 || page.Data[0].ID != id {
		t.Fatalf("got %d providers, want only %q", len(page.Data), id)
	}
	profile := page.Data[0].Profile
	if profile == nil || profile.DefaultEmbeddingModel == nil {
		t.Fatal("installed provider has no embedding model")
	}
	want := *profile.DefaultEmbeddingModel
	*profile.DefaultEmbeddingModel = "local-only"
	loaded := providerConfig(r, id)
	if loaded.Profile == nil || loaded.Profile.DefaultEmbeddingModel == nil || *loaded.Profile.DefaultEmbeddingModel != want {
		t.Fatal("changing a Go response changed the provider's published embedding model over HTTP")
	}
}
