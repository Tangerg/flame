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
	"sync"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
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
	RootID      string             `json:"rootId"`
	ChildID     string             `json:"childId"`
	SegmentID   string             `json:"segmentId"`
	ChildMember scoperun.ProcessID `json:"childMember"`
}

func singleWaitingChildModel(continued chan<- struct{}, finish <-chan struct{}) chat.Model {
	return chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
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
	})
}

func startWaitingChild(t *testing.T, ctx context.Context, api *protocolFixture, home string) (rootID, childID string) {
	t.Helper()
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
	waiting := awaitBoundary(t, events, "child question")
	if len(waiting.Requests) != 1 || waiting.Requests[0].RunID == opening.RunID {
		t.Fatalf("requests = %+v, want one question of the child", waiting.Requests)
	}
	return opening.RunID, waiting.Requests[0].RunID
}

func TestRetryCancelingTheLastWaitingChildAfterRollback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	host, api, _ := openProtocolRuntime(t, singleWaitingChildModel(nil, nil))
	ctx := t.Context()
	root, child := startWaitingChild(t, ctx, api, home)
	request := cancelRequest(t, api, child, waitingChildRecoveryReason)
	options := stopKey(waitingChildRecoveryKey)
	execRuntimeSQL(t, home, `CREATE TRIGGER refuse_parent_resume BEFORE INSERT ON accepted_continuations
 WHEN NEW.canceled_run_id IS NOT NULL
 BEGIN SELECT RAISE(ABORT,'parent cannot resume'); END`)
	reply, err := stopRun(ctx, host, request, options)
	if !errors.Is(err, protocol.ErrInternal) {
		t.Fatalf("refused parent resume: %+v, %v", reply, err)
	}
	current, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, child))
	if err != nil || current.Run.Status != protocol.RunStatusWaiting {
		t.Fatalf("refused cancellation changed the child: %+v, %v", current, err)
	}
	execRuntimeSQL(t, home, "DROP TRIGGER refuse_parent_resume")
	reply, err = stopRun(ctx, host, request, options)
	requireStopEnded(t, reply, err, child, runoutcome.Canceled, waitingChildRecoveryReason)
	parent := waitForProtocolRunTerminal(t, ctx, api, root)
	if parent.Run.Outcome == nil || parent.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("the parent did not finish after retry: %+v", parent)
	}
}

