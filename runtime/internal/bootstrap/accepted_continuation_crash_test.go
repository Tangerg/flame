package bootstrap

import (
	"context"
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

func acceptedCrashModel(t *testing.T, home string) chat.Model {
	t.Helper()
	return chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		for _, message := range request.Messages {
			if message.Role == chat.RoleTool {
				matches := 0
				for _, candidate := range request.Messages {
					if candidate.Role == chat.RoleUser && candidate.Text() == "retain this accepted input" {
						matches++
					}
				}
				if matches != 1 {
					return nil, errors.New("accepted continuation lost its additional input")
				}
				message := chat.NewAssistantMessage(chat.NewTextPart("completed"))
				return chat.NewResponse(&message, chat.FinishReasonStop, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{ID: "approved_shell", Name: "shell", Arguments: `{"command":"printf executed >> effect.txt","description":"Write the effect"}`}))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})
}

func TestAcceptedContinuationCrashHelper(t *testing.T) {
	phase := acceptedCrashPoint(os.Getenv("FLAME_TEST_ACCEPTED_CRASH"))
	if phase == noAcceptedCrash {
		return
	}
	predicate := phase.treePredicate()
	if predicate != "" {
		registerAcceptedTreeCrash(t)
	}
	home := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	var waitingHead runs.ExecutionTreeHead
	installAcceptedCrash(stores, phase, &waitingHead)
	model := acceptedCrashModel(t, home)
	probe := os.Getenv(acceptedRecoveryProbeEnv)
	var probeStarted chan struct{}
	if probe != "" {
		probeStarted = make(chan struct{})
		model = holdUnrelatedModelCall(model, probeStarted)
	}
	runnerDir := os.Getenv(acceptedCrashMCPRunnerEnv)
	if runnerDir == "" {
		runnerDir = disttest.TempDirectory(t)
	}
	runner := testsupport.NewProcessRunner(t, testsupport.CurrentDistribution(t), runnerDir)
	cfg := protocolRuntimeConfigWithRunner(t, stores, model, runner)
	cfg.approvalMode = approval.ModeSafe
	host, api := buildProtocolRuntime(t, cfg)
	if probe != "" {
		startUnrelatedRecoveryProbe(t, api, home, probe, probeStarted)
	}
	if upstream := os.Getenv(acceptedCrashMCPEnv); upstream != "" {
		runtime := &poMCPRuntime{t: t, Instance: host, api: api}
		runtime.registerContinuationMCP(upstream)
	}
	ctx := acceptedCrashContext(t)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home), Title: "accepted crash"}})
	if err != nil {
		t.Fatal(err)
	}
	endpoint := host.Endpoint()
	startOptions := runCommandOptions(endpoint, fixtureCommandKey("start-crash-fixture"))
	watch := observeBefore(t, ctx, api, session.ID)
	startResult := endpoint.Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "write after approval"}}}, startOptions)
	if startResult.Failure != nil {
		t.Fatal(startResult.Failure)
	}
	started := startResult.Value.(*protocol.Started)
	watch.rootID = started.RunID
	awaitBoundary(t, watch, "original approval")
	pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("pending=%+v, %v", pending, err)
	}
	if phase == crashAtColdAcceptance {
		if err := host.Close(); err != nil {
			t.Fatal(err)
		}
		stores, err = persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
		if err != nil {
			t.Fatal(err)
		}
		installAcceptedCrash(stores, phase, &waitingHead)
		cfg = protocolRuntimeConfig(t, stores, acceptedCrashModel(t, home))
		cfg.approvalMode = approval.ModeSafe
		restarted, cold := buildProtocolRuntime(t, cfg)
		api = cold
		endpoint = restarted.Endpoint()
		var found bool
		waitingHead, found, err = stores.ExecutorCheckpoints.LoadExecutionTree(ctx, testsupport.MustRunID(started.RunID))
		if err != nil || !found {
			t.Fatalf("cold waiting head=%t,%v", found, err)
		}
	}
	if predicate != "" {
		installAcceptedTreeCrashTrigger(t, home, predicate)
	}
	response := acceptedResumeRequest(t, ctx, api, pending.Data[0])
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "accepted-response.json"), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	result := endpoint.Invoke(ctx, delivery.RunsRespond, response, runCommandOptions(endpoint, acceptedCommandKey))
	if result.Failure == nil {
		waitForProtocolRunTerminal(t, ctx, api, started.RunID)
	}
	t.Fatalf("accepted crash was not reached: %v", result.Failure)
}

