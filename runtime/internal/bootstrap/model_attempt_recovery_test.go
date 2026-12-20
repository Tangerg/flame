package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

type modelCrashPoint string

const (
	modelAttemptCrashPathEnv                  = "FLAME_TEST_MODEL_ATTEMPT_CRASH_PATH"
	modelAttemptCrashPointEnv                 = "FLAME_TEST_MODEL_ATTEMPT_CRASH_POINT"
	beforeModelEndpoint       modelCrashPoint = "before_endpoint"
	duringModelEndpoint       modelCrashPoint = "during_endpoint"
	afterModelResponse        modelCrashPoint = "after_response"
)

func TestOpenModelAttemptCrashHelper(t *testing.T) {
	target := os.Getenv(modelAttemptCrashPathEnv)
	if target == "" {
		return
	}
	point := modelCrashPoint(os.Getenv(modelAttemptCrashPointEnv))
	if point != duringModelEndpoint {
		if err := modernsqlite.RegisterScalarFunction("test_exit_model_attempt", 0,
			func(_ *modernsqlite.FunctionContext, _ []driver.Value) (driver.Value, error) {
				os.Exit(commandCrashExit)
				return nil, nil
			}); err != nil {
			t.Fatal(err)
		}
	}
	home := os.Getenv("FLAME_HOME")
	model := delegateRestartModel{chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		switch point {
		case duringModelEndpoint:
			os.Exit(commandCrashExit)
		case afterModelResponse:
			message := chat.NewAssistantMessage(chat.NewTextPart("captured before the process exited"))
			return chat.NewResponse(&message, chat.FinishReasonStop, &chat.ResponseMetadata{
				Model: "served-model", Usage: &chat.Usage{InputTokens: 7, OutputTokens: 2, CacheReadInputTokens: new(int64(0))},
			})
		}
		return nil, errors.New("the endpoint was reached before the crash")
	})}
	_, api, _ := openProtocolRuntime(t, model)
	switch point {
	case beforeModelEndpoint:
		questionCrashDatabase(t, home, `CREATE TRIGGER crash_model_attempt BEFORE INSERT ON model_invocations
			WHEN NEW.endpoint_json IS NOT NULL AND NEW.run_id IS NOT NULL
			BEGIN SELECT test_exit_model_attempt(); END`)
	case afterModelResponse:
		questionCrashDatabase(t, home, `CREATE TRIGGER crash_model_attempt BEFORE UPDATE OF state ON model_invocations
			WHEN NEW.endpoint_json IS NULL AND NEW.state = 'completed'
			BEGIN SELECT test_exit_model_attempt(); END`)
	}
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "logical model attempt",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(session.ID), 0o600); err != nil {
		t.Fatal(err)
	}
	_, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Start a model invocation."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "model invocation")
	t.Fatal("did not exit after the logical invocation opened")
}

func TestModelAttemptWithoutEndpointRecoversAfterProcessExit(t *testing.T) {
	testModelAttemptRecoversAfterProcessExit(t, beforeModelEndpoint)
}

func TestModelAttemptWithEndpointRecoversAfterProcessExit(t *testing.T) {
	testModelAttemptRecoversAfterProcessExit(t, duringModelEndpoint)
}

func crashModelAttempt(t *testing.T, point modelCrashPoint) (string, runs.OpenModelInvocation) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	cutPath := filepath.Join(t.TempDir(), "session")
	requireCrash(t, "TestOpenModelAttemptCrashHelper", modelAttemptCrashPathEnv+"="+cutPath, modelAttemptCrashPointEnv+"="+string(point))
	recordedSession, err := os.ReadFile(cutPath)
	if err != nil {
		t.Fatal(err)
	}
	sessionID := string(recordedSession)
	ctx := t.Context()
	if point != duringModelEndpoint {
		questionCrashDatabase(t, home, "DROP TRIGGER crash_model_attempt")
	}
	return sessionID, readAbandonedModelAttempt(t, ctx, home, sessionID)
}

