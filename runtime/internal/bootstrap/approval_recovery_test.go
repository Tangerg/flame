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
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func TestAutoReviewOnlyExecutesAnExplicitlyAllowedCall(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	workspace := t.TempDir()
	reviewStarted := make(chan struct{})
	releaseReview := make(chan struct{})
	targets := []string{"allowed", "ask", "ambiguous", "unavailable", "planning", "revoked"}
	model := chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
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
	})
	_, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	if _, err := api.command[*protocol.Policy](ctx, "policy.setMode", protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, api).Version, Mode: protocol.ApprovalModeAuto}); err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, workspace), Title: target}})
		if err != nil {
			t.Fatal(err)
		}
		if target == "planning" {
			if _, err := api.command[*protocol.Rule](ctx, "rules.put", protocol.PutRuleRequest{Spec: protocol.RuleSpec{
				RuleScope: protocol.RuleScope{Scope: protocol.ApprovalRuleScopeSession, ScopeID: session.ID},
				Tool:      reviewedBuiltin(t, api, builtin.Shell), Subject: protocol.MatchSubject{Kind: protocol.ApprovalSubjectExact, Field: protocol.MatchCommand, WorkspaceID: session.WorkspaceID, Value: "printf reviewed > planning"}, Decision: protocol.ApprovalRuleDecisionAllow,
			}}); err != nil {
				t.Fatal(err)
			}
			if _, err := api.command[*protocol.EffectiveMode](ctx, "policy.setPlanMode", protocol.SetPlanModeRequest{SessionID: session.ID, Version: reviewedMode(t, api, session.ID).Version, Enabled: true}); err != nil {
				t.Fatal(err)
			}
		}
		started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: target}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		done := events
		if target == "revoked" {
			select {
			case <-reviewStarted:
			case <-time.After(lifecycleWaitBudget(t)):
				t.Fatal("utility model never received the pending command")
			}
			_, err := api.command[*protocol.Policy](ctx, "policy.setMode", protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, api).Version, Mode: protocol.ApprovalModeSafe})
			close(releaseReview)
			if err != nil {
				t.Fatal(err)
			}
		}
		awaitBoundary(t, done, target)
		pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: started.RunID})
		if err != nil {
			t.Fatal(err)
		}
		content, readErr := os.ReadFile(filepath.Join(workspace, target))
		if target == "planning" {
			finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
			if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed || !errors.Is(readErr, os.ErrNotExist) || len(pending.Data) != 0 {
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
		if !errors.Is(readErr, os.ErrNotExist) || len(pending.Data) != 1 || pending.Data[0].Kind != protocol.RequestApproval {
			t.Fatalf("%s must wait for approval before execution, file error = %v, interrupts = %+v", target, readErr, pending.Data)
		}
	}
}

func previewApprovalRequest(t *testing.T, request protocol.Request, decision protocol.AnswerDecision, args map[string]any, remember bool) protocol.PreviewRequest {
	t.Helper()
	preview := protocol.PreviewRequest{SessionKey: request.SessionKey, RequestID: request.ID, Condition: request.Answer.Condition, Decision: protocol.ApprovalRuleDecision(decision)}
	if args != nil {
		data, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		preview.Arguments = data
	}
	if remember {
		for _, choice := range request.Options.Remember {
			if choice.Scope == protocol.ApprovalRuleScopeGlobal {
				preview.RememberID = choice.ID
				break
			}
		}
		if preview.RememberID == "" {
			t.Fatalf("missing global scope: %+v", request.Options.Remember)
		}
	}
	return preview
}

func rememberedApproval(t *testing.T, ctx context.Context, api *protocolFixture, request protocol.Request, choice protocol.AnswerDecision, args map[string]any) protocol.RespondRunRequest {
	t.Helper()
	preview, err := api.query[*protocol.ApprovalPreview](ctx, "requests.preview", previewApprovalRequest(t, request, choice, args, true))
	if err != nil || preview.Rule == nil || len(preview.Conflicts) > 0 || preview.Preview.ID == "" || preview.Proposal.Digest == "" {
		t.Fatalf("approval preview: %+v,%v", preview, err)
	}
	reply := decision(request, choice)
	reply.Answers[0].Preview = &preview.Preview
	return reply
}

