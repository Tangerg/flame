package bootstrap

import (
	"errors"
	"slices"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func reviewedPolicy(t *testing.T, api *protocolFixture) *protocol.Policy {
	t.Helper()
	value, err := api.query[*protocol.Policy](t.Context(), "policy.get", struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func reviewedMode(t *testing.T, api *protocolFixture, id string) *protocol.EffectiveMode {
	t.Helper()
	value, err := api.query[*protocol.EffectiveMode](t.Context(), "policy.effective", protocol.GetSessionRequest{SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestApprovalModeAndItsReceiptCommitTogether(t *testing.T) {
	const setMode = delivery.Name("policy.setMode")
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()
	original, api, _ := openProtocolRuntime(t, newReplyStub("unused"))
	initial := protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, api).Version, Mode: protocol.ApprovalModeBalanced}
	if _, err := api.command[*protocol.Policy](ctx, "policy.setMode", initial); err != nil {
		t.Fatal(err)
	}
	allowReceipt := refuseCommandReceipt(t, home)
	request := protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, api).Version, Mode: protocol.ApprovalModeSafe}
	meta := protocol.CommandOptions{IdempotencyKey: "original-approval-mode"}
	if refused, err := original.Endpoint().Call[protocol.SetApprovalModeRequest, *protocol.Policy](ctx, setMode, request, meta); refused != nil || err == nil {
		t.Fatalf("mode write with a refused receipt = %+v, %v", refused, err)
	}
	if current, err := api.query[*protocol.Policy](ctx, "policy.get", struct{}{}); err != nil || current.Mode != initial.Mode {
		t.Fatalf("approval mode after rejected transaction = %+v, %v; want %s", current, err, initial.Mode)
	}
	allowReceipt()
	if err := original.Close(); err != nil {
		t.Fatal(err)
	}

	restarted, api, _ := openProtocolRuntime(t, newReplyStub("unused"))
	setOriginal := func() {
		t.Helper()
		result, err := restarted.Endpoint().Call[protocol.SetApprovalModeRequest, *protocol.Policy](ctx, setMode, request, meta)
		if err != nil || result.Mode != request.Mode {
			t.Fatalf("original keyed mode = %+v, %v; want %s", result, err, request.Mode)
		}
	}
	setOriginal()
	if _, err := api.command[*protocol.Policy](ctx, "policy.setMode", initial); !errors.Is(err, protocol.ErrVersionConflict) {
		t.Fatalf("stale mode write after restart = %v", err)
	}
	initial.Version = reviewedPolicy(t, api).Version
	if _, err := api.command[*protocol.Policy](ctx, "policy.setMode", initial); err != nil {
		t.Fatal(err)
	}
	setOriginal()
	if current, err := api.query[*protocol.Policy](ctx, "policy.get", struct{}{}); err != nil || current.Mode != initial.Mode {
		t.Fatalf("replay changed the newer mode = %+v, %v; want %s", current, err, initial.Mode)
	}
}

func TestManualPlanModeSurvivesRestartWithoutPinningTheDefault(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()
	host, api, _ := openProtocolRuntime(t, newReplyStub("unused"))
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Manual planning"}})
	if err != nil {
		t.Fatal(err)
	}
	other, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Regular"}})
	if err != nil {
		t.Fatal(err)
	}
	enter := protocol.SetPlanModeRequest{SessionID: session.ID, Version: reviewedMode(t, api, session.ID).Version, Enabled: true}
	set := func(req protocol.SetPlanModeRequest, key string) protocol.OperationResult {
		return host.Endpoint().Invoke(ctx, delivery.Name("policy.setPlanMode"), req, protocol.CommandOptions{IdempotencyKey: key})
	}
	check := func(id string, want protocol.ApprovalMode, plan bool) {
		t.Helper()
		mode, err := api.query[*protocol.EffectiveMode](ctx, "policy.effective", protocol.GetSessionRequest{SessionID: id})
		if err != nil || mode.Base != want || mode.PlanOnly != plan {
			t.Fatalf("session %q mode = %+v, %v; want %s", id, mode, err, want)
		}
	}
	allowReceipt := refuseCommandReceipt(t, home)
	if result := set(enter, fixtureCommandKey("manual-plan-enter")); result.Failure == nil {
		t.Fatal("entered plan mode without a receipt")
	}
	check(session.ID, protocol.ApprovalModeBalanced, false)
	allowReceipt()
	if result := set(enter, fixtureCommandKey("manual-plan-enter")); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	if _, err := api.command[*protocol.Policy](ctx, "policy.setMode", protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, api).Version, Mode: protocol.ApprovalModeAuto}); err != nil {
		t.Fatal(err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	host, api, _ = openProtocolRuntime(t, newReplyStub("unused"))
	check(session.ID, protocol.ApprovalModeAuto, true)
	check(other.ID, protocol.ApprovalModeAuto, false)
	if result := set(protocol.SetPlanModeRequest{SessionID: session.ID, Version: reviewedMode(t, api, session.ID).Version}, fixtureCommandKey("manual-plan-leave")); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	if result := set(enter, fixtureCommandKey("manual-plan-enter")); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	if result := set(enter, fixtureCommandKey("stale-plan-write")); !errors.Is(result.Failure, protocol.ErrVersionConflict) {
		t.Fatalf("pre-entry plan version became valid again: %+v", result)
	}
	check(session.ID, protocol.ApprovalModeAuto, false)
}

func TestApprovalRuleCreationAndRemovalCommitWithTheirReceipts(t *testing.T) {
	const (
		setRule    = delivery.Name("rules.put")
		forgetRule = delivery.Name("rules.remove")
	)
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()
	host, api, _ := openProtocolRuntime(t, newReplyStub("unused"))
	rule := protocol.PutRuleRequest{Spec: protocol.RuleSpec{
		RuleScope: protocol.RuleScope{Scope: protocol.ApprovalRuleScopeGlobal},
		Tool:      reviewedBuiltin(t, api, builtin.Read),
		Subject:   protocol.MatchSubject{Kind: protocol.ApprovalSubjectExact, Field: protocol.MatchPath, WorkspaceID: testWorkspaceID(t, api, home), Value: "reviewed-notes.txt"},
		Decision:  protocol.ApprovalRuleDecisionDeny,
	}}
	rules := func(count int) []protocol.Rule {
		t.Helper()
		result, err := api.query[*protocol.Page[protocol.Rule]](ctx, "rules.list", protocol.ListRulesRequest{})
		if err != nil || len(result.Data) != count {
			t.Fatalf("approval rules = %+v, %v; want %d", result, err, count)
		}
		return result.Data
	}
	add := func() protocol.OperationResult {
		return host.Endpoint().Invoke(ctx, setRule, rule, protocol.CommandOptions{IdempotencyKey: "original-rule-addition"})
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
	saved := rules(1)[0]
	if _, err := api.command[*protocol.Rule](ctx, "rules.put", rule); !errors.Is(err, protocol.ErrRuleConflict) {
		t.Fatalf("a second rule about the same calls: %v", err)
	}
	replacement := protocol.PutRuleRequest{Spec: rule.Spec, Replaces: &protocol.RuleTarget{RuleID: saved.ID, Version: saved.Version}}
	replacement.Spec.Decision = protocol.ApprovalRuleDecisionAllow
	replaced, err := api.command[*protocol.Rule](ctx, "rules.put", replacement)
	if err != nil || replaced.ID != saved.ID || !replaced.CreatedAt.Equal(saved.CreatedAt) || replaced.Version == saved.Version || replaced.Decision != protocol.ApprovalRuleDecisionAllow {
		t.Fatalf("replacing rule %+v = %+v, %v", saved, replaced, err)
	}
	if _, err := api.command[*protocol.Rule](ctx, "rules.put", replacement); !errors.Is(err, protocol.ErrVersionConflict) {
		t.Fatalf("replacing a rule that changed meanwhile: %v", err)
	}
	rules(1)
	forget := protocol.RuleTarget{RuleID: replaced.ID, Version: replaced.Version}
	remove := func() protocol.OperationResult {
		return host.Endpoint().Invoke(ctx, forgetRule, forget, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("original-rule-removal")})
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
	if _, err := api.command[*protocol.Rule](ctx, "rules.put", rule); err != nil {
		t.Fatal(err)
	}
	if result := remove(); result.Failure != nil {
		t.Fatal(result.Failure)
	}
	rules(1)
}

func reviewedBuiltin(t *testing.T, api *protocolFixture, name builtin.Name) protocol.ToolID {
	t.Helper()
	tools, err := api.toolsFrom(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(tools, func(tool protocol.Tool) bool { return tool.Identity.Name == string(name) })
	if index < 0 {
		t.Fatalf("runtime did not publish built-in %q", name)
	}
	return tools[index].Identity
}
