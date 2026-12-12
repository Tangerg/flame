package bootstrap

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/delivery/dispatch"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runevent"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/go-sdk/jsonrpc"
	"github.com/Tangerg/scope/core/chat"
)

func TestRemoteRunOpeningRedeliversOnlyTheOriginalReceipt(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	model := newLifecycleModel()
	close(model.releaseFirstCall)
	close(model.releaseResumedCall)
	host, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	discovery, err := api.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client, _ := connectRunObserver(t, host, discovery.ServerInfo)
	options := protocol.CommandOptions{
		IdempotencyNamespace: discovery.Capabilities.Limits.Idempotency.Namespace,
		RequestMeta: protocol.RequestMeta{ClientCapabilities: &protocol.ClientCapabilities{
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion},
		}},
		IdempotencyKey: "opening-receipt-session",
	}
	session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{}, options)
	if err != nil {
		t.Fatal(err)
	}
	start := protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "ask one question"}},
	}
	options.IdempotencyKey = "original-start-receipt"
	started, original, err := client.StartRun(ctx, start, options)
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(original), "original Start")
	startReceipt, replayedStart, err := client.StartRun(ctx, start, options)
	if err != nil || !reflect.DeepEqual(startReceipt, started) {
		t.Fatalf("Start redelivery changed its receipt: %+v, %v", startReceipt, err)
	}
	assertReceiptOnly := func(name string, events iter.Seq2[protocol.RunEvent, error]) {
		t.Helper()
		if events != nil {
			for event, err := range events {
				t.Errorf("redelivered %s fabricated an observation: %+v, %v", name, event, err)
			}
			t.Errorf("redelivered %s attached a stream", name)
		}
	}
	assertReceiptOnly("Start", replayedStart)
	callOptions := protocol.CallOptions{RequestMeta: options.RequestMeta}
	pending, err := client.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID}, callOptions)
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("parked question = %+v, %v", pending, err)
	}
	resume := protocol.ResumeRunRequest{
		RunID: started.RunID,
		Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "continue with this context"}},
		Responses: []protocol.InterruptResponse{{
			ItemID:   pending.Data[0].Interrupts[0].ItemID,
			Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"yes"}}},
		}},
	}
	options.IdempotencyKey = "original-resume-receipt"
	resumed, original, err := client.ResumeRun(ctx, resume, options)
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(original), "original Resume")
	resumeReceipt, replayedResume, err := client.ResumeRun(ctx, resume, options)
	if err != nil || !reflect.DeepEqual(resumeReceipt, resumed) {
		t.Fatalf("Resume redelivery changed its receipt: %+v, %v", resumeReceipt, err)
	}
	assertReceiptOnly("Resume", replayedResume)
	finished, err := client.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID}, callOptions)
	if err != nil || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed || model.calls.Load() != 2 {
		t.Fatalf("Run after redelivery = %+v, model calls = %d, error = %v", finished, model.calls.Load(), err)
	}
}

func TestRemoteRunStreamRejectsAChildUsingTheRootSegment(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	var calls atomic.Int32
	model := delegateRestartModel{chat.ModelFunc(completeAllDelegatesScript{calls: &calls}.Call)}
	host, api, _ := openProtocolRuntimeWithStores(t, model)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})

	discovery, err := api.Discover(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	client := connectBufferedRunObserver(t, host, discovery.ServerInfo, 0, misrouteRootTerminal)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	metadata := protocol.RequestMeta{ClientCapabilities: &protocol.ClientCapabilities{
		Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
	}}
	options := protocol.CallOptions{RequestMeta: metadata}
	namespace := discovery.Capabilities.Limits.Idempotency.Namespace
	session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Remote Run stream root"},
		protocol.CommandOptions{RequestMeta: metadata, IdempotencyKey: "root-stream-session", IdempotencyNamespace: namespace})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := client.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "delegate both tasks"}},
	}, protocol.CommandOptions{RequestMeta: metadata, IdempotencyKey: "root-stream-start", IdempotencyNamespace: namespace})
	if err != nil {
		t.Fatal(err)
	}
	var childFinished bool
	var observationErr error
	for event, err := range events {
		if err != nil {
			observationErr = err
			break
		}
		if event.RunID == started.RunID || event.Event.Type != runevent.SegmentFinished {
			continue
		}
		if event.SegmentID == started.SegmentID {
			t.Errorf("delivered a terminal event from child %s using root Segment %s", event.RunID, event.SegmentID)
			continue
		}
		childFinished = true
	}
	if !childFinished || !errors.Is(observationErr, protocol.ErrInvalidResponse) {
		t.Fatalf("child completion = %t, observation error = %v", childFinished, observationErr)
	}
	run, err := client.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID}, options)
	if err != nil || run.Outcome == nil || run.Outcome.Type != runoutcome.Completed {
		t.Fatalf("durable root Run = %+v, error = %v", run, err)
	}
}

