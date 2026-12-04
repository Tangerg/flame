package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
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
			return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}, &chat.ResponseMetadata{
				Model: "served-model", Usage: &chat.Usage{InputTokens: 7, OutputTokens: 2, CacheReadInputTokens: new(int64(0))},
			})
		}
		return nil, errors.New("the endpoint was reached before the crash")
	})}
	host, api := openProtocolRuntime(t, model)
	defer host.Close()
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
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home}, Title: "logical model attempt",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(session.ID), 0o600); err != nil {
		t.Fatal(err)
	}
	_, events, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Start a model invocation."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range events {
		if err != nil {
			t.Fatal(err)
		}
	}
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
	crashCtx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	child := exec.CommandContext(crashCtx, os.Args[0], "-test.run=^TestOpenModelAttemptCrashHelper$")
	child.Env = testsupport.CrashHelperEnvironment(t, modelAttemptCrashPathEnv+"="+cutPath, modelAttemptCrashPointEnv+"="+string(point))
	out, err := child.CombinedOutput()
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != commandCrashExit {
		t.Fatalf("the model did not reach the intended hard exit: %v\n%s", err, out)
	}
	recordedSession, err := os.ReadFile(cutPath)
	if err != nil {
		t.Fatal(err)
	}
	sessionID := string(recordedSession)
	ctx := protocolLifecycleContext(t.Context())
	if point != duringModelEndpoint {
		questionCrashDatabase(t, home, "DROP TRIGGER crash_model_attempt")
	}
	return sessionID, readAbandonedModelAttempt(t, ctx, home, sessionID)
}

func testModelAttemptRecoversAfterProcessExit(t *testing.T, point modelCrashPoint) {
	t.Helper()
	sessionID, attempt := crashModelAttempt(t, point)
	ctx := protocolLifecycleContext(t.Context())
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
	host, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	recovered, err := api.ListRuns(ctx, protocol.ListRunsRequest{SessionID: sessionID})
	if err != nil || len(recovered.Data) != 1 {
		t.Fatalf("recovery changed the original Run set: %+v, %v", recovered, err)
	}
	root := recovered.Data[0]
	if root.ID != runID || root.Outcome == nil || root.Outcome.Type != runoutcome.Lost {
		t.Fatalf("abandoned Run was not recovered as Lost: %+v", root)
	}
	calls, err := api.ListModelInvocations(ctx, protocol.ListModelInvocationsRequest{RunID: runID})
	if err != nil || len(calls.Data) != 1 {
		t.Fatalf("recovery changed the original model invocation set: %+v, %v", calls, err)
	}
	closed := calls.Data[0]
	if closed.CallID != attempt.CallID || closed.SegmentID != attempt.SegmentID.String() || !closed.StartedAt.Equal(attempt.StartedAt) ||
		closed.State != protocol.ModelInvocationUnknown || closed.SettledAt.Before(closed.StartedAt) || closed.Usage != nil {
		t.Fatalf("original logical attempt was not closed as unknown: %+v", closed)
	}
	endpoints, err := api.ListModelEndpoints(ctx, protocol.ListModelEndpointsRequest{ParentCallID: attempt.CallID})
	if err != nil {
		t.Fatal(err)
	}
	if attempt.Endpoint == nil {
		if len(endpoints.Data) != 0 {
			t.Fatalf("recovery invented a physical endpoint: count=%d", len(endpoints.Data))
		}
	} else {
		original := attempt.Endpoint.Snapshot().Invocation
		if len(endpoints.Data) != 1 || endpoints.Data[0].ID != original.ID || endpoints.Data[0].State != protocol.ModelInvocationUnknown ||
			!endpoints.Data[0].StartedAt.Equal(original.StartedAt) || endpoints.Data[0].Response != "" {
			t.Fatal("recovery did not settle the original interrupted physical endpoint as unknown")
		}
	}
	if issued := modelCalls.Load(); issued != 0 {
		t.Fatalf("recovery dispatched %d model calls, want zero", issued)
	}
	opened, events, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: sessionID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "continue"}},
	})
	if err != nil {
		t.Fatalf("the recovered Run retained Session admission: %v", err)
	}
	waitForRunEvents(t, collectRunEvents(events), "a new Run after model-attempt recovery")
	final, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: opened.RunID})
	if err != nil || final.Outcome == nil || final.Outcome.Type != runoutcome.Completed {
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
	captured := attempt.Endpoint.Snapshot().ResponseJSON
	var dispatched atomic.Int32
	model := chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		dispatched.Add(1)
		return nil, errors.New("the captured call must not be dispatched again")
	})
	ctx := protocolLifecycleContext(t.Context())
	for range 2 {
		host, api := openProtocolRuntime(t, model)
		t.Cleanup(func() { _ = host.Close() })
		calls, err := api.ListModelInvocations(ctx, protocol.ListModelInvocationsRequest{RunID: attempt.RunID.String()})
		if err != nil || len(calls.Data) != 1 {
			t.Fatalf("recovered logical calls = %+v, %v", calls, err)
		}
		call := calls.Data[0]
		response, err := framevalue.ParseJSON([]byte(call.KnownResponse))
		if err != nil || response != captured || call.CallID != attempt.CallID || call.State != protocol.ModelInvocationFailed ||
			call.Usage == nil || call.Usage.InputTokens != 7 || call.Usage.OutputTokens != 2 ||
			call.Usage.CacheReadTokens == nil || *call.Usage.CacheReadTokens != 0 || call.Usage.CacheWriteTokens != nil {
			t.Fatalf("recovered logical call lost its captured response or usage: %+v, %v", call, err)
		}
		recovered, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: attempt.RunID.String()})
		if err != nil || recovered.Outcome == nil || recovered.Outcome.Type != runoutcome.Lost ||
			recovered.Metrics.Steps != 1 || recovered.Metrics.Usage == nil || recovered.Metrics.Usage.InputTokens != 7 || recovered.Metrics.Usage.OutputTokens != 2 {
			t.Fatalf("recovered Run accounting = %+v, %v", recovered, err)
		}
		usage, err := api.SessionUsage(ctx, sessionID)
		if err != nil || usage.Coverage.Calls != 1 || usage.Coverage.ReportedCalls != 1 || usage.Total.InputTokens != 7 || usage.Total.OutputTokens != 2 {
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
