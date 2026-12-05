package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	runsapp "github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

func acceptedCrashModel(t *testing.T, home string) chat.Model {
	t.Helper()
	return delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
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
				return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{ID: "approved_shell", Name: "shell", Arguments: `{"command":"printf executed >> effect.txt","description":"Write the effect"}`}))
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})}
}

func TestAcceptedContinuationCrashHelper(t *testing.T) {
	phase := acceptedCrashPoint(os.Getenv("FLAME_TEST_ACCEPTED_CRASH"))
	if phase == noAcceptedCrash {
		return
	}
	predicate := phase.treePredicate()
	if predicate != "" {
		if err := modernsqlite.RegisterScalarFunction("test_accepted_release_crash", 0, func(_ *modernsqlite.FunctionContext, _ []driver.Value) (driver.Value, error) {
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	home := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	var waitingHead runsapp.ExecutionTreeHead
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
	host, api := buildProtocolRuntime(t, cfg, home)
	defer host.Close()
	if probe != "" {
		startUnrelatedRecoveryProbe(t, api, home, probe, probeStarted)
	}
	if upstream := os.Getenv(acceptedCrashMCPEnv); upstream != "" {
		runtime := &poMCPRuntime{t: t, Instance: host, api: api}
		runtime.registerContinuationMCP(upstream)
	}
	ctx := acceptedCrashContext(t)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}, Title: "accepted crash"})
	if err != nil {
		t.Fatal(err)
	}
	endpoint := host.Endpoint()
	startOptions := runCommandOptions(endpoint, "start-crash-fixture", protocol.InterruptApproval)
	startResult := endpoint.Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "write after approval"}}}, startOptions)
	if startResult.Failure != nil {
		t.Fatal(startResult.Failure)
	}
	started := startResult.Value.(*protocol.StartRunResponse)
	for _, err := range startResult.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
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
		restarted, _ := buildProtocolRuntime(t, cfg, home)
		defer restarted.Close()
		endpoint = restarted.Endpoint()
		stored, found, err := stores.Interrupts.Get(ctx, testsupport.MustRunID(started.RunID))
		if err != nil || !found {
			t.Fatalf("cold waiting handoff=%t,%v", found, err)
		}
		member, _ := stored.RootContinuation()
		waitingHead, found, err = stores.ExecutorCheckpoints.LoadExecutionTree(ctx, testsupport.MustSessionID(session.ID), member.MemberID)
		if err != nil || !found {
			t.Fatalf("cold waiting head=%t,%v", found, err)
		}
	}
	if predicate != "" {
		installAcceptedTreeCrashTrigger(t, home, predicate)
	}
	result := endpoint.Invoke(ctx, delivery.RunsResume, acceptedResumeRequest(started.RunID, pending.Data[0].Interrupts[0].ItemID), runCommandOptions(endpoint, acceptedCommandKey, protocol.InterruptApproval))
	if predicate != "" && result.Failure == nil {
		for _, err := range result.Events {
			if err != nil {
				t.Fatal(err)
			}
		}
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

const committedAnswerCount = `(SELECT count(*) FROM execution_tree_commits c, json_each(CAST(c.batch AS TEXT), '$.entries') e
	WHERE c.root_id=NEW.root_id AND json_extract(e.value, '$.kind') = 'signal_admitted' AND json_extract(e.value, '$.body.signal.wait') IS NOT NULL)`

// treePredicate selects the execution-tree write that triggers the crash; an
// empty predicate leaves the tree untouched.
func (phase acceptedCrashPoint) treePredicate() string {
	const resumeCommitted = `EXISTS (SELECT 1 FROM execution_tree_commits c, json_each(CAST(c.batch AS TEXT), '$.entries') e
		WHERE c.root_id=NEW.root_id AND json_extract(e.value, '$.kind') = 'control_requested' AND json_extract(e.value, '$.body.kind') = 'resume')`
	switch phase {
	case crashAtRelease:
		return committedAnswerCount + ` > 0`
	case crashAfterResumeCommitted:
		return resumeCommitted
	case crashAtToolSettlement:
		return resumeCommitted + ` AND json_extract(CAST(NEW.batch AS TEXT), '$.entries[#-1].kind') = 'effect_settled'`
	default:
		return ""
	}
}

const acceptedCommandKey = "resume-crash"

func runCommandOptions(endpoint *delivery.Endpoint, key string, interrupt protocol.InterruptType) protocol.CallMetadata {
	return protocol.CallMetadata{IdempotencyKey: key, IdempotencyNamespace: endpoint.StoreNamespace(), RequestMeta: interruptClientMeta(interrupt)}
}

func interruptClientMeta(interrupt protocol.InterruptType) protocol.RequestMeta {
	return protocol.RequestMeta{ProtocolVersion: new(protocol.Version), ClientCapabilities: &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{interrupt}}}
}