func testModelAttemptRecoversAfterProcessExit(t *testing.T, point modelCrashPoint) {
	t.Helper()
	sessionID, attempt := crashModelAttempt(t, point)
	ctx := t.Context()
	if (attempt.Endpoint != nil) != (point == duringModelEndpoint) {
		t.Fatalf("crash at %s retained physical endpoint = %t", point, attempt.Endpoint != nil)
	}
	if attempt.Endpoint != nil && attempt.Endpoint.Snapshot().State != modelref.InvocationStarted {
		t.Fatal("the physical endpoint settled before the process exit")
	}
	runID := attempt.RunID.String()

	var modelCalls atomic.Int32
	reply := newReplyStub("only a new Run may generate")
	model := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		modelCalls.Add(1)
		return reply.Call(ctx, request)
	})
	_, api, _ := openProtocolRuntime(t, model)
	recovered, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: sessionID})
	if err != nil || len(recovered.Data) != 1 {
		t.Fatalf("recovery changed the original Run set: %+v, %v", recovered, err)
	}
	root := recovered.Data[0]
	if root.ID != runID || root.Outcome == nil || root.Outcome.Kind != runoutcome.Lost {
		t.Fatalf("abandoned Run was not recovered as Lost: %+v", root)
	}
	calls, err := api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: root.Key(), RunID: runID})
	if err != nil || len(calls.Data) != 1 {
		t.Fatalf("recovery changed the original model invocation set: %+v, %v", calls, err)
	}
	closed := calls.Data[0]
	if closed.ID != attempt.CallID || closed.RunID != runID || closed.SessionKey != root.Key() || !closed.StartedAt.Equal(attempt.StartedAt) ||
		closed.State != protocol.ModelInvocationUnknown || closed.EndedAt.Before(closed.StartedAt) || closed.Usage != nil {
		t.Fatalf("original logical attempt was not closed as unknown: %+v", closed)
	}
	endpoints, err := api.query[*protocol.Page[protocol.Attempt]](ctx, "invocations.attempts", protocol.ListAttemptsRequest{CallID: attempt.CallID})
	if err != nil {
		t.Fatal(err)
	}
	if attempt.Endpoint == nil {
		if len(endpoints.Data) != 0 {
			t.Fatalf("recovery invented a physical endpoint: count=%d", len(endpoints.Data))
		}
	} else {
		original := attempt.Endpoint.Snapshot().Invocation
		if len(endpoints.Data) != 1 || endpoints.Data[0].ID != original.ID || endpoints.Data[0].State != protocol.AttemptUnknown ||
			!endpoints.Data[0].StartedAt.Equal(original.StartedAt) || endpoints.Data[0].Response != nil {
			t.Fatal("recovery did not settle the original interrupted physical endpoint as unknown")
		}
	}
	timeline, err := api.query[*protocol.Page[protocol.Trace]](ctx, "trajectory.list", protocol.ListTrajectoryRequest{SessionKey: root.Key(), RunID: runID, Kind: "attempt"})
	if err != nil || len(timeline.Data) != len(endpoints.Data) || len(timeline.Data) == 1 && (timeline.Data[0].AttemptID != endpoints.Data[0].ID || timeline.Data[0].CallID != closed.ID || !timeline.Data[0].OccurredAt.Equal(endpoints.Data[0].StartedAt)) {
		t.Fatalf("reopened trajectory disagrees with physical dispatch evidence: %+v, %v", timeline, err)
	}
	if issued := modelCalls.Load(); issued != 0 {
		t.Fatalf("recovery dispatched %d model calls, want zero", issued)
	}
	opened, events, err := api.startObserved(ctx, sessionID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "continue"}}, nil)
	if err != nil {
		t.Fatalf("the recovered Run retained Session admission: %v", err)
	}
	awaitBoundary(t, events, "a new Run after model-attempt recovery")
	final, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, opened.RunID))
	if err != nil || final.Run.Outcome == nil || final.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("new Run after recovery: %+v, %v", final, err)
	}
	if issued := modelCalls.Load(); issued != 1 {
		t.Fatalf("only the new Run should dispatch: got %d model calls", issued)
	}
}

