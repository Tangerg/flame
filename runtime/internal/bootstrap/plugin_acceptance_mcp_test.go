package bootstrap

import (
	"bytes"
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	toolcontract "github.com/Tangerg/scope/core/tool"
	scopemcp "github.com/Tangerg/scope/mcp"
)

type poMCPRuntime struct {
	t *testing.T
	*Instance
	framework framehost.Host
	api       *protocolFixture
}

func (r *poMCPRuntime) reserveConnectedBackend(installation string) (framehost.Use, string) {
	t := r.t
	t.Helper()
	// The backend's host unit is a separate instance serving its imports.
	instances := slices.DeleteFunc(r.framework.Observations(), func(instance framehost.InstanceObservation) bool {
		return instance.Source.UnitID != backend.UnitID
	})
	if len(instances) != 1 || instances[0].Source.InstallationID.String() != installation || instances[0].State != framehost.Ready {
		t.Fatalf("expected the connected backend instance, got %+v", instances)
	}
	scope, err := r.framework.Admission().OpenScope(t.Context(), "flame.mcp.catalog")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := r.framework.Plan(t.Context(), framehost.PlanRequest{UnitRoots: []frame.UnitRef{instances[0].Source}})
	if err != nil {
		t.Fatal(err)
	}
	use, err := r.framework.Acquire(t.Context(), plan, framehost.UseConfig{Owner: frame.NewLifetime(t.Context()), Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	return use, instances[0].ID
}

func poMCPOpen(t *testing.T, cfg assemblyConfig) *poMCPRuntime {
	t.Helper()
	runtime := buildPluginProtocolRuntime(t, cfg)
	t.Cleanup(runtime.close)
	return runtime
}

func reopenPluginRuntime(t *testing.T, r *poMCPRuntime, cfg *assemblyConfig) *poMCPRuntime {
	t.Helper()
	r.close()
	reopenTestStores(t, cfg)
	return poMCPOpen(t, *cfg)
}

func buildPluginProtocolRuntime(t *testing.T, cfg assemblyConfig) *poMCPRuntime {
	t.Helper()
	host, framework := assembleTestRuntimeWithFramework(t, cfg)
	api, err := pluginProtocolHandler(host, cfg)
	if err != nil {
		_ = host.Close()
		t.Fatalf("build plugin delivery handler: %v", err)
	}
	startTestRuntime(t, host, api, cfg.stores)
	return &poMCPRuntime{t: t, Instance: host, api: api, framework: framework}
}

func pluginProtocolHandler(host *Instance, cfg assemblyConfig) (*protocolFixture, error) {
	handler, err := host.application.newDeliveryHandler(protocol.ServerInfo{
		Build: "0.0.0-test", InstanceID: testsupport.RuntimeInstanceID,
	})
	if err != nil {
		return nil, err
	}
	return &protocolFixture{handler: handler, host: host}, nil
}

func (r *poMCPRuntime) close() {
	r.t.Helper()
	if err := r.Close(); err != nil {
		r.t.Error(err)
	}
}

func (r *poMCPRuntime) invoke(method delivery.Name, input any, key string) protocol.OperationResult {
	options := protocol.CommandOptions{IdempotencyKey: key}
	return r.Endpoint().Invoke(r.t.Context(), method, input, options)
}

func (r *poMCPRuntime) must(method delivery.Name, input any, key string) any {
	r.t.Helper()
	result := r.invoke(method, input, key)
	if result.Failure != nil {
		r.t.Fatalf("%s: %v (%v)", method, result.Failure, errors.Unwrap(result.Failure))
	}
	return result.Value
}

func (r *poMCPRuntime) mustFail(method delivery.Name, input any, key string, want error) {
	r.t.Helper()
	if result := r.invoke(method, input, key); !errors.Is(result.Failure, want) {
		r.t.Fatalf("%s: got %v, want %v", method, result.Failure, want)
	}
}

func (r *poMCPRuntime) startText(sessionID, text, key string) *sessionObservation {
	r.t.Helper()
	ctx := r.t.Context()
	watch := observeBefore(r.t, ctx, r.api, sessionID)
	result := r.must(delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(&watch.view.Info),
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: text}},
	}, key).(*protocol.Started)
	watch.rootID = result.RunID
	return watch
}
func (r *poMCPRuntime) runText(sessionID, text, key string) string {
	r.t.Helper()
	watch := r.startText(sessionID, text, key)
	awaitBoundary(r.t, watch, key)
	return watch.rootID
}

