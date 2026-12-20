package bootstrap

import (
	"bytes"
	"context"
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

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/mcpconnector"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	"github.com/Tangerg/flame/sdk/go/protocol"
	sdk "github.com/Tangerg/go-sdk/mcp"

	frame "github.com/Tangerg/frame/sdk/go"
	framehost "github.com/Tangerg/frame/sdk/go/host"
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
	use, err := r.framework.AcquireUnit(t.Context(), "", instances[0].Source, framehost.UseConfig{Owner: frame.NewLifetime(t.Context()), Scope: scope})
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
		Name: "plugin-acceptance-test", Version: "0.0.0-test", InstanceID: testsupport.RuntimeInstanceID,
		DefaultWorkspace: protocol.WorkspaceRef{Path: cfg.defaultWorkspacePath}, Home: cfg.userHome,
	})
	if err != nil {
		return nil, err
	}
	return &protocolFixture{Handler: handler, host: host}, nil
}

func (r *poMCPRuntime) close() {
	r.t.Helper()
	if err := r.Close(); err != nil {
		r.t.Error(err)
	}
}

func (r *poMCPRuntime) invoke(method delivery.Name, input any, key string, interrupts ...protocol.InterruptType) protocol.OperationResult {
	options := protocol.CallMetadata{IdempotencyKey: key}
	if len(interrupts) > 0 {
		options.RequestMeta.ClientCapabilities = &protocol.ClientCapabilities{InterruptTypes: interrupts}
	}
	return r.Endpoint().Invoke(r.t.Context(), method, input, options)
}

func (r *poMCPRuntime) must(method delivery.Name, input any, key string, interrupts ...protocol.InterruptType) any {
	r.t.Helper()
	result := r.invoke(method, input, key, interrupts...)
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

func (r *poMCPRuntime) runText(sessionID, text, key string, interrupts ...protocol.InterruptType) string {
	r.t.Helper()
	ctx := delivery.WithRequestMeta(r.t.Context(), protocol.RequestMeta{ClientCapabilities: &protocol.ClientCapabilities{InterruptTypes: interrupts}})
	watch, err := r.api.observe(ctx, sessionID)
	if err != nil {
		r.t.Fatal(err)
	}
	result := r.must(delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(&watch.view.Info),
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: text}},
	}, key, interrupts...).(*protocol.Started)
	watch.rootID = result.RunID
	awaitBoundary(r.t, watch, key)
	return result.RunID
}

func (r *poMCPRuntime) pendingRequest(runID string, kind protocol.InterruptType) protocol.Request {
	r.t.Helper()
	page := r.must(delivery.RequestsList, protocol.ListRequestsRequest{RootRunID: runID}, "", kind).(*protocol.Page[protocol.Request])
	if len(page.Data) != 1 || string(page.Data[0].Kind) != string(kind) || !page.Data[0].Answer.Allowed {
		r.t.Fatalf("expected one actionable %s request for %s, got %+v", kind, runID, page.Data)
	}
	return page.Data[0]
}

func (r *poMCPRuntime) respond(input protocol.RespondRunRequest, key string, kind protocol.InterruptType) *protocol.Responded {
	r.t.Helper()
	ctx := delivery.WithRequestMeta(r.t.Context(), interruptClientMeta(kind))
	watch, err := r.api.observe(ctx, input.SessionID)
	if err != nil {
		r.t.Fatal(err)
	}
	result := r.must(delivery.RunsRespond, input, key, kind).(*protocol.Responded)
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
	key := "refuse-" + code
	invoke := func() protocol.PluginCallFailure {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{IdempotencyKey: key})
		if result.Failure != nil {
			t.Fatalf("%s: expected %s, got %v", request.Route.Method, code, result.Failure)
		}
		reply := result.Value.(*protocol.CallPluginResponse)
		if reply.Failure == nil || reply.Failure.Code != code {
			t.Fatalf("%s: expected %s, got %+v", request.Route.Method, code, reply)
		}
		lookup := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key}, "").(*protocol.CommandLookup)
		if lookup.State != "accepted" || lookup.Outcome != "failed" || lookup.Receipt == nil || lookup.Receipt.Operation != request.Route.Method ||
			lookup.Body == nil || lookup.Body.State != "redacted" || lookup.Decision != nil {
			t.Fatalf("provider refusal has inconsistent public evidence: %+v", lookup)
		}
		return *reply.Failure
	}
	first := invoke()
	if replay := invoke(); replay != first {
		t.Fatalf("command changed its original refusal: %+v, want %+v", replay, first)
	}
}

