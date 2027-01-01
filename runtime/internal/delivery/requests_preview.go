package delivery

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (h *handler) PreviewApproval(ctx context.Context, in protocol.PreviewRequest) (*protocol.ApprovalPreview, error) {
	if len(in.Arguments) == 0 && in.RememberID == "" {
		return nil, protocol.ErrInvalidParams
	}
	decision, ok := approvalDecisions.domain(in.Decision)
	if !ok {
		return nil, protocol.ErrInvalidParams
	}
	if decision == approval.Deny && len(in.Arguments) > 0 {
		return nil, protocol.ErrEditForbidden
	}
	row, err := h.readRequest(ctx, in.SessionKey, in.RequestID)
	if err != nil {
		return nil, err
	}
	action := h.answerAction(ctx, row.Set.Root)
	if err := requireAnswerAction(action, in.Condition); err != nil {
		if errors.Is(err, protocol.ErrRunFinished) || errors.Is(err, protocol.ErrRunStopping) {
			return nil, protocol.ErrRequestClosed
		}
		return nil, err
	}
	prompt := row.Request.Approval
	if prompt == nil {
		return nil, protocol.ErrInvalidParams
	}
	initial := prompt.Arguments
	var edit *tool.Arguments
	if len(in.Arguments) > 0 {
		parsed, err := tool.ParseArguments(string(in.Arguments))
		if err != nil {
			return nil, protocol.NewFailure(protocol.ErrInvalidParams, "invalid replacement arguments", err)
		}
		edit = &parsed
	}
	target, err := prompt.EffectiveTarget(edit)
	if errors.Is(err, runs.ErrEditForbidden) {
		return nil, protocol.ErrEditForbidden
	}
	if errors.Is(err, runs.ErrInvalidInterruptResponse) {
		return nil, protocol.NewFailure(protocol.ErrInvalidParams, "the replacement does not match the proposed tool input", err)
	}
	if err != nil {
		return nil, err
	}
	reply := &protocol.ApprovalPreview{Proposal: proposal(row, target), Decision: in.Decision, Conflicts: []string{}}
	value := runs.ApprovalPreview{ItemID: row.Request.Item.ID(), RootRunID: row.Set.Root.ID(), SetVersion: row.Set.Root.RequestVersion, Decision: decision, ProposalDigest: reply.Proposal.Digest}
	if edit != nil && !initial.Equal(target.Arguments()) {
		value.EditedArguments = edit
	} else if in.RememberID == "" {
		return nil, protocol.ErrEditForbidden
	}
	if in.RememberID != "" {
		original, digest := target, reply.Proposal.Digest
		if value.EditedArguments != nil {
			original, err = prompt.Tool.Ref.ApprovalTarget(initial)
			if err != nil {
				return nil, err
			}
			digest = proposal(row, original).Digest
		}
		options, err := rememberChoices(h.Approvals, row, original, digest)
		if err != nil {
			return nil, err
		}
		for _, option := range options {
			if option.ID == in.RememberID {
				value.Scope = approval.Scope(option.Scope)
				break
			}
		}
		if value.Scope == "" {
			return nil, protocol.ErrRememberForbidden
		}
		review, err := h.Approvals.PrepareRule(ctx, prompt.Remember(row.Set.Root.SessionID(), row.Set.WorkspaceID, target, value.Scope, decision))
		if errors.Is(err, approval.ErrSourceAuthorityChanged) {
			return nil, protocol.ErrProposalChanged
		}
		if errors.Is(err, approval.ErrInvalidRule) {
			return nil, protocol.ErrRememberForbidden
		}
		if err != nil {
			return nil, err
		}
		reply.Rule = new(presentRuleSpec(review.Candidate))
		reply.Conflicts = append(reply.Conflicts, review.Conflicts...)
	} else if err := h.Approvals.CheckSource(ctx, prompt.Tool); err != nil {
		if errors.Is(err, approval.ErrSourceAuthorityChanged) {
			return nil, protocol.ErrProposalChanged
		}
		return nil, err
	}
	staged, err := h.Runs.StagePreview(ctx, value)
	if errors.Is(err, runs.ErrInterruptNotOpen) {
		return nil, protocol.ErrRequestClosed
	}
	if err != nil {
		return nil, err
	}
	reply.Preview = h.actions.approvalPreview(ctx, in.Condition, staged)
	return reply, nil
}

func requireAnswerAction(action protocol.Action, condition string) error {
	if !action.Allowed() {
		switch action.Reason {
		case protocol.ErrCapabilityUnavailable.Code():
			return protocol.ErrCapabilityUnavailable
		case protocol.ErrRunStopping.Code():
			return protocol.ErrRunStopping
		case protocol.ErrRunFinished.Code():
			return protocol.ErrRunFinished
		default:
			return protocol.ErrRequestClosed
		}
	}
	if !matchesCondition(action, condition) {
		return protocol.ErrConditionStale
	}
	return nil
}

func (k actionKey) approvalPreview(ctx context.Context, condition string, value runs.ApprovalPreview) protocol.Preview {
	return k.preview(ctx, RequestsPreview, value.ID, value.ExpiresAt, condition, value.ItemID.String(), value.ProposalDigest, string(value.Decision), string(value.Scope))
}

func (h *handler) confirmedApproval(ctx context.Context, row sessions.RequestRow, condition string, answer protocol.Answer) (runs.ApprovalPreview, error) {
	preview := answer.Preview
	if !preview.ExpiresAt.After(time.Now()) {
		return runs.ApprovalPreview{}, protocol.ErrPreviewExpired
	}
	captured, err := h.Runs.ApprovalPreview(ctx, preview.ID)
	if errors.Is(err, runs.ErrPreviewChanged) {
		return runs.ApprovalPreview{}, protocol.ErrPreviewChanged
	}
	if errors.Is(err, runs.ErrPreviewExpired) {
		return runs.ApprovalPreview{}, protocol.ErrPreviewExpired
	}
	if err != nil {
		return runs.ApprovalPreview{}, err
	}
	if captured.ItemID != row.Request.Item.ID() || captured.RootRunID != row.Set.Root.ID() ||
		captured.SetVersion != row.Set.Root.RequestVersion || captured.Decision != approval.Decision(answer.Decision) ||
		!samePreview(h.actions.approvalPreview(ctx, condition, captured), *preview) {
		return runs.ApprovalPreview{}, protocol.ErrPreviewChanged
	}
	target, err := row.Request.Approval.EffectiveTarget(captured.EditedArguments)
	if err != nil || proposal(row, target).Digest != captured.ProposalDigest {
		return runs.ApprovalPreview{}, protocol.ErrProposalChanged
	}
	return captured, nil
}