func TestRememberedApprovalsFollowTheirRequestsAcrossDuplicateToolCallIDs(t *testing.T) {
	const sharedCallID = "call_1"
	const shellCommand = "printf approved"
	const editPath = "notes.txt"
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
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
			return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
		}
	})
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	_, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	if _, err := api.command[*protocol.Policy](ctx, "policy.setMode", protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, api).Version, Mode: protocol.ApprovalModeSafe}); err != nil {
		t.Fatal(err)
	}
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home), Title: "parallel approvals"}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both tools"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waiting := awaitBoundary(t, events, "both approvals")
	pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 2 {
		t.Fatalf("waiting tree = %+v, %v", pending, err)
	}
	reply := decision(pending.Data[0], protocol.DecisionDeny)
	reply.Answers = nil
	for _, interrupt := range pending.Data {
		if interrupt.Kind != protocol.RequestApproval || interrupt.Options.Proposal == nil {
			t.Fatalf("unexpected interrupt: %+v", interrupt)
		}
		prompt := interrupt.Options.Proposal
		switch builtin.Name(prompt.Tool.Name) {
		case builtin.Shell:
			if !slices.Contains(prompt.Risk.Reasons, "workspaceCommand") || prompt.Risk.Level != protocol.RiskHigh {
				t.Fatalf("shell approval = %+v", prompt)
			}
		case builtin.Edit:
			if !slices.Contains(prompt.Risk.Reasons, "workspaceWrite") || prompt.Risk.Level != protocol.RiskMedium {
				t.Fatalf("edit approval = %+v", prompt)
			}
		default:
			t.Fatalf("unexpected tool %q", prompt.Tool.Name)
		}
		denial := rememberedApproval(t, ctx, api, interrupt, protocol.DecisionDeny, nil)
		reply.Answers = append(reply.Answers, denial.Answers[0])
	}
	duplicate := reply
	duplicate.Answers = []protocol.Answer{reply.Answers[0], reply.Answers[0]}
	if _, err := api.command[*protocol.Responded](ctx, "runs.respond", duplicate); !errors.Is(err, protocol.ErrAnswersIncomplete) {
		t.Fatalf("duplicate approval: %v", err)
	}
	if rules, err := api.query[*protocol.Page[protocol.Rule]](ctx, "rules.list", protocol.ListRulesRequest{SessionID: session.ID}); err != nil || len(rules.Data) != 0 {
		t.Fatalf("partial rules after a rejected answer set: %+v, %v", rules, err)
	}
	if len(waiting.Requests) != 2 {
		t.Fatalf("snapshot has %d requests", len(waiting.Requests))
	}
	if reply.Answers[0].RequestID == waiting.Requests[0].ID {
		slices.Reverse(reply.Answers)
	}
	accepted, events, err := api.respondObserved(ctx, reply)
	if err != nil {
		t.Fatal(err)
	}
	if len(accepted.Resolutions) != len(waiting.Requests) {
		t.Fatalf("incomplete receipt: %+v", accepted)
	}
	for _, request := range pending.Data {
		if !slices.ContainsFunc(accepted.Resolutions, func(resolution protocol.ResolvedRequest) bool {
			return resolution.RequestID == request.ID && resolution.ItemID == request.ItemID && resolution.ProposalDigest == request.Options.Proposal.Digest
		}) {
			t.Fatalf("missing resolution for %s: %+v", request.ID, accepted.Resolutions)
		}
	}
	awaitBoundary(t, events, "both approval decisions")
	rules, err := api.query[*protocol.Page[protocol.Rule]](ctx, "rules.list", protocol.ListRulesRequest{SessionID: session.ID})
	if err != nil || len(rules.Data) != 2 {
		t.Fatalf("remembered approvals = %+v, %v", rules, err)
	}
	want := map[string]string{string(builtin.Shell): shellCommand, string(builtin.Edit): editPath}
	for _, rule := range rules.Data {
		subject, found := want[rule.Tool.Name]
		if !found || rule.Subject.Kind != protocol.ApprovalSubjectExact || rule.Subject.Value != subject || rule.Decision != protocol.ApprovalRuleDecisionDeny {
			t.Errorf("rule belongs to another interrupt: %+v", rule)
		}
		delete(want, rule.Tool.Name)
	}
}