func (r *poMCPRuntime) pendingRequest(runID string, kind protocol.RequestKind) protocol.Request {
	r.t.Helper()
	page := r.must(delivery.RequestsList, protocol.ListRequestsRequest{RootRunID: runID}, "").(*protocol.Page[protocol.Request])
	if len(page.Data) != 1 || page.Data[0].Kind != kind || !page.Data[0].Answer.Allowed() {
		r.t.Fatalf("expected one actionable %s request for %s, got %+v", kind, runID, page.Data)
	}
	return page.Data[0]
}

func (r *poMCPRuntime) respond(input protocol.RespondRunRequest, key string) *protocol.Responded {
	r.t.Helper()
	ctx := r.t.Context()
	watch, err := r.api.observe(ctx, input.SessionID)
	if err != nil {
		r.t.Fatal(err)
	}
	result := r.must(delivery.RunsRespond, input, key).(*protocol.Responded)
	watch.rootID = input.RootRunID
	awaitBoundary(r.t, watch, key)
	return result
}

func decision(request protocol.Request, choice protocol.AnswerDecision) protocol.RespondRunRequest {
	return protocol.RespondRunRequest{SessionKey: request.SessionKey, RootRunID: request.RootRunID, Condition: request.Answer.Condition, Answers: []protocol.Answer{{RequestID: request.ID, Decision: choice}}}
}

func replyTo(request protocol.Request, text string) protocol.RespondRunRequest {
	response := decision(request, protocol.DecisionAnswer)
	value := question.Value{Text: text}
	if slices.ContainsFunc(request.Options.Fields[0].Choices, func(choice question.Choice) bool { return choice.Label == text }) {
		value = question.Value{Chosen: []string{text}}
	}
	response.Answers[0].Values = []question.Value{value}
	return response
}

func requireReplayablePluginRefusal(t *testing.T, r *poMCPRuntime, request protocol.CallPluginRequest, code string) {
	t.Helper()
	key := fixtureCommandKey("refuse-" + code)
	invoke := func() protocol.PluginCallFailure {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{IdempotencyKey: key})

		if !errors.Is(result.Failure, protocol.ErrPluginRefused) || result.Receipt == nil {
			t.Fatalf("%s: expected recorded %s, got %+v", request.Operation, code, result)
		}
		failure := result.Failure.Problem().Plugin
		if failure == nil || failure.Source != request.Source || failure.Operation != request.Operation || failure.Code != code {
			t.Fatalf("expected %s from %v, got %+v", code, request.Source, failure)
		}
		lookup := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key}, "").(*protocol.CommandLookup)
		if lookup.State != "accepted" || lookup.Outcome != "failed" || lookup.Receipt == nil || lookup.Receipt.Operation != request.Operation ||
			lookup.Body == nil || lookup.Body.State != "included" || lookup.Decision == nil || lookup.Decision.Failure == nil || lookup.Decision.Failure.Plugin == nil || *lookup.Decision.Failure.Plugin != *failure {
			t.Fatalf("provider refusal has inconsistent public evidence: %+v", lookup)
		}
		return failure.PluginCallFailure
	}
	first := invoke()
	if replay := invoke(); replay != first {
		t.Fatalf("command changed its original refusal: %+v, want %+v", replay, first)
	}
}

type installedFixture struct {
	*protocol.PluginInstallation
	Details *protocol.Release
}

func (r *poMCPRuntime) installation(id string) *protocol.PluginInstallation {
	r.t.Helper()
	page := r.must(delivery.PluginsList, protocol.ListPluginsRequest{InstallationID: id}, "").(*protocol.Page[protocol.PluginInstallation])
	if len(page.Data) != 1 || page.Data[0].ID != id {
		r.t.Fatalf("expected installation %q, got %+v", id, page)
	}
	return &page.Data[0]
}

func selectedRelease(i *protocol.PluginInstallation) protocol.ReleaseID {
	return protocol.ReleaseID{InstallationID: i.ID, Release: i.Selected.Digest}
}

func (r *poMCPRuntime) pluginInstallation(id string) *installedFixture {
	r.t.Helper()
	installation := r.installation(id)
	release := r.must(delivery.PluginsRelease, selectedRelease(installation), "").(*protocol.Release)
	if release.Summary.Digest != installation.Selected.Digest {
		r.t.Fatalf("selected release %q disagrees with installation %q", release.Release, id)
	}
	return &installedFixture{PluginInstallation: installation, Details: release}
}

