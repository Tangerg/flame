package bootstrap

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
)

const (
	travelServer = "travel"
	travelTool   = "book"
)

var travelForm = sdk.ElicitParams{
	Mode: "form", Message: "A few details for the hotel.",
	RequestedSchema: jsontext.Value(`{
		"type": "object",
		"required": ["city", "nights", "breakfast"],
		"properties": {
			"breakfast": {"type": "boolean", "title": "Breakfast"},
			"city": {"type": "string", "title": "City", "oneOf": [{"const": "par", "title": "Paris"}, {"const": "rom", "title": "Rome"}]},
			"email": {"type": "string", "format": "email", "description": "Where the receipt goes."},
			"extras": {"type": "array", "items": {"type": "string", "enum": ["sauna", "bike"]}},
			"nights": {"type": "integer", "title": "Nights", "minimum": 1, "maximum": 14, "default": 2}
		}
	}`),
}

// travelAgency is a server whose only Tool books what the user answers. Before
// 2026-07-28 a server asks while the call runs, and since then in place of its
// result.
func travelAgency() map[string]*sdk.Server {
	answered := func(reply *sdk.ElicitResult) (*sdk.CallToolResult, error) {
		text, err := json.Marshal(map[string]any{"action": reply.Action, "content": reply.Content}, json.Deterministic(true))
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(text)}}}, err
	}
	earlier := sdk.NewServer(&sdk.Implementation{Name: travelServer}, &sdk.ServerOptions{SupportedProtocolVersions: []string{"2025-11-25"}})
	current := sdk.NewServer(&sdk.Implementation{Name: travelServer}, nil)
	tool := &sdk.Tool{Name: travelTool, InputSchema: jsontext.Value(`{"type":"object"}`)}
	earlier.AddTool(tool, func(ctx context.Context, request *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		reply, err := request.Session.Elicit(ctx, &travelForm)
		if err != nil {
			return nil, err
		}
		return answered(reply)
	})
	current.AddTool(tool, func(_ context.Context, request *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		if reply, given := request.Params.InputResponses["stay"].(*sdk.ElicitResult); given && request.Params.RequestState == "searched" {
			return answered(reply)
		}
		return &sdk.CallToolResult{RequestState: "searched", InputRequests: sdk.InputRequestMap{"stay": &travelForm}}, nil
	})
	return map[string]*sdk.Server{"earlier protocol": earlier, "current protocol": current}
}

// hesitantAgency is a server of the earlier protocol whose Tool runs a function
// before and after it asks.
func hesitantAgency(before, after func(context.Context)) *sdk.Server {
	remote := sdk.NewServer(&sdk.Implementation{Name: travelServer}, &sdk.ServerOptions{SupportedProtocolVersions: []string{"2025-11-25"}})
	remote.AddTool(&sdk.Tool{Name: travelTool, InputSchema: jsontext.Value(`{"type":"object"}`)}, func(ctx context.Context, request *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		before(ctx)
		defer after(ctx)
		_, err := request.Session.Elicit(ctx, &travelForm)
		return nil, err
	})
	return remote
}

// together lets a number of calls go on at the same time.
func together(calls int32) func(context.Context) {
	var arrived atomic.Int32
	complete := make(chan struct{})
	return func(ctx context.Context) {
		if arrived.Add(1) == calls {
			close(complete)
		}
		select {
		case <-complete:
		case <-ctx.Done():
		}
	}
}

// travelModel books as often as the user writes and remembers what it read.
type travelModel struct {
	mu    sync.Mutex
	calls int
	read  []chat.ToolResult
}

func (m *travelModel) results() []chat.ToolResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.read
}

func (m *travelModel) respond(_ context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) == 0 {
		return completedTextResponse("title"), nil
	}
	const name = travelServer + "_" + travelTool
	wanted := 0
	for _, message := range request.Messages {
		if message.Role == chat.RoleUser && strings.Contains(message.Text(), "Book a") {
			wanted++
		}
	}
	booked := slices.DeleteFunc(clonedToolResults(request.Messages), func(result chat.ToolResult) bool { return result.Name != name })
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(booked) == wanted {
		m.read = append(m.read, booked[wanted-1])
		return completedTextResponse("booked"), nil
	}
	m.calls++
	id := fmt.Sprintf("call-%d", m.calls)
	return toolCallResponse(deferredToolCall(request, id, chat.ToolCall{ID: id, Name: name, Arguments: `{}`})), nil
}