func TestEditedWorkspaceApprovalAppliesOnlyToTheReviewedFile(t *testing.T) {
	t.Setenv("FLAME_HOME", disttest.TempDirectory(t))
	workspace := t.TempDir()
	for _, name := range []string{"notes.txt", "other.txt"} {
		if err := os.WriteFile(filepath.Join(workspace, name), []byte("before"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := &readEvidenceScript{steps: []readEvidenceStep{
		{call: chat.ToolCall{ID: "read", Name: "read", Arguments: `{"path":"notes.txt"}`}},
		{call: chat.ToolCall{ID: "edit", Name: "edit", Arguments: `{"path":"notes.txt","old_string":"before","new_string":"suggested"}`}},
		{call: chat.ToolCall{ID: "reread", Name: "read", Arguments: `{"path":"notes.txt"}`}},
		{call: chat.ToolCall{ID: "repeat", Name: "edit", Arguments: `{"path":"notes.txt","old_string":"owner-only-text","new_string":"second"}`}},
		{call: chat.ToolCall{ID: "read_other", Name: "read", Arguments: `{"path":"other.txt"}`}},
		{call: chat.ToolCall{ID: "other", Name: "edit", Arguments: `{"path":"other.txt","old_string":"before","new_string":"changed"}`}},
	}}
	_, api, _ := openProtocolRuntime(t, script)
	ctx := t.Context()
	if _, err := api.command[*protocol.Policy](ctx, "policy.setMode", protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, api).Version, Mode: protocol.ApprovalModeSafe}); err != nil {
		t.Fatal(err)
	}
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, workspace)}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Edit both files."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	pendingFile := func(path string) (protocol.Request, string) {
		t.Helper()
		page, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: started.RunID})
		if err != nil || len(page.Data) != 1 || page.Data[0].Kind != protocol.RequestApproval {
			t.Fatalf("pending requests = %+v, %v; want one approval for %s", page, err, path)
		}
		request := page.Data[0]
		for _, choice := range request.Options.Remember {
			if choice.Scope == protocol.ApprovalRuleScopeWorkspace && choice.ScopeID == session.WorkspaceID &&
				choice.Subject.Kind == protocol.ApprovalSubjectExact && choice.Subject.Field == protocol.MatchPath &&
				choice.Subject.WorkspaceID == session.WorkspaceID && choice.Subject.Value == path {
				return request, choice.ID
			}
		}
		t.Fatalf("missing exact workspace subject for %s: %+v", path, request.Options.Remember)
		return request, ""
	}
	awaitBoundary(t, events, "review first edit")
	first, choice := pendingFile("notes.txt")
	if fields := first.Options.EditableFields; !slices.Equal(fields, []string{"new_string", "old_string"}) {
		t.Fatalf("editable fields for notes.txt = %v", fields)
	}
	other := previewApprovalRequest(t, first, protocol.DecisionAllow, map[string]any{"path": "other.txt", "old_string": "before", "new_string": "suggested"}, false)
	if _, err := api.query[*protocol.ApprovalPreview](ctx, "requests.preview", other); !errors.Is(err, protocol.ErrEditForbidden) {
		t.Fatalf("preview changed the reviewed file: %v", err)
	}
	review := previewApprovalRequest(t, first, protocol.DecisionAllow, map[string]any{"path": "notes.txt", "old_string": "before", "new_string": "owner-only-text"}, false)
	review.RememberID = choice
	preview, err := api.query[*protocol.ApprovalPreview](ctx, "requests.preview", review)
	if err != nil || preview.Rule == nil || preview.Rule.Tool != reviewedBuiltin(t, api, builtin.Edit) {
		t.Fatalf("edited proposal = %+v, %v", preview, err)
	}
	reply := decision(first, protocol.DecisionAllow)
	reply.Answers[0].Preview = &preview.Preview
	_, events, err = api.respondObserved(ctx, reply)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "review other file")
	pendingFile("other.txt")
	snapshot, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(snapshot.Items.Data, func(item protocol.Item) bool { return item.ID == first.ItemID })
	if index < 0 {
		t.Fatal("the reviewed edit is missing from history")
	}
	body := snapshot.Items.Data[index].Body
	var submitted, applied map[string]string
	if json.Unmarshal(body.Arguments, &submitted) != nil || submitted["new_string"] != "suggested" ||
		json.Unmarshal(body.EditedArguments, &applied) != nil || applied["new_string"] != "owner-only-text" {
		t.Fatalf("edit history lost the proposal or its revision: %s, %s", body.Arguments, body.EditedArguments)
	}
	// The next edit uses the remembered rule. Only the first one was revised.
	if len(script.results) < 4 || script.results[1].ID != "edit" || script.results[3].ID != "repeat" {
		t.Fatal("the model did not receive both edit results")
	}
	edited, _ := script.results[1].Output.Text()
	if !strings.Contains(edited, "revised") || strings.Contains(edited, "owner-only-text") {
		t.Fatalf("the model needs a revision notice without the replacement text: %q", edited)
	}
	repeated, _ := script.results[3].Output.Text()
	if strings.Contains(repeated, "revised") {
		t.Fatalf("a standing rule alone did not revise the edit: %q", repeated)
	}
	for name, want := range map[string]string{"notes.txt": "second", "other.txt": "before"} {
		if data, err := os.ReadFile(filepath.Join(workspace, name)); err != nil || string(data) != want {
			t.Fatalf("%s = %q, %v, want %q", name, data, err, want)
		}
	}
}