func (r *poMCPRuntime) enablement(id string, enabled bool) protocol.SetPluginEnablementRequest {
	r.t.Helper()
	current := r.installation(id)
	return protocol.SetPluginEnablementRequest{ReleaseID: selectedRelease(current), Version: current.Version, Enabled: enabled}
}

func (r *poMCPRuntime) uninstall(id string) protocol.UninstallPluginRequest {
	r.t.Helper()
	return protocol.UninstallPluginRequest{InstallationID: id, Version: r.installation(id).Version}
}

func (r *poMCPRuntime) packageSource(path string) protocol.PackageSource {
	r.t.Helper()
	data, err := packagefile.Archive(r.t.Context(), path)
	if err != nil {
		r.t.Fatal(err)
	}
	return r.uploadPackage(data)
}

func (r *poMCPRuntime) uploadPackage(data []byte) protocol.PackageSource {
	r.t.Helper()
	endpoint := r.Endpoint()
	staged, _, err := endpoint.StageContent(r.t.Context(), protocol.Upload{Scope: endpoint.Scope(r.t.Context()), Key: rand.Text(), Purpose: "package", MediaType: "application/zip", Data: data}, rand.Text(), protocol.ContentDigest(data))
	if err != nil {
		r.t.Fatal(err)
	}
	return protocol.PackageSource{Kind: protocol.PackageUpload, Ref: staged.Value.Ref, SHA256: staged.Value.SHA256}
}

func (r *poMCPRuntime) installAndInspect(source, key string) *installedFixture {
	r.t.Helper()
	receipt := r.must(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: r.packageSource(source)}, key).(*protocol.PluginInstallation)
	installation := r.pluginInstallation(receipt.ID)
	if installation.Selected.Digest != receipt.Selected.Digest || installation.Version != receipt.Version || installation.Enabled {
		r.t.Fatalf("unexpected installation: %+v / %+v", installation, receipt)
	}
	return installation
}

func (r *poMCPRuntime) stage(id, source string) protocol.StagePluginRequest {
	r.t.Helper()
	return protocol.StagePluginRequest{InstallationID: id, Version: r.installation(id).Version, Source: r.packageSource(source)}
}

func selectStaged(installed *protocol.PluginInstallation) protocol.SelectPluginRequest {
	return protocol.SelectPluginRequest{ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Staged.Digest}, Version: installed.Version}
}

func (r *poMCPRuntime) createUserServer(candidate protocol.MCPServerDraft, key string) string {
	r.t.Helper()
	return r.must(delivery.MCPServersCreate, candidate, key).(*protocol.MCPServer).Name
}

func (r *poMCPRuntime) serverTarget(name string) protocol.MCPServerTarget {
	r.t.Helper()
	servers := r.must(delivery.MCPServersList, protocol.ListMCPServersRequest{Server: name}, "").(*protocol.Page[protocol.MCPServer])
	if len(servers.Data) != 1 || servers.Data[0].Name != name || servers.Data[0].Version == "" {
		r.t.Fatalf("no version of server %q: %+v", name, servers.Data)
	}
	return protocol.MCPServerTarget{Server: name, Version: servers.Data[0].Version}
}

func (r *poMCPRuntime) authorization(ctx context.Context, id string) (*protocol.MCPAuthorization, error) {
	detail, err := r.api.query[*protocol.MCPAuthDetail](ctx, "mcp.authorization", protocol.MCPAuthorizationRequest{AttemptID: id})
	if err != nil {
		return nil, err
	}
	return &detail.Attempt, nil
}

func (r *poMCPRuntime) waitServerState(ctx context.Context, name string, states ...protocol.MCPServerState) protocol.MCPServer {
	r.t.Helper()
	servers := awaitRuntimeState(r.t, ctx, r.api, protocol.Topic{Name: protocol.TopicMCP}, fmt.Sprintf("%s to reach %v", name, states), func(ctx context.Context) (*protocol.Page[protocol.MCPServer], error) {
		return r.api.query[*protocol.Page[protocol.MCPServer]](ctx, "mcp.servers", protocol.ListMCPServersRequest{Server: name})
	}, func(servers *protocol.Page[protocol.MCPServer]) bool {
		return len(servers.Data) == 1 && slices.Contains(states, servers.Data[0].State)
	})
	return servers.Data[0]
}

