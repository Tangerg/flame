package bootstrap

import (
	"context"
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

const (
	waitingChildBeforeControl     = "before Scope control"
	waitingChildAfterControl      = "after Scope control"
	waitingChildAfterRelease      = "after Scope release"
	waitingChildRetirementRefused = "cancellation retirement refused"
	waitingChildCutEnv            = "FLAME_TEST_WAITING_CHILD_CANCEL_CUT"
	waitingChildMarkerEnv         = "FLAME_TEST_WAITING_CHILD_CANCEL_MARKER"
)

type waitingChildCancellationMarker struct {
	RootID      string `json:"rootId"`
	ChildID     string `json:"childId"`
	SegmentID   string `json:"segmentId"`
	ChildMember string `json:"childMember"`
}

func singleWaitingChildModel(continued chan<- struct{}, finish <-chan struct{}) chat.Model {
	return delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		var gotResult, child bool
		for _, message := range request.Messages {
			gotResult = gotResult || message.Role == chat.RoleTool
			child = child || message.Role == chat.RoleUser && strings.Contains(message.Text(), "ask before acting")
		}
		message := chat.NewAssistantMessage(chat.NewTextPart("parent continued after the child was canceled"))
		reason := chat.FinishReasonStop
		switch {
		case len(request.Tools) == 0:
		case gotResult:
			if !child && continued != nil {
				close(continued)
				select {
				case <-finish:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
		case child:
			message = chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
				ID: "ask", Name: "ask_user", Arguments: `{"questions":[{"question":"Continue this child?"}]}`,
			}))
			reason = chat.FinishReasonToolCalls
		default:
			message = chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
				ID: "delegate", Name: "delegate_task", Arguments: `{"summary":"One child action","instructions":"ask before acting"}`,
			}))
			reason = chat.FinishReasonToolCalls
		}
		return chat.NewResponse(&message, reason, &chat.ResponseMetadata{
			Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1},
		})
	})}
}

func TestWaitingChildCancellationRecoveryHelper(t *testing.T) {
	cut := os.Getenv(waitingChildCutEnv)
	if cut == "" {
		return
	}
	var marker waitingChildCancellationMarker
	if err := modernsqlite.RegisterScalarFunction("test_crash_waiting_child_cancel", 2,
		func(_ *modernsqlite.FunctionContext, arguments []driver.Value) (driver.Value, error) {
			if cut == waitingChildAfterControl {
				log, err := waitingChildScopeLog(arguments[0].([]byte))
				if err != nil {
					return nil, err
				}
				if waitingChildHostControls(log, marker.ChildMember) == 0 {
					return nil, nil
				}
			}
			committed := marker
			committed.SegmentID = arguments[1].(string)
			data, err := json.Marshal(committed)
			if err != nil {
				return nil, err
			}
			if err := os.WriteFile(os.Getenv(waitingChildMarkerEnv), data, 0o600); err != nil {
				return nil, err
			}
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}

	home := os.Getenv("FLAME_HOME")
	var continued, finish chan struct{}
	afterRelease := cut == waitingChildAfterRelease || cut == waitingChildRetirementRefused
	if afterRelease {
		continued, finish = make(chan struct{}), make(chan struct{})
	}
	host, api, stores := openWaitingChildCrashRuntime(t, singleWaitingChildModel(continued, finish))
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "cancel the last waiting child",
	}})
	if err != nil {
		t.Fatal(err)
	}
	opening, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate one question"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "child question")
	pending, found, err := stores.Interrupts.Get(ctx, testsupport.MustRunID(opening.RunID))
	if err != nil || !found || len(pending.Interrupts) != 1 {
		t.Fatalf("expected the original child question: %+v, %v", pending, err)
	}
	marker.RootID = opening.RunID
	marker.ChildMember = pending.Interrupts[0].MemberID
	for _, member := range pending.Continuations {
		if member.MemberID == marker.ChildMember {
			marker.ChildID = member.RunID.String()
			break
		}
	}
	if marker.ChildID == "" || marker.ChildID == marker.RootID {
		t.Fatalf("question did not belong to the child: %+v", marker)
	}
	if afterRelease {
		if cut == waitingChildRetirementRefused {
			questionCrashDatabase(t, home, `CREATE TRIGGER waiting_child_cancel_retirement BEFORE DELETE ON accepted_continuations
				WHEN OLD.canceled_run_id IS NOT NULL
				BEGIN SELECT RAISE(ABORT, 'test refused cancellation retirement'); END`)
		}
		result, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, api, marker.ChildID, waitingChildRecoveryReason))
		switch {
		case cut == waitingChildRetirementRefused:
			if settlement, ok := errors.AsType[*runs.CancellationSettlementError](err); !ok || !strings.Contains(settlement.Error(), "refused cancellation retirement") {
				t.Fatalf("the original retirement write was not refused: %+v, %v", result, err)
			}
		case err != nil || result.RunID != marker.ChildID || result.Outcome == nil || result.Outcome.Kind != runoutcome.Canceled:
			t.Fatalf("the cancellation did not release the parent: %+v, %v", result, err)
		}
		accepted, err := stores.AcceptedContinuations.SubtreeCancellations(ctx, testsupport.MustRunID(marker.RootID))
		if err != nil || (len(accepted) != 0) != (cut == waitingChildRetirementRefused) {
			t.Fatalf("unexpected retained cancellation after Scope release: %+v, %v", accepted, err)
		}
		waitForSignal(t, continued, "released parent's unconfirmed model turn")
		requireOriginalChildCancellation(t, home, marker)
		data, err := json.Marshal(marker)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(os.Getenv(waitingChildMarkerEnv), data, 0o600); err != nil {
			t.Fatal(err)
		}
		os.Exit(commandCrashExit)
	}
	questionCrashDatabase(t, home, fmt.Sprintf(`CREATE TRIGGER waiting_child_cancel_crash BEFORE UPDATE ON execution_trees
		WHEN NEW.session_id = '%s' AND EXISTS (SELECT 1 FROM runs WHERE run_id = '%s' AND outcome = 'canceled')
		BEGIN SELECT test_crash_waiting_child_cancel(
			(`+testScopeBatches+` WHERE root_id=OLD.root_id), (SELECT active_segment_id FROM runs WHERE run_id = '%s')
		); END`, session.ID, marker.ChildID, marker.RootID))
	result := host.Endpoint().Invoke(ctx, delivery.RunsCancel, saveCancelRequest(t, os.Getenv(waitingChildMarkerEnv), cancelRequest(t, api, marker.ChildID, waitingChildRecoveryReason)), protocol.CommandOptions{IdempotencyKey: waitingChildRecoveryKey})
	t.Fatalf("cancellation did not reach the %s cut: %+v", cut, result)
}