func TestRemoteResumeRejectsDenialWithEditedArguments(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	const reason = "inspect the existing file before attempting a write"
	script := &approvalResultScript{reason: reason}
	host, api, _ := openProtocolRuntime(t, script)
	ctx := t.Context()
	discovery, err := api.query[*protocol.DiscoverResponse](ctx, "runtime.describe", struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	client := connectRuntimeHTTP(t, host, 0)
	options := protocol.CommandOptions{
		IdempotencyNamespace: discovery.Scope,
		IdempotencyKey:       fixtureCommandKey("approval-mode"),
	}
	if _, err := client.SetApprovalMode(ctx, protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, api).Version, Mode: protocol.ApprovalModeSafe}, options); err != nil {
		t.Fatal(err)
	}
	options.IdempotencyKey = fixtureCommandKey("approval-session")
	session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{}, options)
	if err != nil {
		t.Fatal(err)
	}
	options.IdempotencyKey = fixtureCommandKey("approval-start")
	events := observeBefore(t, ctx, api, session.ID)
	started, err := client.StartRun(ctx, protocol.StartRunRequest{
		Target: existingTarget(session),
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: "Run the tool after approval."}},
	}, options)
	if err != nil {
		t.Fatal(err)
	}
	events.rootID = started.RunID
	awaitBoundary(t, events, "approval boundary")
	query := protocol.ListRequestsRequest{RootRunID: started.RunID}

	pending, err := client.ListRequests(ctx, query)
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("approval boundary = %+v, %v", pending, err)
	}

	options.IdempotencyKey = fixtureCommandKey("approval-resume")
	prompt := pending.Data[0]
	edit := previewApprovalRequest(t, prompt, protocol.DecisionDeny, map[string]any{"command": "printf revised", "description": "Print revised"}, false)
	if _, err := client.PreviewApproval(ctx, edit); !errors.Is(err, protocol.ErrEditForbidden) {
		t.Fatalf("denial with edited arguments returned %v, want edit_forbidden", err)
	}
	edit.Decision = protocol.ApprovalRuleDecisionAllow
	preview, err := client.PreviewApproval(ctx, edit)
	if err != nil {
		t.Fatal(err)
	}
	request := decision(prompt, protocol.DecisionDeny)
	request.Answers[0].Reason = reason
	request.Answers[0].Preview = &preview.Preview
	if _, err := client.RespondRun(ctx, request, options); !errors.Is(err, protocol.ErrPreviewChanged) {
		t.Fatalf("denial reused the approval preview: %v", err)
	}
	stillPending, err := client.ListRequests(ctx, query)
	if err != nil || !reflect.DeepEqual(stillPending, pending) || script.calls.Load() != 1 {
		t.Fatalf("invalid denial changed the original interrupt: %+v, %v", stillPending, err)
	}

	request.Answers[0].Preview = nil
	events = observeBefore(t, ctx, api, session.ID)
	events.rootID = started.RunID
	_, err = client.RespondRun(ctx, request, options)
	if err != nil {
		t.Fatalf("corrected denial under the original key: %v", err)
	}
	awaitBoundary(t, events, "corrected denial")
	finished, err := client.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run after corrected denial = %+v, %v", finished, err)
	}
}