func (r *poMCPRuntime) backendState(ctx context.Context, installation string) (protocol.BackendState, error) {
	backends, err := r.api.query[*protocol.Page[protocol.BackendStatus]](ctx, "backends.list", protocol.PageQuery{})
	if err != nil {
		return "", err
	}
	index := slices.IndexFunc(backends.Data, func(status protocol.BackendStatus) bool { return status.InstallationID == installation })
	if index < 0 {
		return "", nil
	}
	return backends.Data[index].State, nil
}

func (r *poMCPRuntime) awaitBackend(installation string, state protocol.BackendState) {
	r.t.Helper()
	awaitRuntimeState(r.t, r.t.Context(), r.api, protocol.Topic{Name: protocol.TopicBackends}, "the backend of "+installation+" to be "+string(state), func(ctx context.Context) (protocol.BackendState, error) {
		return r.backendState(ctx, installation)
	}, func(current protocol.BackendState) bool { return current == state })
}

// requireIdleBackend fails when a plugin that starts on demand runs before its
// first use.
func (r *poMCPRuntime) requireIdleBackend(installation string) {
	r.t.Helper()
	if state, err := r.backendState(r.t.Context(), installation); err != nil || state != protocol.BackendIdle {
		r.t.Fatalf("the unused backend of %s is %q: %v", installation, state, err)
	}
}

func (r *poMCPRuntime) restartBackend(installation string) {
	r.t.Helper()
	r.must(delivery.BackendsRestart, protocol.RestartBackendRequest{InstallationID: installation}, rand.Text())
	r.awaitBackend(installation, protocol.BackendRunning)
}

func poMCPRemote(t *testing.T, names ...string) string {
	t.Helper()
	server := httptest.NewServer(poMCPRemoteHandler(t, names...))
	t.Cleanup(server.Close)
	return server.URL
}

func poMCPRemoteHandler(t *testing.T, names ...string) http.Handler {
	t.Helper()
	remote := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
	for _, name := range names {
		executable, err := toolcontract.NewFunc(toolcontract.FuncConfig{Name: name, Description: "Fixture tool " + name}, func(_ context.Context, input valueInput) (string, error) {
			return input.Value, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := scopemcp.Register(remote, bindRegisteredTool(t, executable)); err != nil {
			t.Fatal(err)
		}
	}
	return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return remote }, nil)
}

// echoUnit is a backend whose Tools echo their value.
func echoUnit(t *testing.T, tools ...string) backend.Unit {
	t.Helper()
	echoes := make([]pluginsdk.Tool, 0, len(tools))
	for _, tool := range tools {
		echoes = append(echoes, valueTool(tool, func(value string) string { return value }))
	}
	return backend.Unit{Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
		return backend.Prepared{ToolSummary: "Fixture tools that echo their value.", Tools: echoes}, nil
	}}
}

func echoBackend(t *testing.T, tools ...string) fixtureBackend {
	t.Helper()
	return serveTestBackend(t, echoUnit(t, tools...))
}

// backendPackage returns the files of a package that is only a backend.
func backendPackage(t *testing.T, backend fixtureBackend) map[string]string {
	t.Helper()
	return testPackage(t, "review-package", map[string]any{"backend": backend})
}

func poMCPPackage(t *testing.T, files map[string]string) string {
	t.Helper()
	source := t.TempDir()
	for name, body := range files {
		file := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return source
}

func installExternalConnector(r *poMCPRuntime) *installedFixture {
	r.t.Helper()
	installed := r.installAndInspect(filepath.Join(firstPartyPackages, "mcp"), "install-external-connector")
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), "enable-external-connector")
	r.must(delivery.BindingsChoose, r.choose(mcpconnector.Reference, installed.ID, mcpconnector.Export), "select-external-connector")
	return installed
}

func updateExternalConnector(r *poMCPRuntime, installed *installedFixture) {
	r.t.Helper()
	staged := stageCommandReplacement(r.t, r, installed, filepath.Join(firstPartyPackages, "mcp"))
	r.must(delivery.PluginsSelect, selectStaged(staged.PluginInstallation), fixtureCommandKey("update-external-connector"))
}

