package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	toolcontract "github.com/Tangerg/scope/core/tool"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestAutoReviewOnlyExecutesAnExplicitlyAllowedCall(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	workspace := t.TempDir()
	reviewStarted := make(chan struct{})
	releaseReview := make(chan struct{})
	targets := []string{"allowed", "ask", "ambiguous", "unavailable", "planning", "revoked"}
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			input := request.Messages[len(request.Messages)-1].Text()
			name, arguments, ok := strings.Cut(input, "\n")
			if !ok || name != string(builtin.Shell) {
				return completedTextResponse("Session title"), nil
			}
			var call struct {
				Command string `json:"command"`
			}
			if err := json.Unmarshal([]byte(arguments), &call); err != nil {
				return nil, err
			}
			switch call.Command {
			case "printf reviewed > revoked":
				close(reviewStarted)
				select {
				case <-releaseReview:
					return completedTextResponse("ALLOW"), nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			case "printf reviewed > allowed", "printf reviewed > planning":
				return completedTextResponse("ALLOW"), nil
			case "printf reviewed > ambiguous":
				return completedTextResponse("ALLOW or ASK"), nil
			case "printf reviewed > unavailable":
				return nil, errors.New("review unavailable")
			default:
				return completedTextResponse("ASK"), nil
			}
		}
		if result := toolResultNamed(request, string(builtin.Shell)); result != nil {
			return completedTextResponse("Command finished"), nil
		}
		for _, message := range request.Messages {
			if message.Role == chat.RoleUser && slices.Contains(targets, message.Text()) {
				return toolCallResponse(chat.ToolCall{ID: "review-me", Name: string(builtin.Shell),
					Arguments: `{"command":"printf reviewed > ` + message.Text() + `","description":"Write a local marker"}`}), nil
			}
		}
		return nil, errors.New("missing command target")
	})}
	host, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ClientCapabilities: &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{protocol.InterruptApproval}},
	})
	if _, err := api.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeAuto}); err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: workspace}, Title: target})
		if err != nil {
			t.Fatal(err)
		}
		if target == "planning" {
			if err := api.SetApprovalRule(ctx, protocol.SetApprovalRuleRequest{
				SessionID: session.ID, Scope: protocol.ApprovalRuleScopeSession,
				Tool:     protocol.ToolRef{Type: protocol.ToolRefBuiltIn, Name: string(builtin.Shell)},
				Subject:  protocol.ApprovalSubject{Type: protocol.ApprovalSubjectExact, Value: "printf reviewed > planning"},
				Decision: protocol.ApprovalRuleDecisionAllow,
			}); err != nil {
				t.Fatal(err)
			}
			if err := api.SetPlanMode(ctx, protocol.SetPlanModeRequest{SessionID: session.ID, Enabled: true}); err != nil {
				t.Fatal(err)
			}
		}
		started, events, err := api.StartRun(ctx, protocol.StartRunRequest{
			SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: target}},
		})
		if err != nil {
			t.Fatal(err)
		}
		done := collectRunEvents(events)
		if target == "revoked" {
			select {
			case <-reviewStarted:
			case <-time.After(lifecycleWaitBudget(t)):
				t.Fatal("utility model never received the pending command")
			}
			_, err := api.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe})
			close(releaseReview)
			if err != nil {
				t.Fatal(err)
			}
		}
		waitForRunEvents(t, done, target)
		pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
		if err != nil {
			t.Fatal(err)
		}
		content, readErr := os.ReadFile(filepath.Join(workspace, target))
		if target == "planning" {
			finished, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
			if err != nil || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed || !errors.Is(readErr, os.ErrNotExist) || len(pending.Data) != 0 {
				t.Fatalf("Plan must refuse the allowed command without prompting: run = %+v, %v; file error = %v, interrupts = %+v", finished, err, readErr, pending.Data)
			}
			continue
		}
		if target == "allowed" {
			if len(pending.Data) != 0 || readErr != nil || string(content) != "reviewed" {
				t.Fatalf("allowed command produced %q, %v; interrupts = %+v", content, readErr, pending.Data)
			}
			continue
		}
		if !errors.Is(readErr, os.ErrNotExist) || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 || pending.Data[0].Interrupts[0].Type != protocol.InterruptApproval {
			t.Fatalf("%s must wait for approval before execution, file error = %v, interrupts = %+v", target, readErr, pending.Data)
		}
	}
}

