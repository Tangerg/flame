package bootstrap

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

type modelCrashPoint string

const (
	modelCallCrashPathEnv                  = "FLAME_TEST_MODEL_CALL_CRASH_PATH"
	modelCallCrashPointEnv                 = "FLAME_TEST_MODEL_CALL_CRASH_POINT"
	modelCallCrashAnswer                   = "answered before the process exited"
	beforeModelCall        modelCrashPoint = "before_the_call"
	duringModelCall        modelCrashPoint = "during_the_call"
	afterModelAnswer       modelCrashPoint = "after_the_answer"
)

func TestModelCallCrashHelper(t *testing.T) {
	target := os.Getenv(modelCallCrashPathEnv)
	if target == "" {
		return
	}
	point := modelCrashPoint(os.Getenv(modelCallCrashPointEnv))
	if err := modernsqlite.RegisterScalarFunction("test_exit_model_call", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	home := os.Getenv("FLAME_HOME")
	model := chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		switch point {
		case duringModelCall:
			os.Exit(commandCrashExit)
		case afterModelAnswer:
			message := chat.NewAssistantMessage(chat.NewTextPart(modelCallCrashAnswer))
			return chat.NewResponse(&message, chat.FinishReasonStop, &chat.ResponseMetadata{
				Model: "served-model", Usage: &chat.Usage{InputTokens: 7, OutputTokens: 2, CacheReadInputTokens: new(int64(0))},
			})
		}
		return nil, errors.New("the request left before its call was recorded")
	})
	_, api, _ := openProtocolRuntime(t, model)
	switch point {
	case beforeModelCall:
		execRuntimeSQL(t, home, `CREATE TRIGGER crash_model_call BEFORE INSERT ON model_calls
			WHEN NEW.run_id IS NOT NULL
			BEGIN SELECT test_exit_model_call(); END`)
	case afterModelAnswer:
		execRuntimeSQL(t, home, `CREATE TRIGGER crash_model_call BEFORE INSERT ON execution_log
			WHEN EXISTS (SELECT 1 FROM model_calls WHERE state = 'completed')
			BEGIN SELECT test_exit_model_call(); END`)
	}
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "interrupted model call",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(session.ID), 0o600); err != nil {
		t.Fatal(err)
	}
	_, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Call the model."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "model call")
	t.Fatal("the process did not exit at the model call")
}

func TestProcessExitAroundAModelCallLosesOnlyItsRun(t *testing.T) {
	for _, test := range []struct {
		point modelCrashPoint
		want  protocol.UsageSummary
	}{
		{point: beforeModelCall},
		{point: duringModelCall, want: protocol.UsageSummary{Calls: 1, Unknown: 1}},
		{point: afterModelAnswer, want: protocol.UsageSummary{
			Calls: 1, Completed: 1, Reported: 1,
			Tokens: &protocol.TokenUsage{Input: "7", Output: "2", CacheRead: "0", CacheWrite: "0", Reasoning: "0"},
		}},
	} {
		t.Run(string(test.point), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			path := filepath.Join(t.TempDir(), "session")
			requireCrash(t, "TestModelCallCrashHelper", modelCallCrashPathEnv+"="+path, modelCallCrashPointEnv+"="+string(test.point))
			recorded, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			sessionID := string(recorded)
			if test.point != duringModelCall {
				execRuntimeSQL(t, home, "DROP TRIGGER crash_model_call")
			}
			original := modelCallsAtCrash(t, home, sessionID)
			if len(original) != int(test.want.Calls) {
				t.Fatalf("the crash left %d model calls, want %d", len(original), test.want.Calls)
			}
			var dispatched atomic.Int32
			reply := newReplyStub("only a new Run may generate")
			model := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
				dispatched.Add(1)
				return reply.Call(ctx, request)
			})
			ctx := t.Context()
			for range 2 {
				host, api, _ := openProtocolRuntime(t, model)
				recovered, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: sessionID})
				if err != nil || len(recovered.Data) != 1 || recovered.Data[0].Outcome == nil || recovered.Data[0].Outcome.Kind != runoutcome.Lost {
					t.Fatalf("interrupted Run = %+v, %v, want it lost", recovered, err)
				}
				root := recovered.Data[0]
				calls := api.modelCalls(t, root.Key(), root.ID)
				if len(calls) != len(original) {
					t.Fatalf("recovery changed the model calls of the Run: %+v", calls)
				}
				for i, call := range calls {
					if call.ID != original[i].ID || !call.StartedAt.Equal(original[i].StartedAt) || call.EndedAt.Before(call.StartedAt) {
						t.Fatalf("recovery replaced model call %+v by %+v", original[i], call)
					}
				}
				switch test.point {
				case duringModelCall:
					if call := calls[0]; call.State != protocol.ModelCallUnknown || call.Failure == "" || call.Response != nil || call.Tokens != nil {
						t.Fatalf("interrupted model call = %+v, want an unknown end", call)
					}
				case afterModelAnswer:
					call := calls[0]
					if call.State != protocol.ModelCallCompleted || call.Served != "served-model" || call.Response == nil ||
						!reflect.DeepEqual(call.Tokens, &protocol.TokenUsage{Input: "7", Output: "2", CacheRead: "0"}) {
						t.Fatalf("answered model call = %+v", call)
					}
					answer, err := host.Endpoint().ReadContent(ctx, call.Response.Ref)
					if err != nil || protocol.ContentDigest(answer.Data) != call.Response.SHA256 || !strings.Contains(string(answer.Data), modelCallCrashAnswer) {
						t.Fatalf("recorded answer = %s, %v", answer.Data, err)
					}
				}
				detail, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: root.Key(), RunID: root.ID})
				if err != nil || !reflect.DeepEqual(detail.Run.Usage, test.want) {
					t.Fatalf("usage of the lost Run = %+v, %v, want %+v", detail, err, test.want)
				}
				if err := host.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if dispatched.Load() != 0 {
				t.Fatalf("recovery made %d model calls", dispatched.Load())
			}
			_, api, _ := openProtocolRuntime(t, model)
			next, events, err := api.startObserved(ctx, sessionID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "continue"}}, nil)
			if err != nil {
				t.Fatalf("the lost Run still holds its Session: %v", err)
			}
			awaitBoundary(t, events, "the Run after the crash")
			finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, next.RunID))
			if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed || dispatched.Load() != 1 {
				t.Fatalf("the next Run = %+v, %v after %d model calls", finished, err, dispatched.Load())
			}
		})
	}
}

type crashCall struct {
	ID                    string
	State                 modelcall.State
	StartedAt, FinishedAt time.Time
}

// Inspect the evidence before opening the Runtime can settle interrupted calls.
func modelCallsAtCrash(t *testing.T, home, sessionID string) []crashCall {
	t.Helper()
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	rows, err := db.QueryContext(t.Context(), `SELECT id,state,started_at,finished_at FROM model_calls WHERE session_id=? ORDER BY seq`, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var calls []crashCall
	for rows.Next() {
		var call crashCall
		var at int64
		var end sql.NullInt64
		if err := rows.Scan(&call.ID, &call.State, &at, &end); err != nil {
			t.Fatal(err)
		}
		call.StartedAt = time.Unix(0, at).UTC()
		if end.Valid {
			call.FinishedAt = time.Unix(0, end.Int64).UTC()
		}
		calls = append(calls, call)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return calls
}