func TestProtocolPreservesUnsuccessfulApprovalResultsAcrossRestart(t *testing.T) {
	for _, test := range []struct {
		name     string
		args     map[string]any
		remember bool
		reason   string
	}{
		{name: "empty_object_replaces_the_original_command", args: map[string]any{}, remember: true},
		{name: "invalid_approved_arguments", args: map[string]any{"command": true, "description": "Invalid command type"}},
		{name: "invalid_remembered_arguments", args: map[string]any{"command": true, "description": "Invalid command type"}, remember: true},
		{name: "invalid_remembered_schema", args: map[string]any{"command": "printf approved", "description": true}, remember: true},
		{name: "denial_without_a_reason"},
		{name: "user_refusal", reason: "inspect the existing file before attempting a write"},
	} {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("FLAME_HOME", home)
			script := &approvalResultScript{reason: test.reason}
			stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
			if err != nil {
				t.Fatal(err)
			}
			cfg := protocolRuntimeConfig(t, stores, script)
			cfg.approvalMode = approval.ModeSafe
			host, api := buildProtocolRuntime(t, cfg)
			ctx := t.Context()
			session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
				WorkspaceID: testWorkspaceID(t, api, home), Title: "edited approval",
			}})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Run the tool after approval."}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			awaitBoundary(t, events, "approval boundary")
			pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: started.RunID})
			if err != nil || len(pending.Data) != 1 {
				t.Fatalf("approval boundary = %+v, %v", pending, err)
			}
			itemID := pending.Data[0].ItemID
			request := decision(pending.Data[0], protocol.DecisionDeny)
			request.Answers[0].Reason = test.reason
			if test.args != nil {
				root := testsupport.MustRunID(started.RunID)
				head, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(ctx, root)
				if err != nil || !found {
					t.Fatalf("paused head=%t,%v", found, err)
				}
				before, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID})
				if err != nil {
					t.Fatal(err)
				}
				expected := protocol.ErrInvalidParams
				if len(test.args) == 0 {
					expected = protocol.ErrEditForbidden
				}
				if _, err := api.query[*protocol.ApprovalPreview](ctx, "requests.preview", previewApprovalRequest(t, pending.Data[0], protocol.DecisionAllow, test.args, test.remember)); !errors.Is(err, expected) {
					t.Fatalf("invalid edited approval was accepted: %v", err)
				}
				after, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID})
				if err != nil || !reflect.DeepEqual(before, after) || script.calls.Load() != 1 {
					t.Fatalf("invalid edited approval changed the prompt or executed work: %v", err)
				}
				current, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(ctx, root)
				if err != nil || !found || head != current {
					t.Fatalf("rejected preflight changed the writer or paused head: %t,%v", found, err)
				}
			}
			_, events, err = api.respondObserved(ctx, request)
			if err != nil {
				t.Fatal(err)
			}
			awaitBoundary(t, events, "deny after validation")
			rules, err := api.query[*protocol.Page[protocol.Rule]](ctx, "rules.list", protocol.ListRulesRequest{SessionID: session.ID})
			if err != nil || len(rules.Data) != 0 {
				t.Fatalf("unsuccessful approval saved a standing rule: %+v, %v", rules, err)
			}
			snapshot, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID})
			if err != nil {
				t.Fatal(err)
			}
			if last := snapshot.Info.LastRoot; last == nil || last.Outcome.Kind != runoutcome.Completed || script.calls.Load() != 2 {
				t.Fatalf("edited approval run did not settle: %+v, model calls=%d", last, script.calls.Load())
			}
			var settled protocol.Item
			for _, item := range snapshot.Items.Data {
				if item.ID != itemID {
					continue
				}
				decided, problem := item.Body.Resolution, item.Body.Problem
				if item.State != protocol.ItemCanceled || decided == nil || decided.Decision != protocol.DecisionDeny || decided.Reason != test.reason ||
					problem == nil || problem.Code != protocol.ProblemToolRejected {
					diagnostic, _ := json.Marshal(item)
					t.Fatalf("denied call = %s, want it canceled with the decision and its reason", diagnostic)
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
			restoredConfig := protocolRuntimeConfig(t, openProtocolStores(t), script)
			restoredConfig.approvalMode = cfg.approvalMode
			_, api = buildProtocolRuntime(t, restoredConfig)
			requireRestoredSession(t, ctx, api, *snapshot)
			_, events, err = api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Continue after the invalid edit."}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			awaitBoundary(t, events, "next run after invalid edit")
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
	model := chat.ModelFunc(func(_ context.Context, _ *chat.Request) (*chat.Response, error) {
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
		return chat.NewResponse(&message, finish, &chat.ResponseMetadata{
			Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1},
		})
	})
	ctx := t.Context()
	first, api, _ := openProtocolRuntime(t, model)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "remember edited approval",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Run the tool after approval."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "approval before restart")
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	simulateParkedClockCorrection(t, home)
	restarted, api, _ := openProtocolRuntime(t, model)
	pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("restored approval = %+v, %v", pending, err)
	}
	if prompt := pending.Data[0].Options.Proposal; prompt == nil || !slices.Contains(prompt.Risk.Reasons, "workspaceCommand") || prompt.Risk.Level != protocol.RiskHigh {
		t.Fatalf("restored command approval = %+v", prompt)
	}
	response := rememberedApproval(t, ctx, api, pending.Data[0], protocol.DecisionAllow, map[string]any{"command": approved, "description": "Write approved"})
	_, events, err = api.respondObserved(ctx, response)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "edited approval after restart")
	archive, err := api.exportArchive(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	var toolItems []protocol.ArchiveItem
	for _, item := range archive.Items {
		if item.Invocation != nil {
			toolItems = append(toolItems, item)
		}
	}
	if len(toolItems) != 1 || toolItems[0].ID != pending.Data[0].ItemID {
		t.Fatalf("missing approved tool result in archive: %d results", len(toolItems))
	}
	var proposal, edit map[string]any
	if json.Unmarshal(toolItems[0].Body.Arguments, &proposal) != nil || proposal["command"] != original ||
		json.Unmarshal(toolItems[0].Body.EditedArguments, &edit) != nil || edit["command"] != approved {
		t.Fatal("the archived approval lost the original or edited command")
	}
	duration, err := strconv.ParseInt(toolItems[0].Invocation.DurationNS, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.Runs) != 1 {
		t.Fatalf("approved command appeared in %d Runs", len(archive.Runs))
	}
	active, err := strconv.ParseInt(archive.Runs[0].ActiveMS, 10, 64)
	if err != nil || duration <= 0 || time.Duration(duration).Milliseconds() > active || active >= (24*time.Hour).Milliseconds() {
		t.Fatalf("approved command took %d ns in %q active ms across a 24-hour clock correction", duration, archive.Runs[0].ActiveMS)
	}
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
	_, api, _ = openProtocolRuntime(t, model)
	rules, err := api.query[*protocol.Page[protocol.Rule]](ctx, "rules.list", protocol.ListRulesRequest{SessionID: session.ID})
	if err != nil || len(rules.Data) != 1 {
		t.Fatalf("durable rules = %+v, %v", rules, err)
	}
	rule := rules.Data[0]
	if rule.Tool != reviewedBuiltin(t, api, builtin.Shell) || rule.Subject.Kind != protocol.ApprovalSubjectExact || rule.Subject.Field != protocol.MatchCommand || rule.Subject.WorkspaceID != session.WorkspaceID || rule.Subject.Value != approved || rule.Decision != protocol.ApprovalRuleDecisionAllow ||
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
	return chat.NewResponse(&message, finish, &chat.ResponseMetadata{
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