func acceptedResumeRequest(runID, itemID string) protocol.ResumeRunRequest {
	return protocol.ResumeRunRequest{RunID: runID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "retain this accepted input"}},
		Responses: []protocol.InterruptResponse{{ItemID: itemID, Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalApprove, Remember: &protocol.RememberScope{Scope: protocol.RememberGlobal}}}}}
}

func acceptedCrashContext(t *testing.T) context.Context {
	return delivery.WithRequestMeta(t.Context(), interruptClientMeta(protocol.InterruptApproval))
}

func TestAcceptedContinuationSurvivesAbruptRestart(t *testing.T) {
	for _, phase := range []acceptedCrashPoint{crashAtAcceptance, crashAtColdAcceptance, crashAtRelease, crashAfterResumeCommitted} {
		t.Run(string(phase), func(t *testing.T) { testAcceptedContinuationSurvivesRestart(t, phase) })
	}
}

func TestAcceptedContinuationDoesNotRepeatAnUnacknowledgedTool(t *testing.T) {
	home, stores := acceptedCrashStores(t, crashAtToolSettlement)
	bindings, err := stores.AcceptedContinuations.List(t.Context())
	if err != nil || len(bindings) != 1 {
		t.Fatalf("accepted continuation count=%d, error=%v", len(bindings), err)
	}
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
	host, api := buildProtocolRuntime(t, cfg, home)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	runID := bindings[0].RootRunID()
	waitForProtocolRunTerminal(t, acceptedCrashContext(t), api, runID.String())
	result, err := api.GetRun(t.Context(), protocol.GetRunRequest{RunID: runID.String()})
	if err != nil || result.Outcome == nil || result.Outcome.Type != runoutcome.Lost {
		t.Fatalf("unacknowledged attempt must conclude as lost: %+v, %v", result, err)
	}
	assertExecutedOnce()
}