func TestRemoteRunStreamDropsBufferedEventsWhenObservationStops(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api := openProtocolRuntime(t, newReplyStub("completed before observation"))
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	discovery, err := api.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	detached := errors.New("observer detached")
	for _, test := range []struct {
		name  string
		kind  error
		cause error
	}{
		{name: "client-close", kind: runtimeclient.ErrClosed},
		{name: "observer-cancel", kind: context.Canceled, cause: detached},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := connectBufferedRunObserver(t, host, discovery.ServerInfo, 0, nil)
			options := protocol.CommandOptions{
				IdempotencyNamespace: discovery.Capabilities.Limits.Idempotency.Namespace,
				IdempotencyKey:       test.name + "-session",
			}
			session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{}, options)
			if err != nil {
				t.Fatal(err)
			}
			observer, detach := context.WithCancelCause(ctx)
			defer detach(nil)
			options.IdempotencyKey = test.name + "-start"
			started, events, err := client.StartRun(observer, protocol.StartRunRequest{
				SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "produce one reply"}},
			}, options)
			if err != nil {
				t.Fatal(err)
			}
			if test.cause != nil {
				detach(test.cause)
			} else if err := client.Close(); err != nil {
				t.Fatal(err)
			}
			var observationErr error
			for event, err := range events {
				if err == nil {
					t.Fatalf("stopped observer delivered buffered %s for Run %s", event.Event.Type, event.RunID)
				}
				observationErr = err
			}
			if !errors.Is(observationErr, test.kind) || test.cause != nil && !errors.Is(observationErr, test.cause) {
				t.Fatalf("stopped observer returned %v, want %v and %v", observationErr, test.kind, test.cause)
			}
			run, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
			if err != nil || run.Outcome == nil || run.Outcome.Type != runoutcome.Completed {
				t.Fatalf("durable root Run = %+v, error = %v", run, err)
			}
		})
	}
}

func TestRemoteRunRejectsACursorInheritedFromAControlBlock(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api := openProtocolRuntime(t, newReplyStub("completed"))
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	discovery, err := api.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client := connectBufferedRunObserver(t, host, discovery.ServerInfo, 0, func(body string) (string, error) {
		// The effective cursor is unchanged, but no longer belongs to this event.
		prefix, event, found := strings.Cut(body, "\nid: ")
		cursor, data, complete := strings.Cut(event, "\n")
		if !found || !complete || cursor == "" {
			return "", errors.New("no replayable Run event")
		}
		return prefix + "\nid: " + cursor + "\n\n" + data, nil
	})
	options := protocol.CommandOptions{IdempotencyNamespace: discovery.Capabilities.Limits.Idempotency.Namespace, IdempotencyKey: "cursor-session"}
	session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{}, options)
	if err != nil {
		t.Fatal(err)
	}
	options.IdempotencyKey = "cursor-start"
	_, events, err := client.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "reply"}},
	}, options)
	if err != nil {
		t.Fatal(err)
	}
	for event, err := range events {
		if errors.Is(err, protocol.ErrInvalidResponse) {
			return
		}
		if err != nil || event.Event.Type.Replayable() {
			t.Fatalf("inherited cursor delivered %q, error = %v", event.EventID, err)
		}
	}
	t.Fatal("accepted a replayable event without its own SSE id")
}