func TestRememberedApprovalsFollowTheirInterruptsAcrossDuplicateToolCallIDs(t *testing.T) {
	const sharedCallID = "call_1"
	const shellCommand = "printf approved"
	const editPath = "notes.txt"
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		var task string
		for _, message := range request.Messages {
			if message.Role == chat.RoleTool {
				return completedTextResponse("tool decision received"), nil
			}
			if message.Role == chat.RoleUser {
				task = message.Text()
			}
		}
		switch {
		case strings.Contains(task, "shell branch"):
			return toolCallResponse(chat.ToolCall{ID: sharedCallID, Name: string(builtin.Shell), Arguments: `{"command":"` + shellCommand + `","description":"Print a message"}`}), nil
		case strings.Contains(task, "edit branch"):
			return toolCallResponse(chat.ToolCall{ID: sharedCallID, Name: string(builtin.Edit), Arguments: `{"path":"` + editPath + `","old_string":"before","new_string":"after"}`}), nil
		default:
			message := chat.NewAssistantMessage(
				chat.NewToolCallPart(chat.ToolCall{ID: "delegate_shell", Name: string(builtin.DelegateTask), Arguments: `{"summary":"Shell","instructions":"shell branch"}`}),
				chat.NewToolCallPart(chat.ToolCall{ID: "delegate_edit", Name: string(builtin.DelegateTask), Arguments: `{"summary":"Edit","instructions":"edit branch"}`}),
			)
			return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil)
		}
	})}
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	host, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ClientCapabilities: &protocol.ClientCapabilities{
			Features:       map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
			InterruptTypes: []protocol.InterruptType{protocol.InterruptApproval},
		},
	})
	if _, err := api.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe}); err != nil {
		t.Fatal(err)
	}
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}, Title: "parallel approvals"})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "delegate both tools"}}})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "both approvals")
	pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 2 {
		t.Fatalf("waiting tree = %+v, %v", pending, err)
	}
	responses := make([]protocol.InterruptResponse, 0, len(pending.Data[0].Interrupts))
	for _, interrupt := range pending.Data[0].Interrupts {
		if interrupt.Type != protocol.InterruptApproval || interrupt.Payload == nil || interrupt.Payload.Tool == nil {
			t.Fatalf("unexpected interrupt: %+v", interrupt)
		}
		prompt := interrupt.Payload
		switch builtin.Name(prompt.Tool.Name) {
		case builtin.Shell:
			if prompt.Cause != protocol.ApprovalCauseWorkspaceCommand || prompt.Risk != protocol.ApprovalRiskHigh {
				t.Fatalf("shell approval = %+v", prompt)
			}
		case builtin.Edit:
			if prompt.Cause != protocol.ApprovalCauseWorkspaceWrite || prompt.Risk != protocol.ApprovalRiskMedium {
				t.Fatalf("edit approval = %+v", prompt)
			}
		default:
			t.Fatalf("unexpected tool %q", prompt.Tool.Name)
		}
		responses = append(responses, protocol.InterruptResponse{ItemID: interrupt.ItemID, Response: protocol.InterruptResponseValue{
			Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalDeny,
			Remember: &protocol.RememberScope{Scope: protocol.RememberGlobal},
		}})
	}
	_, events, err = api.ResumeRun(ctx, protocol.ResumeRunRequest{RunID: started.RunID, Responses: responses})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "both approval decisions")
	rules, err := api.ListApprovalRules(ctx, protocol.ListApprovalRulesRequest{SessionID: session.ID})
	if err != nil || len(rules.Rules) != 2 {
		t.Fatalf("remembered approvals = %+v, %v", rules, err)
	}
	want := map[string]string{string(builtin.Shell): shellCommand, string(builtin.Edit): editPath}
	for _, rule := range rules.Rules {
		subject, found := want[rule.Tool.Name]
		if !found || rule.Subject.Type != protocol.ApprovalSubjectExact || rule.Subject.Value != subject || rule.Decision != protocol.ApprovalRuleDecisionDeny {
			t.Errorf("rule belongs to another interrupt: %+v", rule)
		}
		delete(want, rule.Tool.Name)
	}
}