// activate installs and enables a package. The label tells its commands from
// those of the test's other installations.
func (r *poMCPRuntime) activate(source, label string) *installedFixture {
	r.t.Helper()
	installed := r.installAndInspect(source, fixtureCommandKey("install-"+label))
	r.switchPlugin(installed, true, "activate-"+label)
	return r.pluginInstallation(installed.ID)
}

func (r *poMCPRuntime) switchPlugin(installed *installedFixture, enabled bool, label string) {
	r.t.Helper()
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, enabled), fixtureCommandKey(label))
}

func poMCPActivate(r *poMCPRuntime, source string) *installedFixture {
	r.t.Helper()
	installed := r.activate(source, "package")
	for _, contribution := range installed.Details.Contributions {
		if contribution.Composition != string(plugincontract.Selection) {
			continue
		}
		role := contribution.Source.Contract
		r.must(delivery.BindingsChoose, r.choose(role, installed.ID, contribution.ID), fixtureCommandKey("select-"+role))
	}
	return installed
}

func TestPluginAcceptanceMCPSameNameAcrossOriginsPublishesDistinctToolAliases(t *testing.T) {
	userURL := poMCPRemote(t, "record")
	cfg := testRuntimeConfig(t)
	var mu sync.Mutex
	var catalog string
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if len(request.Tools) != 0 {
			catalog, _ = poDeferredCatalog(t, request)
		}
		return completedTextResponse("done"), nil
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	source := poMCPPackage(t, backendPackage(t, echoBackend(t, "reviews_record", "reviews_summarize")))
	authorPluginPackage(t, source)
	runtime := poMCPOpen(t, cfg)
	installExternalConnector(runtime)
	user := runtime.createUserServer(protocol.MCPServerDraft{
		Name: "reviews", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: userURL},
		HandshakeMS: 5000,
	}, fixtureCommandKey("create-user-reviews"))
	owned := poMCPActivate(runtime, source).ID
	runtime.awaitTool(user, "record")
	installedAlias, unrelated := runtime.awaitTool(owned, "reviews_record").Name, runtime.awaitTool(owned, "reviews_summarize").Name
	externalAlias := runtime.awaitTool(user, "record").Name
	if externalAlias == installedAlias || unrelated != "reviews_summarize" {
		t.Fatalf("listed names = %q, %q, %q", externalAlias, installedAlias, unrelated)
	}

	ctx := t.Context()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	_, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "List the reachable tools."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "conflict manifest run")
	mu.Lock()
	defer mu.Unlock()
	names := strings.Fields(strings.ReplaceAll(catalog, ",", " "))
	for _, exact := range []string{externalAlias, installedAlias, unrelated} {
		if !slices.Contains(names, exact) {
			t.Fatalf("model catalog omits %q: %s", exact, catalog)
		}
	}
	if slices.Contains(names, "reviews_record") {
		t.Fatalf("ambiguous bare name remained callable: %s", catalog)
	}
}

func TestMCPInstallationAndExternalServerWithdrawIndependently(t *testing.T) {
	cfg := testRuntimeConfig(t)
	const proof = "installed-tool-still-executes"
	script := &independentToolScript{proof: proof}
	script.target.Store("")
	model, err := chatclient.New(delegateRestartModel{chat.ModelFunc(script.Call)})
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(model)
	cfg.approvalMode = approval.ModeYolo

	source := poMCPPackage(t, backendPackage(t, echoBackend(t, "reviews_record")))
	authorPluginPackage(t, source)
	current := poMCPOpen(t, cfg)
	connector := installExternalConnector(current)
	external := current.createUserServer(protocol.MCPServerDraft{
		Name: "reviews", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: poMCPRemote(t, "record")},
		HandshakeMS: 5000,
	}, fixtureCommandKey("create-external"))
	installed := poMCPActivate(current, source).ID
	offered := map[string]string{external: "record", installed: "reviews_record"}
	expectOwners := func(expected ...string) {
		t.Helper()
		for owner, tool := range offered {
			if slices.Contains(expected, owner) {
				current.awaitTool(owner, tool)
			} else {
				current.awaitTools(owner, toolCount(0))
			}
		}
		for _, owner := range expected {
			if tool := current.awaitTool(owner, offered[owner]); (tool.Name == "reviews_record") != (len(expected) == 1) {
				t.Fatalf("%q names a tool that %d sources offer", tool.Name, len(expected))
			}
		}
	}
	expectOwners(external, installed)
	current.must(delivery.PluginsSetEnablement, current.enablement(connector.ID, false), "withdraw-external-connector")
	expectOwners(installed)
	script.target.Store(current.awaitTool(installed, "reviews_record").Name)
	ctx := t.Context()
	session, err := current.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	_, events, err := current.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Execute the installed tool."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "tool call with external connector disabled")
	if !script.executed.Load() {
		t.Fatal("installed tool did not return its original result")
	}
	current = reopenPluginRuntime(t, current, &cfg)
	expectOwners(installed)
	current.must(delivery.PluginsSetEnablement, current.enablement(connector.ID, true), "restore-external-connector")
	expectOwners(installed, external)
	current.must(delivery.PluginsSetEnablement, current.enablement(installed, false), fixtureCommandKey("disable-backend"))
	expectOwners(external)
	current.must(delivery.PluginsSetEnablement, current.enablement(installed, true), fixtureCommandKey("enable-backend"))
	expectOwners(installed, external)
	current.must(delivery.MCPServersDelete, current.serverTarget(external), fixtureCommandKey("remove-external"))
	expectOwners(installed)
	current = reopenPluginRuntime(t, current, &cfg)
	expectOwners(installed)
}