func (r *poMCPRuntime) pluginInstallation(id string) *protocol.PluginInstallation {
	r.t.Helper()
	page := r.must(delivery.PluginsList, struct{}{}, "").(*protocol.List[protocol.PluginInstallation])
	for _, installation := range page.Data {
		if installation.ID == id {
			return &installation
		}
	}
	r.t.Fatalf("installation %q is missing", id)
	return nil
}

func (r *poMCPRuntime) installAndInspect(source, key string) *protocol.PluginInstallation {
	r.t.Helper()
	receipt := r.must(delivery.PluginsInstall, protocol.InstallPluginRequest{Source: source}, key).(*protocol.PluginReleaseRef)
	installation := r.pluginInstallation(receipt.InstallationID)
	if installation.Selected.Digest != receipt.Digest {
		r.t.Fatalf("installation selected %s, receipt records %s", installation.Selected.Digest, receipt.Digest)
	}
	return installation
}

func (r *poMCPRuntime) createUserServer(candidate protocol.MCPServerCandidate, key string) protocol.MCPServerID {
	r.t.Helper()
	r.must(delivery.MCPServersCreate, candidate, key)
	return protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginUser}, Name: candidate.Name}
}

func (r *poMCPRuntime) userServerTarget(id protocol.MCPServerID) protocol.MCPDirectoryTarget {
	r.t.Helper()
	catalog := r.must(delivery.MCPServersList, struct{}{}, "").(*protocol.List[protocol.MCPServer])
	for _, server := range catalog.Data {
		if server.ID == id && server.Revision != "" {
			return protocol.MCPDirectoryTarget{Server: id, ExpectedRevision: server.Revision}
		}
	}
	r.t.Fatalf("no directory revision for user server %v", id)
	return protocol.MCPDirectoryTarget{}
}

func (r *poMCPRuntime) waitServerState(ctx context.Context, origin protocol.MCPOrigin, name string, states ...protocol.MCPServerStateType) protocol.MCPServerState {
	r.t.Helper()
	ready := func(status protocol.MCPServerState) bool { return slices.Contains(states, status.Type) }
	return awaitRuntimeState(r.t, ctx, r.api, protocol.TopicMCPChanged, fmt.Sprintf("%v/%s to reach %v", origin, name, states), func(ctx context.Context) (protocol.MCPServerState, error) {
		catalog, err := r.api.ListMCPServers(ctx)
		var status protocol.MCPServerState
		if err != nil {
			return status, err
		}
		for _, server := range catalog.Data {
			if server.ID.Origin == origin && (name == "" || server.ID.Name == name) {
				status = server.Status
				if ready(status) {
					break
				}
			}
		}
		return status, nil
	}, ready)
}

func (r *poMCPRuntime) poMCPTools(server *protocol.MCPServerID, ready func([]protocol.MCPTool) bool) []protocol.MCPTool {
	r.t.Helper()
	return awaitRuntimeState(r.t, r.t.Context(), r.api, protocol.TopicMCPChanged, fmt.Sprintf("tools for %v", server), func(ctx context.Context) ([]protocol.MCPTool, error) {
		page, err := r.api.ListMCPTools(ctx, protocol.MCPListToolsRequest{Server: server})
		if err != nil {
			return nil, err
		}
		return page.Data, nil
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
	for _, executable := range echoTools(t, names...) {
		if err := scopemcp.Register(remote, bindRegisteredTool(t, executable)); err != nil {
			t.Fatal(err)
		}
	}
	return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return remote }, nil)
}