// acceptedCrashPoint is where the helper process exits abruptly; the parent
// passes it through FLAME_TEST_ACCEPTED_CRASH.
type acceptedCrashPoint string

const (
	noAcceptedCrash           acceptedCrashPoint = ""
	crashAtAcceptance         acceptedCrashPoint = "acceptance"
	crashAtColdAcceptance     acceptedCrashPoint = "cold_acceptance"
	crashAtRelease            acceptedCrashPoint = "release"
	crashAfterResumeCommitted acceptedCrashPoint = "resume_committed"
	crashAtToolSettlement     acceptedCrashPoint = "tool_settlement"
	crashAtRollback           acceptedCrashPoint = "rollback"
)

// earlierEntries are the entries of a tree that were committed before the one
// that a trigger sees.
const earlierEntries = `execution_log entry WHERE entry.run_id = NEW.run_id AND entry.commit_id <> NEW.commit_id`

const committedAnswerCount = `(SELECT count(*) FROM ` + earlierEntries + ` AND entry.kind = 'signal_admitted' AND entry.body ->> '$.signal.wait' IS NOT NULL)`

// treePredicate selects the execution-tree write that triggers the crash; an
// empty predicate leaves the tree untouched.
func (p acceptedCrashPoint) treePredicate() string {
	const resumeCommitted = `EXISTS (SELECT 1 FROM ` + earlierEntries + ` AND entry.kind = 'control_requested' AND entry.body ->> '$.kind' = 'resume')`
	switch p {
	case crashAtRelease:
		return committedAnswerCount + ` > 0`
	case crashAfterResumeCommitted:
		return resumeCommitted
	case crashAtToolSettlement:
		return resumeCommitted + ` AND NEW.kind = 'effect_settled'`
	default:
		return ""
	}
}

const acceptedCommandKey = "test-command-resume-crash"

func runCommandOptions(endpoint *delivery.Endpoint, key string) protocol.CommandOptions {
	return protocol.CommandOptions{IdempotencyKey: key, IdempotencyNamespace: endpoint.Scope(context.Background())}
}

func acceptedResumeRequest(t *testing.T, ctx context.Context, api *protocolFixture, pending protocol.Request) protocol.RespondRunRequest {
	t.Helper()
	request := rememberedApproval(t, ctx, api, pending, protocol.DecisionAllow, nil)
	request.Input = []protocol.InputBlock{{Kind: protocol.InputText, Text: "retain this accepted input"}}
	return request
}

func originalResponse(t *testing.T, home string) protocol.RespondRunRequest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(home, "accepted-response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var request protocol.RespondRunRequest
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	return request
}

func acceptedCrashContext(t *testing.T) context.Context {
	return t.Context()
}

func TestAcceptedContinuationSurvivesAbruptRestart(t *testing.T) {
	for _, phase := range []acceptedCrashPoint{crashAtAcceptance, crashAtColdAcceptance, crashAtRelease, crashAfterResumeCommitted} {
		t.Run(string(phase), func(t *testing.T) { testAcceptedContinuationSurvivesRestart(t, phase) })
	}
}