func TestReleasedChildCancellationLeavesSubsequentModelLossToRunRecovery(t *testing.T) {
	for _, cut := range []string{waitingChildAfterRelease, waitingChildRetirementRefused} {
		t.Run(cut, func(t *testing.T) { testReleasedChildCancellation(t, cut) })
	}
}

func testReleasedChildCancellation(t *testing.T, cut string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	path := filepath.Join(t.TempDir(), "released-child-cancellation.json")
	requireCrash(t, "TestWaitingChildCancellationRecoveryHelper", waitingChildCutEnv+"="+cut, waitingChildMarkerEnv+"="+path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var marker waitingChildCancellationMarker
	if err := json.Unmarshal(data, &marker); err != nil {
		t.Fatal(err)
	}
	if cut == waitingChildRetirementRefused {
		questionCrashDatabase(t, home, "DROP TRIGGER waiting_child_cancel_retirement")
	}
	_, api, stores := openProtocolRuntime(t, singleWaitingChildModel(nil, nil))
	runtimeCtx := t.Context()
	parent, err := api.query[*protocol.RunDetail](runtimeCtx, "runs.get", getRunRequest(t, api, marker.RootID))
	if err != nil || parent.Run.Outcome == nil || parent.Run.Outcome.Kind != runoutcome.Lost {
		t.Fatalf("ordinary Run recovery did not retain the unconfirmed parent result: %+v, %v", parent, err)
	}
	canceled, err := api.query[*protocol.RunDetail](runtimeCtx, "runs.get", getRunRequest(t, api, marker.ChildID))
	if err != nil || canceled.Run.Outcome == nil || canceled.Run.Outcome.Kind != runoutcome.Canceled {
		t.Fatalf("parent recovery changed its child's confirmed cancellation: %+v, %v", canceled, err)
	}
	accepted, err := stores.AcceptedContinuations.SubtreeCancellations(runtimeCtx, testsupport.MustRunID(marker.RootID))
	if err != nil || len(accepted) != 0 {
		t.Fatalf("recovery left a stale cancellation: %+v, %v", accepted, err)
	}
}

func TestWaitingChildCancellationKeepsSurvivingParentAfterProcessCrash(t *testing.T) {
	for _, cut := range []string{waitingChildBeforeControl, waitingChildAfterControl} {
		t.Run(cut, func(t *testing.T) { testWaitingChildCancellationRecovery(t, cut) })
	}
}

func testWaitingChildCancellationRecovery(t *testing.T, cut string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	path := filepath.Join(t.TempDir(), "waiting-child-cancellation.json")
	requireCrash(t, "TestWaitingChildCancellationRecoveryHelper", waitingChildCutEnv+"="+cut, waitingChildMarkerEnv+"="+path)
	questionCrashDatabase(t, home, "DROP TRIGGER waiting_child_cancel_crash")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var marker waitingChildCancellationMarker
	if err := json.Unmarshal(data, &marker); err != nil {
		t.Fatal(err)
	}
	if marker.SegmentID == "" {
		t.Fatal("the cancellation did not commit the original continuation Segment")
	}
	continued, finish := make(chan struct{}), make(chan struct{})
	_, api, _ := openProtocolRuntime(t, singleWaitingChildModel(continued, finish))
	runtimeCtx := t.Context()
	waitForSignal(t, continued, "surviving parent's model turn")
	parent, err := api.query[*protocol.RunDetail](runtimeCtx, "runs.get", getRunRequest(t, api, marker.RootID))
	if err != nil || parent.Run.ID != marker.RootID || parent.Run.Status != protocol.RunStatusRunning || parent.Run.Recovering || !parent.Run.Actions.Steer.Allowed {
		t.Fatalf("recovery lost control of the committed parent: %+v, %v; continuation %s", parent, err, marker.SegmentID)
	}
	canceled, err := api.query[*protocol.RunDetail](runtimeCtx, "runs.get", getRunRequest(t, api, marker.ChildID))
	if err != nil || canceled.Run.Outcome == nil || canceled.Run.Outcome.Kind != runoutcome.Canceled {
		t.Fatalf("the original child cancellation did not survive: %+v, %v", canceled, err)
	}
	requireOriginalChildCancellation(t, home, marker)
	close(finish)
	waitForProtocolRunTerminal(t, runtimeCtx, api, marker.RootID)
	parent, err = api.query[*protocol.RunDetail](runtimeCtx, "runs.get", getRunRequest(t, api, marker.RootID))
	if err != nil || parent.Run.Outcome == nil || parent.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("the surviving parent did not complete: %+v, %v", parent, err)
	}
}

