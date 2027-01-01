package acp

import (
	"cmp"
	"context"
	"crypto/rand"
	jsonv1 "encoding/json"
	"errors"
	"fmt"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	allowOnce  acp.PermissionOptionID = "allow-once"
	rejectOnce acp.PermissionOptionID = "reject-once"
)

var (
	errQuestionRequiresFlame = errors.New("run is waiting for input; continue it in Flame")
	errPermissionCancelled   = errors.New("the ACP client cancelled the turn during permission review")
)

func (p *projection) answerInterrupts(ctx context.Context, interrupts []conversation.Interrupt) (conversation.InterruptDecisions, error) {
	for _, interrupt := range interrupts {
		if _, approval := interrupt.(conversation.Approval); !approval {
			return nil, errQuestionRequiresFlame
		}
	}
	answers := make(conversation.InterruptDecisions, 0, len(interrupts))
	for _, interrupt := range interrupts {
		approval := interrupt.(conversation.Approval)
		answer, err := p.requestPermission(ctx, approval)
		if err != nil {
			return nil, err
		}
		answers = append(answers, conversation.InterruptDecision{Interrupt: approval, Answer: answer})
	}
	return answers, nil
}

func (p *projection) requestPermission(ctx context.Context, approval conversation.Approval) (conversation.ApprovalAnswer, error) {
	id := acp.ToolCallID(conversation.BlockKey(approval.RunID, approval.ItemID))
	if err := p.publishTool(id, approval.Tool, acp.ToolCallStatusPending, nil); err != nil {
		return conversation.ApprovalAnswer{}, err
	}
	call := projectTool(id, approval.Tool, acp.ToolCallStatusPending)
	call.Content = append(call.Content, textContent(format.ApprovalReasons(approval.Reasons)))
	allowed, err := p.permitted(ctx, call, "Allow once", "Deny once")
	if err != nil {
		return conversation.ApprovalAnswer{}, err
	}
	if !allowed {
		return conversation.ApprovalAnswer{Decision: protocol.DecisionDeny, Reason: "denied by the ACP client"}, nil
	}
	return conversation.ApprovalAnswer{Decision: protocol.DecisionAllow}, nil
}

// confirmChecked asks in an entry of its own, because the actions belong to
// turns that the editor may have left behind.
func (p *projection) confirmChecked(ctx context.Context, actions []protocol.Effect) (bool, error) {
	call := acp.ToolCall{
		ToolCallID: acp.ToolCallID(rand.Text()), Title: format.ContinueHeld,
		Kind: acp.OptValue(acp.ToolKindOther), Status: acp.OptValue(acp.ToolCallStatusPending),
		Content: []acp.ToolCallContent{textContent(format.Unresolved(actions))},
	}
	if err := p.update(&call); err != nil {
		return false, err
	}
	checked, err := p.permitted(ctx, call, "Continue", "Cancel")
	call.Status = acp.OptValue(acp.ToolCallStatusFailed)
	if checked {
		call.Status = acp.OptValue(acp.ToolCallStatusCompleted)
	}
	return checked, errors.Join(err, p.update(new(toolUpdate(call))))
}

func (p *projection) permitted(ctx context.Context, call acp.ToolCall, allow, reject string) (bool, error) {
	response, err := p.session.RequestPermission(ctx, &acp.RequestPermissionParams{
		ToolCall: toolUpdate(call),
		Options: []acp.PermissionOption{
			{OptionID: allowOnce, Name: allow, Kind: acp.PermissionOptionKindAllowOnce},
			{OptionID: rejectOnce, Name: reject, Kind: acp.PermissionOptionKindRejectOnce},
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return false, context.Cause(ctx)
		}
		return false, fmt.Errorf("request ACP tool permission: %w", err)
	}
	switch outcome := response.Outcome.(type) {
	case *acp.SelectedPermissionOutcome:
		return outcome.OptionID == allowOnce, nil
	case *acp.RequestPermissionOutcomeCancelled:
		return false, errPermissionCancelled
	default:
		return false, fmt.Errorf("unsupported ACP permission outcome %T", outcome)
	}
}

func textContent(text string) acp.ToolCallContent {
	return &acp.Content{Content: &acp.TextContent{Text: text}}
}

func (p *projection) publishTool(id acp.ToolCallID, tool *conversation.ToolCall, status acp.ToolCallStatus, images []conversation.InlineImage) error {
	previous, announced := p.tools[id]
	if announced && (previous == status || status == acp.ToolCallStatusPending ||
		previous == acp.ToolCallStatusCompleted || previous == acp.ToolCallStatusFailed) {
		return nil
	}
	call := projectTool(id, tool, status)
	for _, image := range images {
		call.Content = append(call.Content, &acp.Content{Content: imageContent(image)})
	}
	var update acp.SessionUpdate = &call
	if announced {
		update = new(toolUpdate(call))
	}
	if err := p.update(update); err != nil {
		return err
	}
	p.tools[id] = status
	return nil
}

func projectTool(id acp.ToolCallID, tool *conversation.ToolCall, status acp.ToolCallStatus) acp.ToolCall {
	call := acp.ToolCall{
		ToolCallID: id, Title: cmp.Or(tool.Summary, tool.Name, "Tool"),
		Kind: acp.OptValue(toolKind(tool.Builtin().Category())), Status: acp.OptValue(status),
	}
	if tool.Name != "" {
		call.Name = acp.OptValue(tool.Name)
	}
	if len(tool.ArgumentsJSON) != 0 {
		call.RawInput = acp.OptValue(jsonv1.RawMessage(tool.ArgumentsJSON))
	}
	if len(tool.ResultJSON) != 0 {
		call.RawOutput = acp.OptValue(jsonv1.RawMessage(tool.ResultJSON))
	}
	if reply := tool.Reply(); reply != "" {
		call.Content = []acp.ToolCallContent{textContent(reply)}
	}
	return call
}

func toolUpdate(call acp.ToolCall) acp.ToolCallUpdate {
	update := acp.ToolCallUpdate{
		ToolCallID: call.ToolCallID, Title: acp.OptValue(call.Title), Name: call.Name,
		Kind: call.Kind, Status: call.Status, RawInput: call.RawInput, RawOutput: call.RawOutput,
	}
	if len(call.Content) != 0 {
		update.Content = acp.OptValue(call.Content)
	}
	return update
}

func toolStatus(tool *conversation.ToolCall) acp.ToolCallStatus {
	switch tool.Status {
	case conversation.ToolOK:
		return acp.ToolCallStatusCompleted
	case conversation.ToolError, conversation.ToolCanceled, conversation.ToolUnknown:
		return acp.ToolCallStatusFailed
	default:
		if !tool.StartedAt.IsZero() {
			return acp.ToolCallStatusInProgress
		}
		return acp.ToolCallStatusPending
	}
}

func toolKind(category builtin.ToolCategory) acp.ToolKind {
	switch category {
	case builtin.CategoryShell:
		return acp.ToolKindExecute
	case builtin.CategoryEdit:
		return acp.ToolKindEdit
	case builtin.CategoryRead:
		return acp.ToolKindRead
	case builtin.CategorySearch:
		return acp.ToolKindSearch
	default:
		return acp.ToolKindOther
	}
}