func TestAcceptedRunContinuesWhenTheWorkspaceBecomesFree(t *testing.T) {
	home, stores := acceptedCrashStores(t, crashAtAcceptance)
	accepted := onlyAcceptedContinuation(t, stores)
	cfg := protocolRuntimeConfig(t, stores, acceptedCrashModel(t, home))
	cfg.approvalMode = approval.ModeSafe
	host := assembleTestRuntime(t, cfg)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	release, acquired, err := host.application.admissions.AcquireWorkingTreeMutation(home)
	if err != nil || !acquired {
		t.Fatalf("reserve working tree: %t, %v", acquired, err)
	}
	defer release()
	startTestRuntime(t, host)
	host.startWorkers()

	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	id := accepted.RootRunID().String()
	client := connectRuntimeHTTP(t, host, 0)
	target := protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: accepted.SessionID.String()}, Previews: new(false)}
	current, changes, err := client.WatchSession(ctx, target)
	if err != nil || current.Info.ActiveRootID != id || current.Info.Activity != protocol.SessionStatusRecovering {
		t.Fatalf("while the tree is in use: %+v, %v", current, err)
	}
	if _, err := os.Stat(filepath.Join(home, "effect.txt")); !os.IsNotExist(err) {
		t.Fatalf("effect reached a reserved tree: %v", err)
	}
	release()
	for event, err := range changes {
		if err != nil || event.Reset != nil {
			t.Fatalf("observe release: %+v, %v", event, err)
		}
		if event.Change != nil && event.Change.Info.LastRootID() == id {
			if root := event.Change.Info.LastRoot; root.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("after release: %+v", root)
			}
			return
		}
	}
	t.Fatalf("the released tree did not resume: %v", context.Cause(ctx))
}

func TestAcceptedContinuationDoesNotRepeatAnUnacknowledgedTool(t *testing.T) {
	home, stores := acceptedCrashStores(t, crashAtToolSettlement)
	correctClockDuringInvocation(t, home)
	runID := onlyAcceptedContinuation(t, stores).RootRunID()
	assertExecutedOnce := func() {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(home, "effect.txt"))
		if err != nil || string(content) != "executed" {
			t.Fatalf("Tool execution evidence=%q, error=%v", content, err)
		}
	}
	assertExecutedOnce()

	cfg := protocolRuntimeConfig(t, stores, acceptedCrashModel(t, home))
	cfg.approvalMode = approval.ModeSafe
	_, api := buildProtocolRuntime(t, cfg)
	waitForProtocolRunTerminal(t, acceptedCrashContext(t), api, runID.String())
	result, err := api.query[*protocol.RunDetail](t.Context(), "runs.get", getRunRequest(t, api, runID.String()))
	if err != nil || result.Run.Outcome == nil || result.Run.Outcome.Kind != runoutcome.Lost {
		t.Fatalf("unacknowledged attempt must conclude as lost: %+v, %v", result, err)
	}
	assertExecutedOnce()
}

func onlyAcceptedContinuation(t *testing.T, stores *persistence.Bundle) runs.AcceptedContinuation {
	t.Helper()
	roots, err := stores.AcceptedContinuations.ListRoots(t.Context())
	if err != nil || len(roots) != 1 {
		t.Fatalf("accepted roots = %+v, %v", roots, err)
	}
	value, found, err := stores.AcceptedContinuations.Find(t.Context(), roots[0].RunID)
	if err != nil || !found {
		t.Fatalf("accepted continuation for %q: found=%t err=%v", roots[0].RunID, found, err)
	}
	accepted, ok := value.(runs.AcceptedContinuation)
	if !ok {
		t.Fatalf("expected an accepted answer, got %T", value)
	}
	return accepted
}