func testAcceptedContinuationSurvivesRestart(t *testing.T, phase acceptedCrashPoint) {
	home, stores := acceptedCrashStores(t, phase)
	bindings, err := stores.AcceptedContinuations.List(t.Context())
	if err != nil || len(bindings) != 1 {
		t.Fatalf("accepted bindings=%+v, %v", bindings, err)
	}
	accepted := bindings[0]
	record, err := stores.CommandAcceptances.Lookup(t.Context(), acceptedCommandKey)
	acceptance, recorded := record.Accepted()
	if err != nil || !recorded || acceptance.Operation != runsapp.CommandResumeOpening || acceptance.SegmentID != accepted.Segments[len(accepted.Segments)-1].SegmentID || acceptance.UserItemID != accepted.InputItemID {
		t.Fatalf("crash lost original command acceptance: %+v,%v", record, err)
	}
	if _, err := os.Stat(filepath.Join(home, "effect.txt")); !os.IsNotExist(err) {
		t.Fatalf("unactivated Tool executed: %v", err)
	}
	rules, err := stores.ApprovalRules.Visible(t.Context(), accepted.SessionID, home, approval.MaximumVisibleRules+1)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 {
		t.Fatalf("accepted rules=%+v", rules)
	}
	if err := stores.ApprovalRules.Delete(t.Context(), rules[0].ID(), nil); err != nil {
		t.Fatal(err)
	}
	cfg := protocolRuntimeConfig(t, stores, acceptedCrashModel(t, home))
	cfg.approvalMode = approval.ModeSafe
	host, api := buildProtocolRuntime(t, cfg, home)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	waitForProtocolRunTerminal(t, acceptedCrashContext(t), api, accepted.RootRunID().String())
	endpoint := host.Endpoint()
	lookup := protocol.GetRunAcceptanceRequest{Namespace: endpoint.StoreNamespace(), Key: acceptedCommandKey, Operation: protocol.RunCommandResume}
	ack, err := endpoint.Call[protocol.GetRunAcceptanceRequest, *protocol.RunAcceptance](t.Context(), delivery.RunsGetAcceptance, lookup, protocol.CallMetadata{})
	if err != nil || ack.Type != protocol.RunAcceptanceAccepted || ack.SegmentID != acceptance.SegmentID.String() || ack.UserItemID != accepted.InputItemID.String() {
		t.Fatalf("acceptance lookup after terminal=%+v,%v", ack, err)
	}
	request := acceptedResumeRequest(accepted.RootRunID().String(), accepted.Pending.Bindings[0].InterruptItemID.String())
	redelivered := endpoint.Invoke(t.Context(), delivery.RunsResume, request, runCommandOptions(endpoint, acceptedCommandKey, protocol.InterruptApproval))
	if redelivered.Failure != nil {
		t.Fatalf("terminal Resume redelivery=%v", redelivered.Failure)
	}
	response := redelivered.Value.(*protocol.ResumeRunResponse)
	if response.SegmentID != ack.SegmentID || response.UserItemID == nil || *response.UserItemID != ack.UserItemID {
		t.Fatalf("redelivery changed acceptance=%+v", response)
	}
	if redelivered.Events != nil {
		t.Fatal("terminal redelivery opened an observation")
	}
	changed := request
	changed.Input = []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "different input"}}
	if failure := endpoint.Invoke(t.Context(), delivery.RunsResume, changed, runCommandOptions(endpoint, acceptedCommandKey, protocol.InterruptApproval)).Failure; !errors.Is(failure, protocol.ErrIdempotencyConflict) {
		t.Fatalf("changed Resume accepted=%v", failure)
	}
	value, err := api.GetRun(t.Context(), protocol.GetRunRequest{RunID: accepted.RootRunID().String()})
	if err != nil || value.Outcome == nil || value.Outcome.Type != runoutcome.Completed {
		t.Fatalf("revived run=%+v, outcome=%+v, %v", value, value.Outcome, err)
	}

	content, err := os.ReadFile(filepath.Join(home, "effect.txt"))
	if err != nil || string(content) != "executed" {
		t.Fatalf("effect=%q, %v", content, err)
	}
	rules, err = stores.ApprovalRules.Visible(t.Context(), accepted.SessionID, home, approval.MaximumVisibleRules+1)
	if err != nil || len(rules) != 0 {
		t.Fatalf("revival recreated forgotten rule: %+v, %v", rules, err)
	}
	remaining, err := stores.AcceptedContinuations.List(t.Context())
	if err != nil || len(remaining) != 0 {
		t.Fatalf("delivered binding retained: %+v, %v", remaining, err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	cold, api := openProtocolRuntime(t, acceptedCrashModel(t, home))
	t.Cleanup(func() { _ = cold.Close() })
	after, err := api.GetRun(t.Context(), protocol.GetRunRequest{RunID: accepted.RootRunID().String()})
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
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAcceptedContinuationCrashHelper$")
	command.Env = testsupport.CrashHelperEnvironment(t, "FLAME_TEST_ACCEPTED_CRASH="+string(phase))
	command.Env = append(command.Env, environment...)
	output, err := command.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != commandCrashExit {
		t.Fatalf("crash: %v\n%s", err, output)
	}
	if phase.treePredicate() != "" {
		db, err := persistencefixture.OpenRawSQL(home)
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.ExecContext(t.Context(), `DROP TRIGGER accepted_release_crash`)
		if err := errors.Join(err, db.Close()); err != nil {
			t.Fatal(err)
		}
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
	bindings, err := stores.AcceptedContinuations.List(t.Context())
	if err != nil || len(bindings) != 0 {
		t.Fatalf("rollback kept acceptance: %+v,%v", bindings, err)
	}
	record, err := stores.CommandAcceptances.Lookup(t.Context(), acceptedCommandKey)
	if _, accepted := record.Accepted(); err != nil || accepted {
		t.Fatalf("rollback kept command acceptance: %+v,%v", record, err)
	}
	cfg := protocolRuntimeConfig(t, stores, acceptedCrashModel(t, home))
	cfg.approvalMode = approval.ModeSafe
	host, api := buildProtocolRuntime(t, cfg, home)
	t.Cleanup(func() { _ = host.Close() })
	pending, err := api.ListInterrupts(acceptedCrashContext(t), protocol.ListInterruptsRequest{})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("rolled back prompt=%+v,%v", pending, err)
	}
	rules, err := api.ListApprovalRules(t.Context(), protocol.ListApprovalRulesRequest{})
	if err != nil || len(rules.Rules) != 0 {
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
func installAcceptedCrash(stores *persistence.Bundle, phase acceptedCrashPoint, waitingHead *runsapp.ExecutionTreeHead) {
	tx := stores.Transactor
	stores.Transactor = func(ctx context.Context, apply func(context.Context) error) error {
		rollback := errors.New("test acceptance rollback")
		err := tx(ctx, func(txCtx context.Context) error {
			if err := apply(txCtx); err != nil {
				return err
			}
			if phase == crashAtRollback {
				bindings, err := stores.AcceptedContinuations.List(txCtx)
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
		bindings, err := stores.AcceptedContinuations.List(ctx)
		if err != nil {
			return err
		}
		if len(bindings) > 0 && (phase == crashAtAcceptance || phase == crashAtColdAcceptance) {
			if phase == crashAtColdAcceptance {
				current, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(ctx, waitingHead.SessionID, waitingHead.RootID)
				if err != nil || !found || !waitingHead.SameCommit(current) {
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
	_, err = db.ExecContext(t.Context(), `CREATE TRIGGER accepted_release_crash BEFORE INSERT ON execution_tree_commits WHEN `+predicate+` BEGIN SELECT test_accepted_release_crash(); END`)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
}