func TestModelAttemptRecoversCapturedResponseAndUsageOnce(t *testing.T) {
	sessionID, attempt := crashModelAttempt(t, afterModelResponse)
	if attempt.Endpoint == nil || attempt.Endpoint.State() != modelref.InvocationCompleted {
		t.Fatal("the process did not exit between physical and logical settlement")
	}
	captured := attempt.Endpoint.Response().Text()
	var dispatched atomic.Int32
	model := chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		dispatched.Add(1)
		return nil, errors.New("the captured call must not be dispatched again")
	})
	ctx := t.Context()
	for range 2 {
		host, api, _ := openProtocolRuntime(t, model)
		calls, err := api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: getRunRequest(t, api, attempt.RunID.String()).SessionKey, RunID: attempt.RunID.String()})
		if err != nil || len(calls.Data) != 1 {
			t.Fatalf("recovered logical calls = %+v, %v", calls, err)
		}
		call := calls.Data[0]
		evidence, err := api.query[*protocol.Page[protocol.Attempt]](ctx, "invocations.attempts", protocol.ListAttemptsRequest{CallID: call.ID})
		if err != nil || len(evidence.Data) != 1 || evidence.Data[0].Response == nil {
			t.Fatalf("recovered response: %+v, %v", evidence, err)
		}
		response, err := host.Endpoint().ReadContent(ctx, evidence.Data[0].Response.Ref)
		if err != nil || protocol.ContentDigest(response.Data) != evidence.Data[0].Response.SHA256 || !strings.Contains(string(response.Data), captured) || call.ObservedText != captured || call.ID != attempt.CallID || call.State != protocol.ModelInvocationFailed ||
			call.Usage == nil || call.Usage.Input != "7" || call.Usage.Output != "2" ||
			call.Usage.CacheRead != "0" || call.Usage.CacheWrite != "" {
			t.Fatalf("recovered logical call lost its captured response or usage: %+v, %v", call, err)
		}
		recovered, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, attempt.RunID.String()))
		if err != nil || recovered.Run.Outcome == nil || recovered.Run.Outcome.Kind != runoutcome.Lost ||
			recovered.Steps != 1 || recovered.Usage.Completeness == protocol.UsageUnknown || recovered.Usage.Input != "7" || recovered.Usage.Output != "2" {
			t.Fatalf("recovered Run accounting = %+v, %v", recovered, err)
		}
		usage, err := api.query[*protocol.UsageReport](ctx, "usage.report", protocol.UsageReportRequest{SessionID: sessionID})
		if err != nil || usage.Totals.Coverage.Possible != 1 || usage.Totals.Coverage.Reported != 1 || usage.Totals.Tokens.Input != "7" || usage.Totals.Tokens.Output != "2" {
			t.Fatalf("recovered Session usage = %+v, %v", usage, err)
		}
		if err := host.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if dispatched.Load() != 0 {
		t.Fatalf("recovery dispatched %d model calls", dispatched.Load())
	}
}

func readAbandonedModelAttempt(t *testing.T, ctx context.Context, home, sessionID string) runs.OpenModelInvocation {
	t.Helper()
	stores, err := persistence.Open(ctx, persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stores.Close(); err != nil {
			t.Error(err)
		}
	}()
	tree, err := stores.Runs.ListRuns(ctx, testsupport.MustSessionID(sessionID))
	if err != nil || len(tree) != 1 || tree[0].State().IsTerminal() {
		t.Fatalf("pre-recovery Run: %+v, %v", tree, err)
	}
	attempts, err := stores.ModelInvocations.ListOpenModelInvocations(ctx)
	if err != nil || len(attempts) != 1 || attempts[0].RunID != tree[0].ID() {
		t.Fatalf("the crashed Run retained %d open logical invocations, read error = %v", len(attempts), err)
	}
	return attempts[0]
}