func testAcceptedContinuationSurvivesRestart(t *testing.T, phase acceptedCrashPoint) {
	home, stores := acceptedCrashStores(t, phase)
	accepted := onlyAcceptedContinuation(t, stores)
	record, err := stores.CommandAcceptances.Lookup(t.Context(), acceptedCommandKey)
	acceptance, recorded := record.Accepted()
	if err != nil || !recorded || acceptance.Operation != runs.CommandResumeOpening || acceptance.SegmentID != accepted.Segments[len(accepted.Segments)-1].SegmentID || acceptance.UserItemID != accepted.InputItemID {
		t.Fatalf("crash lost original command acceptance: %+v,%v", record, err)
	}
	if _, err := os.Stat(filepath.Join(home, "effect.txt")); !os.IsNotExist(err) {
		t.Fatalf("unactivated Tool executed: %v", err)
	}
	before, err := stores.Sessions.Get(t.Context(), accepted.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := stores.ApprovalRules.Visible(t.Context(), accepted.SessionID, before.Workspace().ID(), approval.MaximumVisibleRules+1)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 {
		t.Fatalf("accepted rules=%+v", rules)
	}
	if _, err := stores.ApprovalRules.Remove(t.Context(), approval.RuleTarget{ID: rules[0].ID(), Version: rules[0].Stamp().Version}); err != nil {
		t.Fatal(err)
	}
	cfg := protocolRuntimeConfig(t, stores, acceptedCrashModel(t, home))
	cfg.approvalMode = approval.ModeSafe
	host, api := buildProtocolRuntime(t, cfg)
	waitForProtocolRunTerminal(t, acceptedCrashContext(t), api, accepted.RootRunID().String())
	endpoint := host.Endpoint()
	ack := recordedCommand[protocol.Responded](t, t.Context(), endpoint, delivery.RunsRespond, acceptedCommandKey)
	request := originalResponse(t, home)
	if ack.RootRunID != accepted.RootRunID().String() || ack.Delivery == nil || ack.Delivery.UserItemID != accepted.InputItemID.String() || len(ack.Resolutions) != 1 || ack.Resolutions[0].RequestID != request.Answers[0].RequestID {
		t.Fatalf("acceptance lookup after terminal=%+v", ack)
	}
	redelivered := endpoint.Invoke(t.Context(), delivery.RunsRespond, request, runCommandOptions(endpoint, acceptedCommandKey))
	if redelivered.Failure != nil {
		t.Fatalf("terminal Resume redelivery=%v", redelivered.Failure)
	}
	response := redelivered.Value.(*protocol.Responded)
	if !reflect.DeepEqual(*response, ack) {
		t.Fatalf("redelivery changed acceptance=%+v", response)
	}
	if redelivered.Events != nil {
		t.Fatal("terminal redelivery opened an observation")
	}
	changed := request
	changed.Input = []protocol.InputBlock{{Kind: protocol.InputText, Text: "different input"}}
	if failure := endpoint.Invoke(t.Context(), delivery.RunsRespond, changed, runCommandOptions(endpoint, acceptedCommandKey)).Failure; !errors.Is(failure, protocol.ErrKeyConflict) {
		t.Fatalf("changed Resume accepted=%v", failure)
	}
	value, err := api.query[*protocol.RunDetail](t.Context(), "runs.get", getRunRequest(t, api, accepted.RootRunID().String()))
	if err != nil || value.Run.Outcome == nil || value.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("revived run=%+v, outcome=%+v, %v", value, value.Run.Outcome, err)
	}

	content, err := os.ReadFile(filepath.Join(home, "effect.txt"))
	if err != nil || string(content) != "executed" {
		t.Fatalf("effect=%q, %v", content, err)
	}
	rules, err = stores.ApprovalRules.Visible(t.Context(), accepted.SessionID, before.Workspace().ID(), approval.MaximumVisibleRules+1)
	if err != nil || len(rules) != 0 {
		t.Fatalf("revival recreated forgotten rule: %+v, %v", rules, err)
	}
	remaining, err := stores.AcceptedContinuations.ListRoots(t.Context())
	if err != nil || len(remaining) != 0 {
		t.Fatalf("delivered binding retained: %+v, %v", remaining, err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	_, api, _ = openProtocolRuntime(t, acceptedCrashModel(t, home))
	after, err := api.query[*protocol.RunDetail](t.Context(), "runs.get", getRunRequest(t, api, accepted.RootRunID().String()))
	if err != nil || !reflect.DeepEqual(after, value) {
		t.Fatalf("terminal changed: %+v, %v", after, err)
	}
	content, _ = os.ReadFile(filepath.Join(home, "effect.txt"))
	if strings.Count(string(content), "executed") != 1 {
		t.Fatalf("terminal restart repeated effect: %q", content)
	}
}

func acceptedCrashStores(t *testing.T, phase acceptedCrashPoint, environment ...string) (string, *persistence.Bundle) {
	t.Helper()
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	env := append([]string{"FLAME_TEST_ACCEPTED_CRASH=" + string(phase)}, environment...)
	requireCrash(t, "TestAcceptedContinuationCrashHelper", env...)
	if phase.treePredicate() != "" {
		dropAcceptedTreeCrashTrigger(t, home)
	}
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stores.Close() })
	return home, stores
}