func TestCommittedChildStopSurvivesThePreparationDeadline(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	expired, resume := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(resume) })
	const trigger = "AFTER INSERT ON accepted_continuations WHEN NEW.canceled_run_id IS NOT NULL"
	stores := interceptCommit(t, home, trigger, func(ctx context.Context, _ func() error) error {
		<-ctx.Done()
		close(expired)
		<-resume
		return nil
	})
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, singleWaitingChildModel(nil, nil)))
	defer release()
	ctx := t.Context()
	root, child := startWaitingChild(t, ctx, api, home)
	request := cancelRequest(t, api, child, waitingChildRecoveryReason)
	reply, err := stopRun(ctx, host, request, acceptedStop(waitingChildRecoveryKey))
	requireStopRequested(t, reply, err, child)
	waitForSignal(t, expired, "the writer's deadline after the cancellation commit")
	detail, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: request.SessionKey, RunID: child})
	if err != nil || detail.Run.Outcome == nil || detail.Run.Outcome.Kind != runoutcome.Canceled {
		t.Fatalf("child cancellation was not committed: %+v, %v", detail, err)
	}

	waitForRunOutcomeAfter(t, ctx, api, root, runoutcome.Completed, release)
	reply, err = stopRun(ctx, host, request, stopKey(waitingChildRecoveryKey))
	requireStopEnded(t, reply, err, child, runoutcome.Canceled, request.Reason)
	accepted, found, err := stores.AcceptedContinuations.Find(ctx, testsupport.MustRunID(root))
	if err != nil || found {
		t.Fatalf("settled cancellation still needs recovery: %+v, %v", accepted, err)
	}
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
				log, err := decodeStoredScopeLog(arguments[0])
				if err != nil {
					return nil, err
				}
				if hostCancellationCount(log, marker.ChildMember) == 0 {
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
	marker.RootID, marker.ChildID = startWaitingChild(t, ctx, api, home)
	pending, found, err := stores.Interrupts.Get(ctx, testsupport.MustRunID(marker.RootID))
	if err != nil || !found || pending.Len() != 1 {
		t.Fatalf("open interrupts = %+v, %v; want the original question of the child", pending, err)
	}
	record := pending.RecordView()
	marker.ChildMember = record.Interrupts[0].MemberID
	var storedChild string
	for _, member := range record.Continuations {
		if member.MemberID == marker.ChildMember {
			storedChild = member.RunID.String()
			break
		}
	}
	if storedChild != marker.ChildID {
		t.Fatalf("stored question belongs to %q, want %q", storedChild, marker.ChildID)
	}
	if afterRelease {
		if cut == waitingChildRetirementRefused {
			execRuntimeSQL(t, home, `CREATE TRIGGER waiting_child_cancel_retirement BEFORE DELETE ON accepted_continuations
				WHEN OLD.canceled_run_id IS NOT NULL
				BEGIN SELECT RAISE(ABORT, 'test refused cancellation retirement'); END`)
		}
		reply, err := stopRun(ctx, host, cancelRequest(t, api, marker.ChildID, waitingChildRecoveryReason), stopKey(waitingChildRecoveryKey))
		requireStopEnded(t, reply, err, marker.ChildID, runoutcome.Canceled, waitingChildRecoveryReason)
		accepted, found, err := stores.AcceptedContinuations.Find(ctx, testsupport.MustRunID(marker.RootID))
		_, canceled := accepted.(runs.AcceptedSubtreeCancellation)
		if err != nil || found != canceled || found != (cut == waitingChildRetirementRefused) {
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
	execRuntimeSQL(t, home, fmt.Sprintf(`CREATE TRIGGER waiting_child_cancel_crash BEFORE INSERT ON execution_log
		WHEN EXISTS (SELECT 1 FROM runs WHERE run_id = '%s' AND outcome = 'canceled')
		BEGIN SELECT test_crash_waiting_child_cancel(
			(`+selectScopeLog+earlierEntries+`), (SELECT active_segment_id FROM runs WHERE run_id = '%s')
		); END`, marker.ChildID, marker.RootID))
	request := saveCancelRequest(t, os.Getenv(waitingChildMarkerEnv), cancelRequest(t, api, marker.ChildID, waitingChildRecoveryReason))
	reply, err := stopRun(ctx, host, request, stopKey(waitingChildRecoveryKey))
	t.Fatalf("cancellation did not reach the %s cut: %+v, %v", cut, reply, err)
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
		execRuntimeSQL(t, home, "DROP TRIGGER waiting_child_cancel_retirement")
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
	accepted, found, err := stores.AcceptedContinuations.Find(runtimeCtx, testsupport.MustRunID(marker.RootID))
	if err != nil || found {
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
	execRuntimeSQL(t, home, "DROP TRIGGER waiting_child_cancel_crash")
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
	if err != nil || parent.Run.ID != marker.RootID || parent.Run.Status != protocol.RunStatusRunning || parent.Run.Recovering || !parent.Run.Actions.Steer.Allowed() {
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

// A crash trigger can see the current transaction only on its own connection.
const selectScopeLog = `SELECT json_object('RunID', entry.run_id,
	'SessionID', (SELECT session_id FROM runs WHERE run_id=entry.run_id), 'entries', json_group_array(
	json_object('lsn', entry.position, 'epoch', entry.epoch, 'kind', entry.kind, 'body', json(entry.body)) ORDER BY entry.position)) FROM `

const selectRunScopeLog = selectScopeLog + `execution_log entry WHERE entry.run_id = NEW.run_id`

func decodeStoredScopeLog(stored driver.Value) (scoperun.Log, error) {
	text, ok := stored.(string)
	if !ok {
		return scoperun.Log{}, fmt.Errorf("the stored Scope log is %T", stored)
	}
	var storedLog struct {
		runs.ExecutionRoot
		Entries []scoperun.Entry `json:"entries"`
	}
	if err := json.Unmarshal([]byte(text), &storedLog); err != nil {
		return scoperun.Log{}, err
	}
	history := scoperun.Log{Root: storedLog.StartID().Root(), Entries: storedLog.Entries}
	return history, history.Validate()
}

func readWaitingChildScopeLog(t *testing.T, home string) scoperun.Log {
	t.Helper()
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var stored string
	if err := db.QueryRowContext(t.Context(), selectScopeLog+`execution_log entry`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	log, err := decodeStoredScopeLog(stored)
	if err != nil {
		t.Fatal(err)
	}
	return log
}

// The control accepted before a crash decides how the child ends.
func requireOriginalChildCancellation(t *testing.T, home string, marker waitingChildCancellationMarker) {
	t.Helper()
	for _, entry := range readWaitingChildScopeLog(t, home).Entries {
		if exit, ok := entry.Record.(scoperun.Exited); ok && exit.Process == marker.ChildMember {
			if exit.Termination.Cause() != scoperun.TerminationCauseHostCancellation || exit.Termination.Reason() != waitingChildRecoveryReason {
				t.Fatalf("the child ended for another reason: %s %q", exit.Termination.Cause(), exit.Termination.Reason())
			}
			return
		}
	}
	t.Fatal("the canceled child has not ended")
}

func hostCancellationCount(log scoperun.Log, memberID scoperun.ProcessID) int {
	var count int
	for _, entry := range log.Entries {
		if control, ok := entry.Record.(scoperun.ControlRequested); ok &&
			control.Kind == scoperun.ControlKindCancel && control.Process == memberID {
			count++
		}
	}
	return count
}