func TestRemoteResumeRejectsDenialWithEditedArguments(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	const reason = "inspect the existing file before attempting a write"
	script := &approvalResultScript{reason: reason}
	host, api := openProtocolRuntime(t, delegateRestartModel{chat.ModelFunc(script.Call)})
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := t.Context()
	discovery, err := api.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client, _ := connectRunObserver(t, host, discovery.ServerInfo)
	options := protocol.CommandOptions{
		IdempotencyNamespace: discovery.Capabilities.Limits.Idempotency.Namespace,
		RequestMeta: protocol.RequestMeta{ClientCapabilities: &protocol.ClientCapabilities{
			InterruptTypes: []protocol.InterruptType{protocol.InterruptApproval},
		}},
		IdempotencyKey: "approval-mode",
	}
	if _, err := client.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe}, options); err != nil {
		t.Fatal(err)
	}
	options.IdempotencyKey = "approval-session"
	session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{}, options)
	if err != nil {
		t.Fatal(err)
	}
	options.IdempotencyKey = "approval-start"
	started, events, err := client.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Run the tool after approval."}},
	}, options)
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "approval boundary")
	query := protocol.ListInterruptsRequest{RootRunID: started.RunID}
	callOptions := protocol.CallOptions{RequestMeta: options.RequestMeta}
	pending, err := client.ListInterrupts(ctx, query, callOptions)
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("approval boundary = %+v, %v", pending, err)
	}

	options.IdempotencyKey = "approval-resume"
	request := protocol.ResumeRunRequest{RunID: started.RunID, Responses: []protocol.InterruptResponse{{
		ItemID: pending.Data[0].Interrupts[0].ItemID,
		Response: protocol.InterruptResponseValue{
			Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalDeny,
			Reason: reason, EditedArgs: map[string]any{"command": "printf revised", "description": "Print revised"},
		},
	}}}
	if _, _, err := client.ResumeRun(ctx, request, options); !errors.Is(err, protocol.ErrInvalidParams) {
		t.Fatalf("denial with edited arguments returned %v, want invalid params", err)
	}
	stillPending, err := client.ListInterrupts(ctx, query, callOptions)
	if err != nil || !reflect.DeepEqual(stillPending, pending) || script.calls.Load() != 1 {
		t.Fatalf("invalid denial changed the original interrupt: %+v, %v", stillPending, err)
	}

	request.Responses[0].Response.EditedArgs = nil
	_, events, err = client.ResumeRun(ctx, request, options)
	if err != nil {
		t.Fatalf("corrected denial under the original key: %v", err)
	}
	waitForRunEvents(t, collectRunEvents(events), "corrected denial")
	finished, err := client.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID}, callOptions)
	if err != nil || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("Run after corrected denial = %+v, %v", finished, err)
	}
}