func TestResumeAcceptanceRollbackSurvivesAbruptRestart(t *testing.T) {
	home, stores := acceptedCrashStores(t, crashAtRollback)
	bindings, err := stores.AcceptedContinuations.ListRoots(t.Context())
	if err != nil || len(bindings) != 0 {
		t.Fatalf("rollback kept acceptance: %+v,%v", bindings, err)
	}
	record, err := stores.CommandAcceptances.Lookup(t.Context(), acceptedCommandKey)
	if _, accepted := record.Accepted(); err != nil || accepted {
		t.Fatalf("rollback kept command acceptance: %+v,%v", record, err)
	}
	cfg := protocolRuntimeConfig(t, stores, acceptedCrashModel(t, home))
	cfg.approvalMode = approval.ModeSafe
	_, api := buildProtocolRuntime(t, cfg)
	pending, err := api.query[*protocol.Page[protocol.Request]](acceptedCrashContext(t), "requests.list", protocol.ListRequestsRequest{})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("rolled back prompt=%+v,%v", pending, err)
	}
	rules, err := api.query[*protocol.Page[protocol.Rule]](t.Context(), "rules.list", protocol.ListRulesRequest{})
	if err != nil || len(rules.Data) != 0 {
		t.Fatalf("rollback kept rule=%+v,%v", rules, err)
	}
	if _, err := os.Stat(filepath.Join(home, "effect.txt")); !os.IsNotExist(err) {
		t.Fatalf("rollback executed Tool: %v", err)
	}
}

// installAcceptedCrash exits the process right after the transaction that
// commits an accepted continuation, or rolls that transaction back first for
// the rollback crash point. A cold acceptance must commit against the waiting
// head the test captured.
func installAcceptedCrash(stores *persistence.Bundle, phase acceptedCrashPoint, waitingHead *runs.ExecutionTreeHead) {
	tx := stores.Transactor
	stores.Transactor = func(ctx context.Context, apply func(context.Context) error) error {
		rollback := errors.New("test acceptance rollback")
		err := tx(ctx, func(ctx context.Context) error {
			if err := apply(ctx); err != nil {
				return err
			}
			if phase == crashAtRollback {
				bindings, err := stores.AcceptedContinuations.ListRoots(ctx)
				if err != nil {
					return err
				}
				if len(bindings) > 0 {
					return rollback
				}
			}
			return nil
		})
		if errors.Is(err, rollback) {
			os.Exit(commandCrashExit)
		}
		if err != nil {
			return err
		}
		bindings, err := stores.AcceptedContinuations.ListRoots(ctx)
		if err != nil {
			return err
		}
		if len(bindings) > 0 && (phase == crashAtAcceptance || phase == crashAtColdAcceptance) {
			if phase == crashAtColdAcceptance {
				current, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(ctx, waitingHead.RunID)
				if err != nil || !found || *waitingHead != current {
					return fmt.Errorf("writer changed before acceptance: found=%t, error=%v", found, err)
				}
			}
			os.Exit(commandCrashExit)
		}
		return nil
	}

}

// installAcceptedTreeCrashTrigger makes the selected execution-tree write call
// the crash function registered with SQLite.
func installAcceptedTreeCrashTrigger(t *testing.T, home, predicate string) {
	t.Helper()
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(t.Context(), `CREATE TRIGGER accepted_release_crash BEFORE INSERT ON execution_log WHEN `+predicate+` BEGIN SELECT test_accepted_release_crash(); END`)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
}

func registerAcceptedTreeCrash(t *testing.T) {
	t.Helper()
	if err := modernsqlite.RegisterScalarFunction("test_accepted_release_crash", 0, func(_ *modernsqlite.FunctionContext, _ []driver.Value) (driver.Value, error) {
		os.Exit(commandCrashExit)
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func dropAcceptedTreeCrashTrigger(t *testing.T, home string) {
	t.Helper()
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(t.Context(), `DROP TRIGGER accepted_release_crash`)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
}