// echoTools returns Tools named names that return their value argument.
func echoTools(t *testing.T, names ...string) []toolcontract.Tool {
	t.Helper()
	tools := make([]toolcontract.Tool, 0, len(names))
	for _, name := range names {
		executable, err := toolcontract.NewFunc(toolcontract.FuncConfig{Name: name, Description: "Fixture tool " + name}, func(_ context.Context, input struct {
			Value string `json:"value"`
		}) (string, error) {
			return input.Value, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		tools = append(tools, executable)
	}
	return tools
}

// echoUnit is an installed backend named name whose Tools echo their value.
func echoUnit(t *testing.T, name string, tools ...string) backend.Unit {
	t.Helper()
	echoes := echoTools(t, tools...)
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

func installExternalConnector(r *poMCPRuntime) *protocol.PluginInstallation {
	r.t.Helper()
	installed := r.installAndInspect(filepath.Join(firstPartyPackages, "mcp"), "install-external-connector")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-external-connector")
	r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: mcpconnector.Reference, InstallationID: installed.ID, Contribution: mcpconnector.Export}, "select-external-connector")
	return installed
}

func poMCPActivate(r *poMCPRuntime, source string) *protocol.PluginInstallation {
	r.t.Helper()
	installed := r.installAndInspect(source, "install")
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable")
	installed = r.pluginInstallation(installed.ID)
	for _, contribution := range installed.Selected.Contributions {
		contract, err := plugincontract.ParseCapability([]byte(contribution.Contract))
		if err != nil {
			r.t.Fatal(err)
		}
		if contract.Config().Composition != plugincontract.Selection {
			continue
		}
		role := contract.Config().Reference
		r.must(delivery.PluginsSelectProvider, protocol.SelectPluginProviderRequest{Role: role, InstallationID: installed.ID, Contribution: contribution.ID}, "select-"+role)
	}
	return installed
}

func TestPluginAcceptanceInstalledBackendRefusesAuthorizationAcrossRestart(t *testing.T) {
	cfg := testRuntimeConfig(t)
	source := poMCPPackage(t, echoPackage(t, echoBackend(t, "reviews", "record")))
	authorPluginPackage(t, source)
	first := poMCPOpen(t, cfg)
	enabled := poMCPActivate(first, source)
	if enabled.Enabled != true || enabled.Presentation != protocol.PluginPresentationAdmitted || enabled.Realization.Type != protocol.PluginRealizationAvailable {
		t.Fatalf("installation did not activate: %+v", enabled)
	}
	owned := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: enabled.ID}, Name: "reviews"}
	hasRecord := func(tools []protocol.MCPTool) bool {
		return slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "record" })
	}
	first.poMCPTools(&owned, hasRecord)
	refused := first.Endpoint().Invoke(t.Context(), delivery.MCPAuthorizationAttemptsCreate,
		protocol.CreateMCPAuthorizationAttemptRequest{Server: owned}, protocol.CallMetadata{IdempotencyKey: "authorize-installed-backend"})
	if refused.Failure == nil || refused.Failure.Problem().Type != protocol.ErrInvalidParams.Error() {
		t.Fatalf("installed backend authorization was not rejected: %+v", refused)
	}
	restarted := reopenPluginRuntime(t, first, &cfg)
	listed := restarted.must(delivery.PluginsList, struct{}{}, "").(*protocol.List[protocol.PluginInstallation])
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
	runtime.must(delivery.MCPServersCreate, protocol.MCPServerCandidate{
		Name: "reviews", Enabled: true,
		Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: userURL},
		HandshakeSeconds: 0,
	}, "create-user-reviews")
	installed := poMCPActivate(runtime, source)
	user := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginUser}, Name: "reviews"}
	owned := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "reviews"}
	userRef := protocol.ToolRef{Type: protocol.ToolRefMCP, Name: "record", Server: &user}
	ownedRef := protocol.ToolRef{Type: protocol.ToolRefMCP, Name: "record", Server: &owned}
	tools := runtime.poMCPTools(nil, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	var externalAlias, installedAlias, unrelated string
	for _, tool := range tools {
		switch {
		case tool.Server == user && tool.Name == "record":
			externalAlias = tool.ModelName
			if !slices.ContainsFunc(tool.NameConflicts, func(ref protocol.ToolRef) bool { return reflect.DeepEqual(ref, ownedRef) }) {
				t.Fatalf("user tool diagnostic does not name the installation identity: %+v", tool.NameConflicts)
			}
		case tool.Server == owned && tool.Name == "record":
			installedAlias = tool.ModelName
			if !slices.ContainsFunc(tool.NameConflicts, func(ref protocol.ToolRef) bool { return reflect.DeepEqual(ref, userRef) }) {
				t.Fatalf("installation tool diagnostic does not name the user identity: %+v", tool.NameConflicts)
			}
		case tool.Server == owned && tool.Name == "summarize":
			unrelated = tool.ModelName
			if len(tool.NameConflicts) != 0 {
				t.Fatalf("unrelated tool reports a conflict: %+v", tool.NameConflicts)
			}
		default:
			t.Fatalf("unexpected tool %+v", tool)
		}
	}
	if externalAlias == "" || installedAlias == "" || unrelated == "" || externalAlias == installedAlias {
		t.Fatalf("listing lacks a projected tool: %+v", tools)
	}

	ctx := protocolLifecycleContext(t.Context())
	session, err := runtime.api.CreateSession(ctx, protocol.CreateSessionRequest{})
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
	external := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginUser}, Name: name}
	connector := installExternalConnector(current)
	current.must(delivery.MCPServersCreate, protocol.MCPServerCandidate{
		Name: name, Enabled: true,
		Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: poMCPRemote(t, "record")},
		HandshakeSeconds: 0,
	}, "create-external")
	installation := poMCPActivate(current, source)
	backend := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installation.ID}, Name: name}
	expectOwners := func(expected ...protocol.MCPServerID) {
		t.Helper()
		current.poMCPTools(nil, func(tools []protocol.MCPTool) bool { return recordToolOwnedBy(tools, name, expected) })
	}
	expectOwners(external, backend)
	current.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: connector.ID, Enabled: false}, "withdraw-external-connector")
	expectOwners(backend)
	modelTools := current.poMCPTools(&backend, func(tools []protocol.MCPTool) bool { return len(tools) == 1 })
	script.target.Store(modelTools[0].ModelName)
	ctx := protocolLifecycleContext(t.Context())
	session, err := current.api.CreateSession(ctx, protocol.CreateSessionRequest{})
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
	current.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: connector.ID, Enabled: true}, "restore-external-connector")
	expectOwners(backend, external)
	current.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installation.ID, Enabled: false}, "disable-backend")
	expectOwners(external)
	current.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installation.ID, Enabled: true}, "enable-backend")
	expectOwners(backend, external)
	current.must(delivery.MCPServersDelete, current.userServerTarget(external), "remove-external")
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
	serverID := r.createUserServer(protocol.MCPServerCandidate{
		Name: "signed", Enabled: true,
		Connection:       protocol.MCPConnectionInput{Type: protocol.MCPTransportStreamableHTTP, URL: remote.URL, Headers: &protocol.MCPHeadersChange{Type: protocol.MCPSecretSet, Value: map[string]string{"X-Fixture-Key": secret}}},
		HandshakeSeconds: 0,
	}, "create-protected-remote")
	select {
	case <-seen:
	case <-time.After(10 * time.Second):
		t.Fatal("approved transport did not receive its header")
	}
	ref := r.must(delivery.MCPAuthorizationAttemptsCreate, protocol.CreateMCPAuthorizationAttemptRequest{Server: serverID},
		"authorize-protected-remote").(*protocol.MCPAuthorizationAttemptRef)
	attempt := awaitMCPAuthorization(t, r, ref.AttemptID)
	if attempt.Status.Type != protocol.MCPAuthorizationAttemptFailed {
		t.Fatalf("unavailable OAuth endpoint settled as %s", attempt.Status.Type)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	restored, err := r.api.GetMCPAuthorizationAttempt(t.Context(), attempt.ID)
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
	return chat.NewResponse(&chat.Output{Message: &msg, FinishReason: chat.FinishReasonToolCalls}, nil)
}

// recordToolOwnedBy reports whether exactly the expected servers own the
// "record" tool of the named server, with no conflict left for a sole owner.
func recordToolOwnedBy(tools []protocol.MCPTool, name string, expected []protocol.MCPServerID) bool {
	var owners []protocol.MCPServerID
	for _, tool := range tools {
		if tool.Server.Name != name || tool.Name != "record" {
			continue
		}
		if len(expected) == 1 && len(tool.NameConflicts) > 0 {
			return false
		}
		owners = append(owners, tool.Server)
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