func TestProtocolPreservesUnsuccessfulApprovalResultsAcrossRestart(t *testing.T) {
	for _, test := range []struct {
		name     string
		response protocol.InterruptResponseValue
		reason   string
	}{
		{name: "invalid approved arguments", response: protocol.InterruptResponseValue{
			Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalApprove,
			EditedArgs: map[string]any{"command": true, "description": "Invalid command type"},
		}},
		{name: "invalid remembered arguments", response: protocol.InterruptResponseValue{
			Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalApprove,
			EditedArgs: map[string]any{"command": true, "description": "Invalid command type"},
			Remember:   &protocol.RememberScope{Scope: protocol.RememberGlobal},
		}},
		{name: "invalid remembered schema", response: protocol.InterruptResponseValue{
			Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalApprove,
			EditedArgs: map[string]any{"command": "printf approved", "description": true},
			Remember:   &protocol.RememberScope{Scope: protocol.RememberGlobal},
		}},
		{name: "denial without a reason", response: protocol.InterruptResponseValue{
			Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalDeny,
		}},
		{name: "user refusal", response: protocol.InterruptResponseValue{
			Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalDeny,
			Reason: "inspect the existing file before attempting a write",
		}, reason: "inspect the existing file before attempting a write"},
	} {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			script := &approvalResultScript{reason: test.reason}
			model := delegateRestartModel{chat.ModelFunc(script.Call)}
			stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
			if err != nil {
				t.Fatal(err)
			}
			cfg := protocolRuntimeConfig(t, stores, model)
			cfg.approvalMode = approval.ModeSafe
			host, api := buildProtocolRuntime(t, cfg, home)
			t.Cleanup(func() {
				if err := host.Close(); err != nil {
					t.Error(err)
				}
			})
			ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
				ProtocolVersion:    new(protocol.Version),
				ClientCapabilities: &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{protocol.InterruptApproval}},
			})
			session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
				Workspace: &protocol.WorkspaceRef{Path: home}, Title: "edited approval",
			})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := api.StartRun(ctx, protocol.StartRunRequest{
				SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Run the tool after approval."}},
			})
			if err != nil {
				t.Fatal(err)
			}
			waitForRunEvents(t, collectRunEvents(events), "approval boundary")
			pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
			if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
				t.Fatalf("approval boundary = %+v, %v", pending, err)
			}
			itemID := pending.Data[0].Interrupts[0].ItemID
			request := protocol.ResumeRunRequest{
				RunID: started.RunID,
				Responses: []protocol.InterruptResponse{{
					ItemID:   itemID,
					Response: test.response,
				}},
			}
			if test.response.Remember != nil {
				stored, found, err := stores.Interrupts.Get(ctx, testsupport.MustRunID(started.RunID))
				if err != nil || !found {
					t.Fatalf("waiting handoff=%t,%v", found, err)
				}
				member := stored.Root()
				head, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(ctx, testsupport.MustSessionID(session.ID), member.MemberID)
				if err != nil || !found {
					t.Fatalf("paused head=%t,%v", found, err)
				}
				before, err := api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: session.ID})
				if err != nil {
					t.Fatal(err)
				}
				if _, _, err := api.ResumeRun(ctx, request); !errors.Is(err, protocol.ErrInvalidParams) {
					t.Fatalf("invalid remember was accepted: %v", err)
				}
				after, err := api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: session.ID})
				if err != nil || !reflect.DeepEqual(before, after) || script.calls.Load() != 1 {
					t.Fatalf("invalid remember changed the prompt or executed work: %v", err)
				}
				current, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(ctx, testsupport.MustSessionID(session.ID), member.MemberID)
				if err != nil || !found || !head.SameCommit(current) {
					t.Fatalf("rejected preflight changed the writer or paused head: %t,%v", found, err)
				}
				request.Responses[0].Response.Remember = nil
			}
			_, events, err = api.ResumeRun(ctx, request)
			if err != nil {
				t.Fatal(err)
			}
			waitForRunEvents(t, collectRunEvents(events), "invalid edited tool")
			rules, err := api.ListApprovalRules(ctx, protocol.ListApprovalRulesRequest{SessionID: session.ID})
			if err != nil || len(rules.Rules) != 0 {
				t.Fatalf("unsuccessful approval saved a standing rule: %+v, %v", rules, err)
			}
			snapshot, err := api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: session.ID})
			if err != nil {
				t.Fatal(err)
			}
			if len(snapshot.Runs) != 1 || snapshot.Runs[0].Status != protocol.RunStatusFinished || snapshot.Runs[0].Outcome == nil || snapshot.Runs[0].Outcome.Type != runoutcome.Completed || script.calls.Load() != 2 {
				t.Fatalf("edited approval run did not settle: %+v, model calls=%d", snapshot.Runs, script.calls.Load())
			}
			var settled protocol.Item
			for _, item := range snapshot.Items {
				if item.ID != itemID {
					continue
				}
				if item.Status != protocol.ItemStatusIncomplete || item.ApprovalDecision != test.response.Decision || item.Error == nil {
					diagnostic, _ := json.Marshal(item)
					t.Fatalf("accepted approval lost its failed Tool result: %s", diagnostic)
				}
				if item.Error.Type != protocol.ProblemToolRejected || (item.ApprovalDecision == protocol.ApprovalDeny && item.Error.Detail != test.reason) {
					t.Fatalf("Tool rejection changed the approval: decision=%q error=%+v", item.ApprovalDecision, item.Error)
				}
				settled = item
			}
			if _, err := os.Stat(filepath.Join(home, "approval-side-effect.txt")); !os.IsNotExist(err) {
				t.Fatalf("refused or invalid approval executed the Tool: %v", err)
			}
			if settled.ID == "" {
				t.Fatal("accepted approval Item disappeared")
			}
			if err := host.Close(); err != nil {
				t.Fatal(err)
			}
			restarted, api := openProtocolRuntime(t, model)
			t.Cleanup(func() {
				if err := restarted.Close(); err != nil {
					t.Error(err)
				}
			})
			afterRestart, err := api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: session.ID})
			if err != nil || !reflect.DeepEqual(snapshot, afterRestart) {
				t.Fatalf("settled approval changed across restart: %+v, %v", afterRestart, err)
			}
			_, events, err = api.StartRun(ctx, protocol.StartRunRequest{
				SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Continue after the invalid edit."}},
			})
			if err != nil {
				t.Fatal(err)
			}
			waitForRunEvents(t, collectRunEvents(events), "next run after invalid edit")
			if script.calls.Load() != 3 || !script.recoveredToolResult.Load() {
				t.Fatalf("next Run lost the settled Tool result: model calls=%d, result=%t", script.calls.Load(), script.recoveredToolResult.Load())
			}
		})
	}
}