func TestRemoteRunMessageLimitAppliesToTheJSONEnvelope(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api := openProtocolRuntime(t, newReplyStub("completed"))
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	discovery, err := api.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}

	const limit = 16 << 10
	for _, test := range []struct {
		name string
		size int
	}{
		{"at-limit", limit}, {"over-limit", limit + 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := connectBufferedRunObserver(t, host, discovery.ServerInfo, limit, func(body string) (string, error) {
				prefix, data, found := strings.Cut(body, "data: ")
				envelope, tail, complete := strings.Cut(data, "\n")
				if !found || !complete || len(envelope) > test.size {
					return "", errors.New("unexpected Run acknowledgement")
				}
				return prefix + "data: " + envelope + strings.Repeat(" ", test.size-len(envelope)) + "\n" + tail, nil
			})
			options := protocol.CommandOptions{IdempotencyNamespace: discovery.Capabilities.Limits.Idempotency.Namespace, IdempotencyKey: test.name + "-session"}
			session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{}, options)
			if err != nil {
				t.Fatal(err)
			}
			options.IdempotencyKey = test.name + "-start"
			_, events, err := client.StartRun(ctx, protocol.StartRunRequest{
				SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "reply"}},
			}, options)
			if test.size > limit {
				if !errors.Is(err, protocol.ErrInvalidResponse) {
					t.Fatalf("oversized acknowledgement: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			waitForRunEvents(t, collectRunEvents(events), "at-limit Run")
		})
	}
}

func connectBufferedRunObserver(t *testing.T, host *Instance, info protocol.ServerInfo, limit int, transform func(string) (string, error)) *runtimeclient.Client {
	t.Helper()
	const token = "run-stream-test-token"
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: host.Endpoint(), PluginControl: host.PluginControl(),
		Addr: "127.0.0.1:0", ServerInfo: info, Authentication: mustLocalToken(t, token),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	handler := server.Handler()
	methodHeader := runtimehttp.Contract().Headers.Method
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(methodHeader) != delivery.RunsStart.String() {
			handler.ServeHTTP(w, r)
			return
		}
		recorded := httptest.NewRecorder()
		handler.ServeHTTP(recorded, r)
		body := recorded.Body.String()
		if transform != nil {
			var err error
			body, err = transform(body)
			if err != nil {
				t.Error(err)
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		for name, values := range recorded.Header() {
			w.Header()[name] = values
		}
		w.Header().Del("Content-Length")
		w.WriteHeader(recorded.Code)
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(remote.Close)

	client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{Endpoint: remote.URL, Token: token, MaxMessageBytes: limit})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	return client
}

func misrouteRootTerminal(body string) (string, error) {
	frames := strings.Split(body, "\n\n")
	var root protocol.StartRunResponse
	var childID string
	for index, frame := range frames {
		prefix, document, hasData := strings.Cut(frame, "data: ")
		if !hasData {
			continue
		}
		message, err := protocol.DecodeRPCMessage([]byte(document))
		if err != nil {
			return "", err
		}
		switch message := message.(type) {
		case *jsonrpc.Response:
			if err := protocol.DecodeResponse(message.Result, &root); err != nil {
				return "", err
			}
		case *jsonrpc.Request:
			var event protocol.RunEvent
			if err := protocol.DecodeResponse(message.Params, &event); err != nil {
				return "", err
			}
			if event.Event.Type != runevent.SegmentFinished {
				continue
			}
			if event.RunID != root.RunID {
				childID = event.RunID
				continue
			}
			if childID == "" || event.SegmentID != root.SegmentID {
				return "", errors.New("expected a child terminal before the acknowledged root terminal")
			}
			event.RunID = childID
			notification, err := protocol.NewRPCNotification(dispatch.NotificationRunEvent, event)
			if err != nil {
				return "", err
			}
			encoded, err := jsonrpc.EncodeMessage(notification)
			if err != nil {
				return "", err
			}
			frames[index] = prefix + "data: " + string(encoded)
			return strings.Join(frames, "\n\n"), nil
		}
	}
	return "", errors.New("remote Run stream had no root terminal")
}