const testScopeBatches = `SELECT CAST(json_group_array(json(CAST(batch AS TEXT)) ORDER BY sequence) AS BLOB) FROM execution_tree_commits`
const testSessionScopeBatches = testScopeBatches + ` WHERE root_id IN (SELECT root_id FROM execution_trees WHERE session_id = NEW.session_id)`

func waitingChildScopeLog(payload []byte) (scoperun.Log, error) {
	var batches []scoperun.Log
	if err := json.Unmarshal(payload, &batches); err != nil {
		return scoperun.Log{}, err
	}
	var history scoperun.Log
	for _, batch := range batches {
		if !history.Root.Valid() {
			history.Root = batch.Root
		}
		if batch.Root != history.Root || len(batch.Entries) == 0 || batch.Entries[0].LSN != history.Head()+1 {
			return scoperun.Log{}, scoperun.ErrInvalidLog
		}
		history.Entries = append(history.Entries, batch.Entries...)
	}
	return history, history.Validate()
}

func readWaitingChildScopeLog(t *testing.T, home string) scoperun.Log {
	t.Helper()
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var data []byte
	if err := db.QueryRowContext(t.Context(), testScopeBatches).Scan(&data); err != nil {
		t.Fatal(err)
	}
	log, err := waitingChildScopeLog(data)
	if err != nil {
		t.Fatal(err)
	}
	return log
}

// The control accepted before a crash decides how the child ends.
func requireOriginalChildCancellation(t *testing.T, home string, marker waitingChildCancellationMarker) {
	t.Helper()
	for _, entry := range readWaitingChildScopeLog(t, home).Entries {
		if exit, ok := entry.Record.(scoperun.Exited); ok && exit.Process.String() == marker.ChildMember {
			if exit.Termination.Cause() != scoperun.TerminationCauseHostCancellation || exit.Termination.CorrelationID() != "waiting:"+marker.ChildID {
				t.Fatalf("the child ended for another reason: %s %q", exit.Termination.Cause(), exit.Termination.CorrelationID())
			}
			return
		}
	}
	t.Fatal("the canceled child has not ended")
}

func waitingChildHostControls(log scoperun.Log, memberID string) int {
	var count int
	for _, entry := range log.Entries {
		if control, ok := entry.Record.(scoperun.ControlRequested); ok &&
			control.Kind == scoperun.ControlKindCancel && control.Process.String() == memberID {
			count++
		}
	}
	return count
}