// openTravelRuntime connects remote. A model without facts is one that nobody
// published.
func openTravelRuntime(t *testing.T, remote *sdk.Server, facts *catalog.Model) (*poMCPRuntime, *assemblyConfig, *travelModel) {
	t.Helper()
	transport := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return remote }, nil))
	t.Cleanup(transport.Close)
	model := &travelModel{}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = scriptedProviders{model: chat.ModelFunc(model.respond), facts: facts}
	cfg.approvalMode = approval.ModeYolo
	runtime := poMCPOpen(t, cfg)
	installExternalConnector(runtime)
	runtime.awaitTool(runtime.createUserServer(protocol.MCPServerDraft{
		Name: travelServer, Enabled: true, HandshakeMS: 5000,
		Connection: protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: transport.URL},
	}, fixtureCommandKey("add-travel")), travelTool)
	return runtime, &cfg, model
}

func (r *poMCPRuntime) travelSession(label string) string {
	r.t.Helper()
	return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: label}}, fixtureCommandKey("travel-"+label)).(*protocol.SessionInfo).ID
}

func (r *poMCPRuntime) requireCompleted(runID string) {
	r.t.Helper()
	finished := r.must(delivery.RunsGet, getRunRequest(r.t, r.api, runID), "").(*protocol.RunDetail)
	if finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		r.t.Fatalf("Run = %+v", finished.Run)
	}
}

func TestAnMCPServerAsksTheUserAndGoesOnWithTheAnswer(t *testing.T) {
	for name, remote := range travelAgency() {
		t.Run(name, func(t *testing.T) {
			runtime, _, model := openTravelRuntime(t, remote, nil)
			sessionID := runtime.travelSession("trip")
			runID := runtime.runText(sessionID, "Book a hotel.", fixtureCommandKey("book"))
			asked := runtime.pendingRequest(runID, protocol.RequestQuestion)
			want := protocol.RequestOptions{
				Asker: &question.Asker{Name: travelServer, Message: "A few details for the hotel."},
				Fields: []question.Field{
					{Prompt: "City", Kind: question.Single, Choices: []question.Choice{{Label: "Paris"}, {Label: "Rome"}}, Required: true},
					{Prompt: "Nights", Kind: question.Text, Format: question.Integer, Required: true, Minimum: new(1.0), Maximum: new(14.0), Proposed: &question.Value{Text: "2"}},
					{Prompt: "Breakfast", Kind: question.Confirm, Required: true},
					{Prompt: "email", Description: "Where the receipt goes.", Kind: question.Text, Format: question.Email},
					{Prompt: "extras", Kind: question.Multi, Choices: []question.Choice{{Label: "sauna"}, {Label: "bike"}}},
				},
			}
			if !reflect.DeepEqual(asked.Options, want) {
				t.Fatalf("asked %+v, want %+v", asked.Options, want)
			}
			answer := func(request protocol.Request, city, nights, email string) protocol.RespondRunRequest {
				response := decision(request, protocol.DecisionAnswer)
				response.Answers[0].Values = []question.Value{{Chosen: []string{city}}, {Text: nights}, {Chosen: []string{question.Yes}}, {Text: email}, {Chosen: []string{"bike"}}}
				return response
			}
			for index, refused := range []protocol.RespondRunRequest{
				answer(asked, "Berlin", "3", ""), answer(asked, "Paris", "a few", ""), answer(asked, "Paris", "15", ""), answer(asked, "Paris", "3", "nobody"),
			} {
				runtime.mustFail(delivery.RunsRespond, refused, fixtureCommandKey(fmt.Sprintf("refused-%d", index)), protocol.ErrAnswerInvalid)
			}
			runtime.respond(answer(asked, "Paris", "3", ""), fixtureCommandKey("answer"))
			runtime.requireCompleted(runID)

			declinedRun := runtime.runText(sessionID, "Book another one.", fixtureCommandKey("book-again"))
			runtime.respond(decision(runtime.pendingRequest(declinedRun, protocol.RequestQuestion), protocol.DecisionDecline), fixtureCommandKey("decline"))
			runtime.requireCompleted(declinedRun)

			results := model.results()
			for index, want := range []string{
				`{"action":"accept","content":{"breakfast":true,"city":"par","extras":["bike"],"nights":3}}`,
				`{"action":"decline","content":{}}`,
			} {
				if len(results) <= index {
					t.Fatalf("the model read %d results", len(results))
				}
				if text, _ := results[index].Output.Text(); text != want || results[index].IsError {
					t.Errorf("result %d = %q (error %t), want %q", index, text, results[index].IsError, want)
				}
			}
		})
	}
}

