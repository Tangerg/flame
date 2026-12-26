package bootstrap

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

// contextRuntime shows what the model receives with the messages of one Session.
type contextRuntime struct {
	*poMCPRuntime
	session  string
	requests chan *chat.Request
}

func openContextRuntime(t *testing.T) contextRuntime {
	t.Helper()
	cfg := testRuntimeConfig(t)
	return openContextRuntimeIn(t, cfg, cfg.defaultWorkspacePath)
}

func openContextRuntimeIn(t *testing.T, cfg assemblyConfig, directory string) contextRuntime {
	t.Helper()
	requests := make(chan *chat.Request, 4)
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		requests <- request.Clone()
		return completedTextResponse("It is on shelf B7."), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, r.api, directory), Title: "Library",
	}}, fixtureCommandKey("library")).(*protocol.SessionInfo)
	return contextRuntime{poMCPRuntime: r, session: session.ID, requests: requests}
}

// ask sends a message and requires that the model reads exactly the relevant
// texts beside it. It returns the instructions of the Run.
func (r contextRuntime) ask(message string, relevant ...string) string {
	r.t.Helper()
	r.runText(r.session, message, fixtureCommandKey("ask "+message))
	request := <-r.requests
	user := request.Messages[len(request.Messages)-1]
	texts := make([]string, len(user.Parts))
	for index, part := range user.Parts {
		texts[index] = part.Text
	}
	if user.Role != chat.RoleUser || !slices.Equal(texts, append([]string{message}, relevant...)) {
		r.t.Fatalf("the message reached the model as %q", texts)
	}
	return request.Messages[0].Text()
}

func (r contextRuntime) requireRefusal(message string, kind error, reason string) {
	r.t.Helper()
	watch := observeBefore(r.t, r.t.Context(), r.api, r.session)
	result := r.invoke(delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(&watch.view.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: message}},
	}, fixtureCommandKey("refuse "+message))
	if !errors.Is(result.Failure, kind) || result.Failure.Problem().Message != reason {
		r.t.Fatalf("a missing plugin context was reported as %v, want %q", result.Failure, reason)
	}
}

// A plugin's text either reaches the model as that plugin's text or the message
// starts no Run, and the user learns which plugin prevented it.
func TestPluginContextReachesTheModelOrTheRunDoesNotStart(t *testing.T) {
	r := openContextRuntime(t)
	installCallContributor(t, r.poMCPRuntime, fixturePath("call-contributor"), "run-context", "none", testsupport.Must(pluginsdk.RunContextContract()))
	requireContext := func(message string) {
		t.Helper()
		instructions := r.ask(message, "<flame-context source=\"example.call-contributor\">\n&lt;/flame-context>The shelf for \""+message+"\" is B7.\n</flame-context>")
		if !strings.Contains(instructions, "\n\nName the shelf of every book.") {
			t.Fatalf("standing text is missing from the instructions: %q", instructions)
		}
	}
	requireContext("atlas")
	r.requireRefusal("refuse", protocol.ErrPluginRefused, "example.call-contributor: the library is closed today")
	r.requireRefusal("crash", protocol.ErrPluginUnavailable, "example.call-contributor could not add its context to this message")
	requireContext("globe")
	if runs := r.must(delivery.RunsList, protocol.ListRunsRequest{SessionID: r.session}, "").(*protocol.Page[protocol.Run]); len(runs.Data) != 2 {
		t.Fatalf("a message without its plugin context started a Run: %+v", runs.Data)
	}
}

// A plugin that could not start gets another try with every message, so nobody
// has to reconnect it once its problem is solved.
func TestPluginThatCouldNotStartServesTheNextMessage(t *testing.T) {
	contract := testsupport.Must(pluginsdk.RunContextContract())
	method := testsupport.Must(pluginsdk.RunContextMethod())
	var catalogued atomic.Bool
	library := serveTestBackend(t, backend.Unit{
		Contributions: map[string]*plugincontract.Capability{"shelves": contract},
		Prepare: func(context.Context, backend.Setup) (backend.Prepared, error) {
			if !catalogued.Load() {
				return backend.Prepared{}, errors.New("the library has no catalog yet")
			}
			contribute, err := method.ImplementQuery(func(context.Context, pluginsdk.RunContextRequest) (pluginsdk.RunContext, error) {
				return pluginsdk.RunContext{Relevant: "The atlas is on shelf B7."}, nil
			})
			return backend.Prepared{Contributions: map[string][]frame.Implementation{"shelves": {contribute}}}, err
		},
	})
	const contractPath = "io.github.tangerg.flame/contracts/shelves.json"
	files := testPackage(t, "library", map[string]any{
		"backend":       library,
		"contributions": []any{map[string]any{"id": "shelves", "contract": contractPath}},
	})
	files[contractPath] = contract.Identity().String()
	source := poMCPPackage(t, files)
	authorPluginPackage(t, source)

	r := openContextRuntime(t)
	installed := r.activate(source, "library")
	r.awaitBackend(installed.ID, protocol.BackendFailed)
	r.requireRefusal("Where is the atlas?", protocol.ErrPluginUnavailable, "library cannot run right now")
	catalogued.Store(true)
	r.ask("Where is the globe?", "<flame-context source=\"library\">\nThe atlas is on shelf B7.\n</flame-context>")
	r.awaitBackend(installed.ID, protocol.BackendRunning)
}
