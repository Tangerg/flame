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
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"
	"github.com/Tangerg/flame/sdk/go/protocol"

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
		_, backendUnit := backend.UnitName(instance.Source.UnitID)
		return !backendUnit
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
	if len(page.Data) != 1 || page.Data[0].Kind != kind || !page.Data[0].Answer.Allowed {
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
	return protocol.RespondRunRequest{SessionKey: request.SessionKey, RootRunID: request.RootRunID, Condition: request.Answer.Condition.Token, Answers: []protocol.Answer{{RequestID: request.ID, Decision: choice}}}
}

func replyTo(request protocol.Request, text string) protocol.RespondRunRequest {
	response := decision(request, protocol.DecisionAnswer)
	field := request.Options.Fields[0]
	value := protocol.Value{FieldID: field.ID}
	if field.Kind == protocol.FieldText {
		value.Text = new(text)
	} else {
		for _, option := range field.Choices {
			if option.Label == text {
				value.ChoiceID = option.ID
				break
			}
		}
		if value.ChoiceID == "" {
			value.CustomText = new(text)
		}
	}
	response.Answers[0].Values = []protocol.Value{value}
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

func installedServerKey(installation, name string) string {
	origin := testsupport.Must(mcpserver.InstallationOrigin(testsupport.Must(identity.ParseInstallation(installation))))
	return testsupport.Must(mcpserver.NewID(origin, testsupport.ServerName(name))).Key()
}

func userServerKey(name string) string {
	return testsupport.Must(mcpserver.NewID(mcpserver.UserOrigin(), testsupport.ServerName(name))).Key()
}

func (r *poMCPRuntime) createUserServer(candidate protocol.MCPServerDraft, key string) string {
	r.t.Helper()
	return r.must(delivery.MCPServersCreate, candidate, key).(*protocol.MCPServer).ID
}

func (r *poMCPRuntime) serverTarget(id string) protocol.MCPServerTarget {
	r.t.Helper()
	catalog := r.must(delivery.MCPServersList, protocol.ListMCPServersRequest{ServerID: id}, "").(*protocol.Page[protocol.MCPServer])
	if len(catalog.Data) != 1 || catalog.Data[0].ID != id || catalog.Data[0].Version == "" {
		r.t.Fatalf("no unique version for server %v: %+v", id, catalog.Data)
	}
	return protocol.MCPServerTarget{ServerID: id, Version: catalog.Data[0].Version}
}

func (r *poMCPRuntime) authorization(ctx context.Context, id string) (*protocol.MCPAuthorization, error) {
	detail, err := r.api.query[*protocol.MCPAuthDetail](ctx, "mcp.authorization", protocol.MCPAuthorizationRequest{AttemptID: id})
	if err != nil {
		return nil, err
	}
	return &detail.Attempt, nil
}

func (r *poMCPRuntime) waitServerState(ctx context.Context, id string, states ...protocol.MCPServerState) protocol.MCPServer {
	r.t.Helper()
	return r.waitServer(ctx, protocol.ListMCPServersRequest{ServerID: id}, fmt.Sprintf("%s to reach %v", id, states), func(server protocol.MCPServer) bool {
		return server.ID == id && slices.Contains(states, server.State)
	})
}

func (r *poMCPRuntime) waitServer(ctx context.Context, query protocol.ListMCPServersRequest, expectation string, match func(protocol.MCPServer) bool) protocol.MCPServer {
	r.t.Helper()
	return awaitRuntimeState(r.t, ctx, r.api, protocol.Topic{Name: protocol.TopicMCP}, expectation, func(ctx context.Context) (protocol.MCPServer, error) {
		query := query
		for {
			catalog, err := r.api.query[*protocol.Page[protocol.MCPServer]](ctx, "mcp.servers", query)
			if err != nil {
				return protocol.MCPServer{}, err
			}
			for _, server := range catalog.Data {
				if match(server) {
					return server, nil
				}
			}
			if catalog.NextCursor == "" {
				return protocol.MCPServer{}, nil
			}
			query.Cursor = catalog.NextCursor
		}
	}, match)
}

func (r *poMCPRuntime) poMCPTools(server *string, ready func([]protocol.MCPTool) bool) []protocol.MCPTool {
	r.t.Helper()
	return awaitRuntimeState(r.t, r.t.Context(), r.api, protocol.Topic{Name: protocol.TopicMCP}, fmt.Sprintf("tools for %v", server), func(ctx context.Context) ([]protocol.MCPTool, error) {
		var query protocol.ListMCPToolsRequest
		if server != nil {
			query.ServerID = *server
		}
		var tools []protocol.MCPTool
		for {
			page, err := r.api.query[*protocol.Page[protocol.MCPTool]](ctx, "mcp.tools", query)
			if err != nil {
				return nil, err
			}
			tools = append(tools, page.Data...)
			if page.NextCursor == "" {
				return tools, nil
			}
			query.Cursor = page.NextCursor
		}
	}, ready)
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

// echoUnit is an installed backend named name whose Tools echo their value.
func echoUnit(t *testing.T, name string, tools ...string) backend.Unit {
	t.Helper()
	echoes := make([]pluginsdk.Tool, 0, len(tools))
	for _, tool := range tools {
		echoes = append(echoes, valueTool(tool, func(value string) string { return value }))
	}
	return backend.Unit{Name: name, Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
		return backend.Prepared{ToolSummary: "Fixture tools that echo their value.", Tools: echoes}, nil
	}}
}

func echoBackend(t *testing.T, name string, tools ...string) map[string]any {
	t.Helper()
	return serveTestBackend(t, echoUnit(t, name, tools...))
}

// echoPackage returns the files of a package that installs backends.
func echoPackage(t *testing.T, backends ...map[string]any) map[string]string {
	t.Helper()
	return testPackage(t, "review-package", map[string]any{"managedBackends": backends})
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

func TestPluginAcceptanceInstalledBackendRefusesAuthorizationAcrossRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	source := poMCPPackage(t, echoPackage(t, echoBackend(t, "reviews", "record")))
	authorPluginPackage(t, source)
	first := poMCPOpen(t, cfg)
	enabled := poMCPActivate(first, source)
	if enabled.Enabled != true || enabled.Presentation != protocol.PluginPresentationAdmitted || enabled.Realization != protocol.PluginRealizationAvailable {
		t.Fatalf("installation did not activate: %+v", enabled)
	}
	owned := installedServerKey(enabled.ID, "reviews")
	hasRecord := func(tools []protocol.MCPTool) bool {
		return slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "record" })
	}
	first.poMCPTools(&owned, hasRecord)
	refused := first.Endpoint().Invoke(t.Context(), delivery.MCPAuthorizationAttemptsCreate,
		first.serverTarget(owned), protocol.CommandOptions{IdempotencyKey: "authorize-installed-backend"})
	if refused.Failure == nil || refused.Failure.Problem().Code != protocol.ErrAuthUnsupported.Error() {
		t.Fatalf("installed backend authorization was not rejected: %+v", refused)
	}
	restarted := reopenPluginRuntime(t, first, &cfg)
	listed := restarted.must(delivery.PluginsList, protocol.ListPluginsRequest{}, "").(*protocol.Page[protocol.PluginInstallation])
	if len(listed.Data) != 1 {
		t.Fatalf("restart lost the installation: %+v", listed.Data)
	}
	cold := listed.Data[0]
	if cold.ID != enabled.ID || cold.Enabled != true || cold.Presentation != protocol.PluginPresentationAdmitted || cold.Selected.Digest != enabled.Selected.Digest {
		t.Fatalf("restart changed the installation: %+v, want %+v", cold, enabled)
	}
	restarted.poMCPTools(&owned, hasRecord)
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
	source := poMCPPackage(t, echoPackage(t, echoBackend(t, "reviews", "record", "summarize")))
	authorPluginPackage(t, source)
	runtime := poMCPOpen(t, cfg)
	installExternalConnector(runtime)
	runtime.must(delivery.MCPServersCreate, protocol.MCPServerDraft{
		Name: "reviews", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: userURL},
		HandshakeMS: 5000,
	}, fixtureCommandKey("create-user-reviews"))
	installed := poMCPActivate(runtime, source)
	user := userServerKey("reviews")
	owned := installedServerKey(installed.ID, "reviews")
	conflict := func(id string) func(protocol.ToolID) bool {
		return func(ref protocol.ToolID) bool {
			return ref.Origin == protocol.ToolMCP && ref.Name == "record" && ref.ServerID == id && ref.Version != "" && ref.Fingerprint != ""
		}
	}
	tools := runtime.poMCPTools(nil, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	var externalAlias, installedAlias, unrelated string
	for _, tool := range tools {
		switch {
		case tool.ServerID == user && tool.Name == "record":
			externalAlias = tool.ModelName
			if !slices.ContainsFunc(tool.Conflicts, conflict(owned)) {
				t.Fatalf("user tool diagnostic does not name the installation identity: %+v", tool.Conflicts)
			}
		case tool.ServerID == owned && tool.Name == "record":
			installedAlias = tool.ModelName
			if !slices.ContainsFunc(tool.Conflicts, conflict(user)) {
				t.Fatalf("installation tool diagnostic does not name the user identity: %+v", tool.Conflicts)
			}
		case tool.ServerID == owned && tool.Name == "summarize":
			unrelated = tool.ModelName
			if len(tool.Conflicts) != 0 {
				t.Fatalf("unrelated tool reports a conflict: %+v", tool.Conflicts)
			}
		default:
			t.Fatalf("unexpected tool %+v", tool)
		}
	}
	if externalAlias == "" || installedAlias == "" || unrelated == "" || externalAlias == installedAlias {
		t.Fatalf("listing lacks a projected tool: %+v", tools)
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

	const name = "reviews"
	source := poMCPPackage(t, echoPackage(t, echoBackend(t, name, "record")))
	authorPluginPackage(t, source)
	current := poMCPOpen(t, cfg)
	external := userServerKey(name)
	connector := installExternalConnector(current)
	current.must(delivery.MCPServersCreate, protocol.MCPServerDraft{
		Name: name, Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: poMCPRemote(t, "record")},
		HandshakeMS: 5000,
	}, fixtureCommandKey("create-external"))
	installation := poMCPActivate(current, source)
	backend := installedServerKey(installation.ID, name)
	expectOwners := func(expected ...string) {
		t.Helper()
		current.poMCPTools(nil, func(tools []protocol.MCPTool) bool { return recordToolOwnedBy(tools, expected) })
	}
	expectOwners(external, backend)
	current.must(delivery.PluginsSetEnablement, current.enablement(connector.ID, false), "withdraw-external-connector")
	expectOwners(backend)
	modelTools := current.poMCPTools(&backend, func(tools []protocol.MCPTool) bool { return len(tools) == 1 })
	script.target.Store(modelTools[0].ModelName)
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
	expectOwners(backend)
	current.must(delivery.PluginsSetEnablement, current.enablement(connector.ID, true), "restore-external-connector")
	expectOwners(backend, external)
	current.must(delivery.PluginsSetEnablement, current.enablement(installation.ID, false), fixtureCommandKey("disable-backend"))
	expectOwners(external)
	current.must(delivery.PluginsSetEnablement, current.enablement(installation.ID, true), fixtureCommandKey("enable-backend"))
	expectOwners(backend, external)
	current.must(delivery.MCPServersDelete, current.serverTarget(external), fixtureCommandKey("remove-external"))
	expectOwners(backend)
	current = reopenPluginRuntime(t, current, &cfg)
	expectOwners(backend)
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
	serverID := r.createUserServer(protocol.MCPServerDraft{
		Name: "signed", Enabled: true,
		Connection:  protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: remote.URL, Headers: map[string]protocol.SecretEdit{"X-Fixture-Key": {Op: protocol.SecretSet, Value: new(secret)}}},
		HandshakeMS: 5000,
	}, "create-protected-remote")
	select {
	case <-seen:
	case <-time.After(10 * time.Second):
		t.Fatal("approved transport did not receive its header")
	}
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, r.serverTarget(serverID),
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

// recordToolOwnedBy reports whether exactly the expected servers own the
// "record" tool with no conflict left for a sole owner.
func recordToolOwnedBy(tools []protocol.MCPTool, expected []string) bool {
	var owners []string
	for _, tool := range tools {
		if tool.Name != "record" {
			continue
		}
		if len(expected) == 1 && len(tool.Conflicts) > 0 {
			return false
		}
		owners = append(owners, tool.ServerID)
	}
	if len(owners) != len(expected) {
		return false
	}
	for _, owner := range expected {
		if !slices.Contains(owners, owner) {
			return false
		}
	}
	return true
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