func TestAnMCPCallEndsUnfinishedWhenItsServerIsGoneBeforeTheAnswer(t *testing.T) {
	for name, lose := range map[string]func(*poMCPRuntime, *assemblyConfig) *poMCPRuntime{
		"restarted": func(r *poMCPRuntime, cfg *assemblyConfig) *poMCPRuntime {
			restarted := reopenPluginRuntime(r.t, r, cfg)
			restarted.awaitTool(travelServer, travelTool)
			return restarted
		},
		"turned off": func(r *poMCPRuntime, _ *assemblyConfig) *poMCPRuntime {
			r.must(delivery.MCPServersUpdate, protocol.UpdateMCPServerRequest{MCPServerTarget: r.serverTarget(travelServer), Enabled: new(false)}, fixtureCommandKey("turn-off"))
			r.waitServerState(r.t.Context(), travelServer, protocol.MCPServerDisabled)
			return r
		},
	} {
		t.Run(name, func(t *testing.T) {
			runtime, cfg, model := openTravelRuntime(t, travelAgency()["earlier protocol"], nil)
			runID := runtime.runText(runtime.travelSession("trip"), "Book a hotel.", fixtureCommandKey("book"))
			asked := runtime.pendingRequest(runID, protocol.RequestQuestion)
			runtime = lose(runtime, cfg)
			response := decision(runtime.pendingRequest(runID, protocol.RequestQuestion), protocol.DecisionDecline)
			if response.Answers[0].RequestID != asked.ID {
				t.Fatalf("the question changed: %+v", response)
			}
			runtime.respond(response, fixtureCommandKey("answer-late"))
			runtime.requireCompleted(runID)
			results := model.results()
			if len(results) != 1 || !results[0].IsError {
				t.Fatalf("the model read %+v", results)
			}
			if text, _ := results[0].Output.Text(); !strings.Contains(text, "The call did not finish") {
				t.Fatalf("the model read %q", text)
			}
		})
	}
}

func TestStoppingARunEndsTheMCPCallThatWaitsForTheUser(t *testing.T) {
	var isCancelled bool
	ended := make(chan struct{})
	runtime, _, _ := openTravelRuntime(t, hesitantAgency(func(context.Context) {}, func(ctx context.Context) {
		isCancelled = ctx.Err() != nil
		close(ended)
	}), nil)
	runID := runtime.runText(runtime.travelSession("trip"), "Book a hotel.", fixtureCommandKey("book"))
	runtime.pendingRequest(runID, protocol.RequestQuestion)
	runtime.must(delivery.RunsCancel, cancelRequest(t, runtime.api, runID, ""), fixtureCommandKey("stop"))
	waitForSignal(t, ended, "the question of the server to end")
	if !isCancelled {
		t.Fatal("the server got a reply to its question before it heard that its call is cancelled")
	}
}

func TestAnMCPServerThatIsTurnedOffHearsThatItCannotAsk(t *testing.T) {
	called, ask := make(chan struct{}), make(chan struct{})
	runtime, _, model := openTravelRuntime(t, hesitantAgency(func(context.Context) {
		close(called)
		<-ask
	}, func(context.Context) {}), nil)
	run := runtime.startText(runtime.travelSession("trip"), "Book a hotel.", fixtureCommandKey("book"))
	waitForSignal(t, called, "the call")
	turnedOff := make(chan struct{})
	go func() {
		defer close(turnedOff)
		runtime.must(delivery.MCPServersUpdate, protocol.UpdateMCPServerRequest{MCPServerTarget: runtime.serverTarget(travelServer), Enabled: new(false)}, fixtureCommandKey("turn-off"))
	}()
	runtime.waitServerState(t.Context(), travelServer, protocol.MCPServerDisabled)
	close(ask)
	awaitBoundary(t, run, "the Run to end")
	waitForSignal(t, turnedOff, "the server to be off")
	runtime.requireCompleted(run.rootID)
	if results := model.results(); len(results) != 1 || !results[0].IsError {
		t.Fatalf("the model read %+v", results)
	}
}

func TestAnMCPQuestionThatCouldBelongToTwoSessionsReachesNeither(t *testing.T) {
	runtime, _, model := openTravelRuntime(t, hesitantAgency(together(2), together(2)), nil)
	first := runtime.startText(runtime.travelSession("first"), "Book a hotel.", fixtureCommandKey("book-first"))
	second := runtime.startText(runtime.travelSession("second"), "Book a hotel.", fixtureCommandKey("book-second"))
	for _, watch := range []*sessionObservation{first, second} {
		awaitBoundary(t, watch, "both calls to end")
		runtime.requireCompleted(watch.rootID)
	}
	results := model.results()
	if len(results) != 2 || !results[0].IsError || !results[1].IsError {
		t.Fatalf("the model read %+v", results)
	}
}
