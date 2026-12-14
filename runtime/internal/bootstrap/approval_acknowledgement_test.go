package bootstrap

import (
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestApprovalModeAndItsReceiptCommitTogether(t *testing.T) {
	const setMode = delivery.Name("approval.setMode")
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	ctx := protocolLifecycleContext(t.Context())
	original, api := openProtocolRuntime(t, newReplyStub("unused"))
	t.Cleanup(func() {
		if err := original.Close(); err != nil {
			t.Error(err)
		}
	})
	initial := protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeBalanced}
	if _, err := api.SetApprovalMode(ctx, initial); err != nil {
		t.Fatal(err)
	}
	allowReceipt := refuseCommandReceipt(t, home)
	request := protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe}
	meta := protocol.CallMetadata{IdempotencyKey: "original-approval-mode"}
	if refused, err := original.Endpoint().Call[protocol.SetApprovalModeRequest, *protocol.ApprovalModeResult](ctx, setMode, request, meta); refused != nil || err == nil {
		t.Fatalf("mode write with a refused receipt = %+v, %v", refused, err)
	}
	if current, err := api.GetApprovalMode(ctx); err != nil || current.Mode != initial.Mode {
		t.Fatalf("approval mode after rejected transaction = %+v, %v; want %s", current, err, initial.Mode)
	}
	allowReceipt()
	if err := original.Close(); err != nil {
		t.Fatal(err)
	}

	restarted, api := openProtocolRuntime(t, newReplyStub("unused"))
	t.Cleanup(func() {
		if err := restarted.Close(); err != nil {
			t.Error(err)
		}
	})
	setOriginal := func() {
		t.Helper()
		result, err := restarted.Endpoint().Call[protocol.SetApprovalModeRequest, *protocol.ApprovalModeResult](ctx, setMode, request, meta)
		if err != nil || result.Mode != request.Mode {
			t.Fatalf("original keyed mode = %+v, %v; want %s", result, err, request.Mode)
		}
	}
	setOriginal()
	if _, err := api.SetApprovalMode(ctx, initial); err != nil {
		t.Fatal(err)
	}
	setOriginal()
	if current, err := api.GetApprovalMode(ctx); err != nil || current.Mode != initial.Mode {
		t.Fatalf("replay changed the newer mode = %+v, %v; want %s", current, err, initial.Mode)
	}
}

func TestManualPlanModeSurvivesRestartWithoutPinningTheDefault(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	ctx := protocolLifecycleContext(t.Context())
	host, api := openProtocolRuntime(t, newReplyStub("unused"))
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Manual planning"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Title: "Regular"})
	if err != nil {
		t.Fatal(err)
	}
	set := func(enabled bool, key string) protocol.OperationResult {
		return host.Endpoint().Invoke(ctx, delivery.Name("approval.setPlanMode"),
			protocol.SetPlanModeRequest{SessionID: session.ID, Enabled: enabled}, protocol.CallMetadata{IdempotencyKey: key})
	}
	check := func(id string, want protocol.SessionApprovalMode) {
		t.Helper()
		mode, err := api.GetSessionApprovalMode(ctx, protocol.GetSessionRequest{SessionID: id})
		if err != nil || mode.Mode != want {
			t.Fatalf("session %q mode = %+v, %v; want %s", id, mode, err, want)
		}
	}
	allowReceipt := refuseCommandReceipt(t, home)
	if result := set(true, "manual-plan-enter"); result.Failure == nil {
		t.Fatal("entered plan mode without a receipt")
	}
	check(session.ID, protocol.SessionApprovalModeBalanced)
	allowReceipt()
	if result := set(true, "manual-plan-enter"); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	if _, err := api.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeAuto}); err != nil {
		t.Fatal(err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	host, api = openProtocolRuntime(t, newReplyStub("unused"))
	check(session.ID, protocol.SessionApprovalModePlan)
	check(other.ID, protocol.SessionApprovalModeAuto)
	if result := set(false, "manual-plan-leave"); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	if result := set(true, "manual-plan-enter"); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	check(session.ID, protocol.SessionApprovalModeAuto)
}

func TestApprovalRuleCreationAndRemovalCommitWithTheirReceipts(t *testing.T) {
	const (
		setRule    = delivery.Name("approval.setRule")
		forgetRule = delivery.Name("approval.forgetRule")
	)
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	ctx := protocolLifecycleContext(t.Context())
	host, api := openProtocolRuntime(t, newReplyStub("unused"))
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	rule := protocol.SetApprovalRuleRequest{
		Scope:    protocol.ApprovalRuleScopeGlobal,
		Tool:     protocol.ToolRef{Type: protocol.ToolRefBuiltIn, Name: string(builtin.Read)},
		Subject:  protocol.ApprovalSubject{Type: protocol.ApprovalSubjectExact, Value: "reviewed-notes.txt"},
		Decision: protocol.ApprovalRuleDecisionDeny,
	}
	rules := func(count int) []protocol.ApprovalRule {
		t.Helper()
		result, err := api.ListApprovalRules(ctx, protocol.ListApprovalRulesRequest{})
		if err != nil || len(result.Rules) != count {
			t.Fatalf("approval rules = %+v, %v; want %d", result, err, count)
		}
		return result.Rules
	}
	add := func() protocol.OperationResult {
		return host.Endpoint().Invoke(ctx, setRule, rule, protocol.CallMetadata{IdempotencyKey: "original-rule-addition"})
	}
	allowReceipt := refuseCommandReceipt(t, home)
	if result := add(); result.Failure == nil {
		t.Fatal("added a rule despite a refused receipt")
	}
	rules(0)
	allowReceipt()
	if result := add(); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	forget := protocol.ForgetApprovalRuleRequest{ID: rules(1)[0].ID}
	remove := func() protocol.OperationResult {
		return host.Endpoint().Invoke(ctx, forgetRule, forget, protocol.CallMetadata{IdempotencyKey: "original-rule-removal"})
	}
	allowReceipt = refuseCommandReceipt(t, home)
	if result := remove(); result.Failure == nil {
		t.Fatal("removed a rule despite a refused receipt")
	}
	rules(1)
	allowReceipt()
	if result := remove(); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	if result := add(); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	rules(0)
	if err := api.SetApprovalRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if result := remove(); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	rules(1)
}