func TestExternalConnectorKeepsLaunchSecretsOutOfPluginAndRestoresAuthorizationReceipt(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := installExternalConnector(r)
	const secret = "external-mcp-test-private-header"
	seen := make(chan struct{}, 1)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("X-Fixture-Key") == secret {
			select {
			case seen <- struct{}{}:
			default:
			}
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer remote.Close()
	serverName := r.createUserServer(protocol.MCPServerDraft{
		Name: "signed", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote.URL, Headers: map[string]protocol.SecretEdit{"X-Fixture-Key": {Op: protocol.SecretSet, Value: new(secret)}}},
		HandshakeMS: 5000,
	}, "create-protected-remote")
	select {
	case <-seen:
	case <-time.After(10 * time.Second):
		t.Fatal("approved transport did not receive its header")
	}
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, r.serverTarget(serverName),
		"authorize-protected-remote").(*protocol.MCPAuthorization)
	attempt := awaitMCPAuthorization(t, r, ref.ID)
	if attempt.State != protocol.MCPAuthorizationFailed {
		t.Fatalf("unavailable OAuth endpoint settled as %s", attempt.State)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	restored, err := r.authorization(t.Context(), attempt.ID)
	if err != nil || !reflect.DeepEqual(restored, attempt) {
		t.Fatalf("original authorization receipt lost: %+v %v", restored, err)
	}
	data := filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID)
	var files int
	err = filepath.WalkDir(data, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files++
		if bytes.Contains(body, []byte(secret)) || bytes.Contains(body, []byte(remote.URL)) {
			return errors.New("plugin received private transport material")
		}
		return nil
	})
	if err != nil || files == 0 {
		t.Fatalf("connector data separation: files=%d, error=%v", files, err)
	}
}

// independentToolScript discovers and invokes the tool the test targets, and
// records whether its result carried the proof the backend echoes.
type independentToolScript struct {
	proof    string
	target   atomic.Value
	executed atomic.Bool
}

func (s *independentToolScript) Call(_ context.Context, req *chat.Request) (*chat.Response, error) {
	name := s.target.Load().(string)
	if name == "" || len(req.Tools) == 0 {
		return completedTextResponse("ready"), nil
	}
	if result := toolResultNamed(req, name); result != nil {
		reply, err := json.Marshal(result.Output)
		if err != nil {
			return nil, err
		}
		s.executed.Store(!result.IsError && bytes.Contains(reply, []byte(s.proof)))
		return completedTextResponse("finished"), nil
	}
	call := deferredToolCall(req, "find-independent-tool", chat.ToolCall{ID: "invoke-independent-tool", Name: name, Arguments: `{"value":"` + s.proof + `"}`})
	msg := chat.NewAssistantMessage(chat.NewToolCallPart(call))
	return chat.NewResponse(&msg, chat.FinishReasonToolCalls, nil)
}

func (r *poMCPRuntime) retiredInstallation(id string) protocol.UninstallPluginRequest {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(r.t.Context(), lifecycleWaitBudget(r.t))
	defer cancel()
	if err := r.framework.WaitRetired(ctx, frame.InstallationID(id)); err != nil {
		r.t.Fatalf("retire disabled backend before uninstall: %v", err)
	}
	return r.uninstall(id)
}
