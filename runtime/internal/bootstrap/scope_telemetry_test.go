package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestRunTelemetryRetainsTheCommittedScopeExit(t *testing.T) {
	observer := &heldScopeObservation{
		started: make(chan struct{}), resume: make(chan struct{}),
		ended: make(chan sdktrace.ReadOnlySpan, 1),
	}
	resumeObserver := sync.OnceFunc(func() { close(observer.resume) })
	observeSpans(t, observer)

	release := make(chan struct{})
	releaseModel := sync.OnceFunc(func() { close(release) })
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, req *chat.Request) (*chat.Response, error) {
		select {
		case <-release:
			return newReplyStub("Finished.").Call(ctx, req)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})}
	cfg := testRuntimeConfig(t)
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	runtime := poMCPOpen(t, cfg)
	t.Cleanup(resumeObserver)
	t.Cleanup(releaseModel)
	ctx := t.Context()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "observe durable exit"}})
	if err != nil {
		t.Fatal(err)
	}
	started, stream, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Complete the Run."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	events := stream
	waitForSignal(t, observer.started, "the live Scope process span")
	releaseModel()
	awaitBoundary(t, events, "Run completion while telemetry is held")
	completed, err := runtime.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || completed.Run.Outcome == nil || completed.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("the Run did not commit its completion: %+v, %v", completed, err)
	}
	resumeObserver()
	waiting, cancel := context.WithTimeout(ctx, lifecycleWaitBudget(t))
	defer cancel()
	select {
	case span := <-observer.ended:
		for _, attr := range span.Attributes() {
			if attr.Key == "agent.process.status" && attr.Value.AsString() == "completed" {
				return
			}
		}
		t.Fatalf("the live Scope process span lost its committed exit: status %+v, attributes %v", span.Status(), span.Attributes())
	case <-waiting.Done():
		t.Fatal("the live Scope process span did not finish")
	}
}

func TestModelCallThroughAPluginIsTracedByRuntime(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	observeSpans(t, recorder)
	upstream := httptest.NewServer(http.HandlerFunc(serveCompletedResponses))
	t.Cleanup(upstream.Close)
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
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "observe the model call"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	r.runText(session.ID, "Finish this run.", fixtureCommandKey("start"))
	var calls []string
	for _, span := range recorder.Ended() {
		if span.InstrumentationScope().Name == "github.com/Tangerg/scope/otel/chat" {
			calls = append(calls, span.Name())
		}
	}
	if !slices.Equal(calls, []string{"chat " + completedResponsesModel}) {
		t.Fatalf("model calls traced by Runtime = %q", calls)
	}
}

func observeSpans(t *testing.T, observer sdktrace.SpanProcessor) {
	t.Helper()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(observer))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tracer)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		if err := tracer.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
}

type heldScopeObservation struct {
	once    sync.Once
	started chan struct{}
	resume  chan struct{}
	ended   chan sdktrace.ReadOnlySpan
}

func (o *heldScopeObservation) OnStart(_ context.Context, span sdktrace.ReadWriteSpan) {
	if isScopeProcessSpan(span) {
		o.once.Do(func() {
			close(o.started)
			<-o.resume
		})
	}
}

func (o *heldScopeObservation) OnEnd(span sdktrace.ReadOnlySpan) {
	if isScopeProcessSpan(span) {
		o.ended <- span
	}
}

func (*heldScopeObservation) Shutdown(context.Context) error   { return nil }
func (*heldScopeObservation) ForceFlush(context.Context) error { return nil }

func isScopeProcessSpan(span sdktrace.ReadOnlySpan) bool {
	return span.InstrumentationScope().Name == "github.com/Tangerg/scope/otel/agent" &&
		strings.HasPrefix(span.Name(), "invoke_agent ")
}
