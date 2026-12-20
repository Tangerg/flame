package delivery

import (
	"context"
	"crypto/hmac"
	"errors"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) PreviewApproval(ctx context.Context, in protocol.PreviewRequest) (*protocol.ApprovalPreview, error) {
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
	row, err := s.readRequest(ctx, in.SessionKey, in.RequestID)
	if err != nil {
		return nil, err
	}
	action := s.answerAction(ctx, row.Set.Root)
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
	arguments, err := prompt.EffectiveArguments(edit)
	if errors.Is(err, runs.ErrEditForbidden) {
		return nil, protocol.ErrEditForbidden
	}
	if errors.Is(err, runs.ErrInvalidInterruptResponse) {
		return nil, protocol.NewFailure(protocol.ErrInvalidParams, "the replacement does not match the proposed tool input", err)
	}
	if err != nil {
		return nil, err
	}
	reply := &protocol.ApprovalPreview{Proposal: proposal(row, arguments), Decision: in.Decision, Conflicts: []string{}}
	value := runs.ApprovalPreview{ItemID: row.Request.Item.ID(), RootRunID: row.Set.Root.ID(), SetVersion: row.Set.Root.RequestVersion, Decision: decision, ProposalDigest: reply.Proposal.Digest}
	if len(in.Arguments) > 0 {
		if initial.Equal(arguments) && in.RememberID == "" {
			return nil, protocol.ErrEditForbidden
		}
		if !initial.Equal(arguments) {
			value.EditedArguments = edit
		}
	}
	if in.RememberID != "" {
		options, err := rememberChoices(s.approvals, row, initial, proposal(row, initial).Digest)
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
		review, err := s.approvals.PrepareRule(ctx, prompt.Remember(row.Set.Root.SessionID(), row.Set.WorkspaceID, arguments, value.Scope, decision))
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
		value.RulesVersion = review.Version
		value.HasConflicts = len(reply.Conflicts) != 0
	} else if err := s.approvals.CheckSource(ctx, prompt.Tool, prompt.SourceFingerprint); err != nil {
		if errors.Is(err, approval.ErrSourceAuthorityChanged) {
			return nil, protocol.ErrProposalChanged
		}
		return nil, err
	}
	staged, err := s.runs.StagePreview(ctx, value)
	if errors.Is(err, runs.ErrInterruptNotOpen) {
		return nil, protocol.ErrRequestClosed
	}
	if err != nil {
		return nil, err
	}
	reply.Preview = s.views.approvalPreview(ctx, in.Condition, staged)
	return reply, nil
}

func requireAnswerAction(action protocol.Action, token string) error {
	if !action.Allowed {
		switch action.Reason {
		case protocol.ErrCapabilityUnavailable.Error():
			return protocol.ErrCapabilityUnavailable
		case protocol.ErrRunStopping.Error():
			return protocol.ErrRunStopping
		case protocol.ErrRunFinished.Error():
			return protocol.ErrRunFinished
		default:
			return protocol.ErrRequestClosed
		}
	}
	if !matchesCondition(action, token) {
		return protocol.ErrConditionStale
	}
	return nil
}

func (v *sessionViews) approvalPreview(ctx context.Context, condition string, value runs.ApprovalPreview) protocol.Preview {
	signed := v.allow(ctx, RequestsPreview, condition, value.ID, value.ItemID.String(), value.ProposalDigest, value.RulesVersion, string(value.Decision), string(value.Scope), value.ExpiresAt.Format(time.RFC3339Nano), strconv.FormatBool(value.HasConflicts))
	return protocol.Preview{ID: value.ID, Condition: signed.Condition.Token, ExpiresAt: value.ExpiresAt}
}

func (s *Handler) confirmedApproval(ctx context.Context, row sessions.RequestRow, condition string, answer protocol.Answer) (runs.ApprovalPreview, error) {
	preview := answer.Preview
	if !preview.ExpiresAt.After(time.Now()) {
		return runs.ApprovalPreview{}, protocol.ErrPreviewExpired
	}
	captured, err := s.runs.ApprovalPreview(ctx, preview.ID)
	if errors.Is(err, runs.ErrPreviewChanged) {
		return runs.ApprovalPreview{}, protocol.ErrPreviewChanged
	}
	if errors.Is(err, runs.ErrPreviewExpired) {
		return runs.ApprovalPreview{}, protocol.ErrPreviewExpired
	}
	if err != nil {
		return runs.ApprovalPreview{}, err
	}
	expected := s.views.approvalPreview(ctx, condition, captured)
	if captured.ItemID != row.Request.Item.ID() || captured.RootRunID != row.Set.Root.ID() ||
		captured.SetVersion != row.Set.Root.RequestVersion || captured.Decision != approval.Decision(answer.Decision) ||
		!hmac.Equal([]byte(expected.Condition), []byte(preview.Condition)) || !preview.ExpiresAt.Equal(expected.ExpiresAt) {
		return runs.ApprovalPreview{}, protocol.ErrPreviewChanged
	}
	if captured.HasConflicts {
		return runs.ApprovalPreview{}, protocol.ErrRuleConflict
	}
	arguments, err := row.Request.Approval.EffectiveArguments(captured.EditedArguments)
	if err != nil || proposal(row, arguments).Digest != captured.ProposalDigest {
		return runs.ApprovalPreview{}, protocol.ErrProposalChanged
	}
	return captured, nil
}