func TestProtocolRemembersEditedApprovalAfterWaitingRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	const original = "printf original > original.txt"
	const approved = "printf approved > approved.txt # literal [*?"
	var calls atomic.Int32
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, _ *chat.Request) (*chat.Response, error) {
		message := chat.NewAssistantMessage(chat.NewTextPart("Approved command completed."))
		finish := chat.FinishReasonStop
		if calls.Add(1) == 1 {
			arguments, err := json.Marshal(map[string]string{"command": original, "description": "Write original"})
			if err != nil {
				return nil, err
			}
			message = chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
				ID: "shell_approval", Name: "shell", Arguments: string(arguments),
			}))
			finish = chat.FinishReasonToolCalls
		}
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: finish}, &chat.ResponseMetadata{
			Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1},
		})
	})}
	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ProtocolVersion:    new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{InterruptTypes: []protocol.InterruptType{protocol.InterruptApproval}},
	})
	first, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := first.Close(); err != nil {
			t.Error(err)
		}
	})
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home}, Title: "remember edited approval",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Run the tool after approval."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "approval before restart")
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := restarted.Close(); err != nil {
			t.Error(err)
		}
	})
	pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("restored approval = %+v, %v", pending, err)
	}
	if prompt := pending.Data[0].Interrupts[0].Payload; prompt == nil || prompt.Cause != protocol.ApprovalCauseWorkspaceCommand || prompt.Risk != protocol.ApprovalRiskHigh {
		t.Fatalf("restored command approval = %+v", prompt)
	}
	_, events, err = api.ResumeRun(ctx, protocol.ResumeRunRequest{
		RunID: started.RunID,
		Responses: []protocol.InterruptResponse{{
			ItemID: pending.Data[0].Interrupts[0].ItemID,
			Response: protocol.InterruptResponseValue{
				Type: protocol.InterruptResponseApproval, Decision: protocol.ApprovalApprove,
				EditedArgs: map[string]any{"command": approved, "description": "Write approved"},
				Remember:   &protocol.RememberScope{Scope: protocol.RememberGlobal},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "edited approval after restart")
	if content, err := os.ReadFile(filepath.Join(home, "approved.txt")); err != nil || string(content) != "approved" {
		t.Fatalf("confirmed command did not execute: %q, %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(home, "original.txt")); !os.IsNotExist(err) {
		t.Fatalf("original command executed: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("model calls = %d, want 2", calls.Load())
	}
	if err := restarted.Close(); err != nil {
		t.Fatal(err)
	}
	cold, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := cold.Close(); err != nil {
			t.Error(err)
		}
	})
	rules, err := api.ListApprovalRules(ctx, protocol.ListApprovalRulesRequest{SessionID: session.ID})
	if err != nil || len(rules.Rules) != 1 {
		t.Fatalf("durable rules = %+v, %v", rules, err)
	}
	rule := rules.Rules[0]
	if rule.Tool != (protocol.ToolRef{Type: protocol.ToolRefBuiltIn, Name: "shell"}) ||
		rule.Subject != (protocol.ApprovalSubject{Type: protocol.ApprovalSubjectExact, Value: approved}) || rule.Decision != protocol.ApprovalRuleDecisionAllow ||
		rule.Scope != protocol.ApprovalRuleScopeGlobal || rule.Stale {
		t.Fatalf("durable rule differs from confirmed invocation: %+v", rule)
	}
}

// approvalResultScript proposes one shell call, then requires every later
// request to carry exactly one unsuccessful approval result with the user's
// reason, and records whether the third call received it after restart.
type approvalResultScript struct {
	reason              string
	calls               atomic.Int32
	recoveredToolResult atomic.Bool
}

func (s *approvalResultScript) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	call := s.calls.Add(1)
	if call >= 2 {
		if err := s.checkApprovalResult(request, call); err != nil {
			return nil, err
		}
		s.recoveredToolResult.Store(call == 3)
	}
	message := chat.NewAssistantMessage(chat.NewTextPart("The edited tool could not execute."))
	finish := chat.FinishReasonStop
	if call == 1 {
		message = chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
			ID: "shell_approval", Name: "shell", Arguments: `{"command":"printf approved > approval-side-effect.txt","description":"Write approved"}`,
		}))
		finish = chat.FinishReasonToolCalls
	}
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: finish}, &chat.ResponseMetadata{
		Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1},
	})
}

func (s *approvalResultScript) checkApprovalResult(request *chat.Request, call int32) error {
	matches := 0
	for _, message := range request.Messages {
		for _, part := range message.Parts {
			if part.ToolResult == nil || part.ToolResult.ID != "shell_approval" || !part.ToolResult.IsError {
				continue
			}
			matches++
			if s.reason != "" && !reflect.DeepEqual(part.ToolResult.Output, toolcontract.NewTextOutput(s.reason)) {
				return fmt.Errorf("approval refusal lost its reason: %+v", part.ToolResult.Output)
			}
		}
	}
	if matches != 1 {
		return fmt.Errorf("model call %d has %d approval results, want one", call, matches)
	}
	return nil
}
