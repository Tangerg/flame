package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) replaySkillReview(ctx context.Context, in protocol.ReviewSkillRequest, call keyedCall) protocol.OperationResult {
	payload, err := call.replay.InvokeDeferred(ctx, call.key, call.fingerprint, call.admit, func(complete *operation.DeferredCompletion) ([]byte, error) {
		review, err := s.prepareSkillReview(ctx, in)
		if err != nil {
			return encodeAcknowledgement(err)
		}
		data, err := json.Marshal(review)
		if err != nil {
			return nil, err
		}
		return nil, complete.Stage(ctx, operation.WorkflowSettlement, func(context.Context) ([]byte, error) { return data, nil })
	}, func(data []byte, recovering bool) ([]byte, error) {
		work := call.dispatch()
		var target workspace.SkillReviewTarget
		if err := json.Unmarshal(data, &target, json.RejectUnknownMembers(true)); err != nil {
			return nil, err
		}
		if err := target.Validate(); err != nil {
			return nil, err
		}
		root, err := s.skillRoot(work, in.WorkspaceID, protocol.ErrPathForbidden)
		if err != nil || root != target.Root {
			if recovering {
				return nil, errors.Join(operation.ErrOutcomePending, err)
			}
			if err != nil {
				return encodeAcknowledgement(err)
			}
			return encodeAcknowledgement(protocol.ErrPathForbidden)
		}
		if in.Decision == protocol.SkillApprove {
			err = s.workspaceSkills.ApproveProposal(work, target)
		} else {
			err = s.workspaceSkills.RejectProposal(work, target)
		}
		return settleSkillReview(call, in, err, recovering)
	})
	return call.result(ctx, payload, err)
}

func (s *Handler) prepareSkillReview(ctx context.Context, in protocol.ReviewSkillRequest) (workspace.SkillReviewTarget, error) {
	var zero workspace.SkillReviewTarget
	root, err := s.skillRoot(ctx, in.WorkspaceID, protocol.ErrPathForbidden)
	if err != nil {
		return zero, err
	}
	proposals, err := s.workspaceSkills.Proposals(ctx, root)
	if err != nil {
		return zero, skillDecisionError(err)
	}
	for _, proposal := range proposals {
		if proposal.Ref.Revision != in.ProposalID {
			continue
		}
		row, err := presentSkillProposal(in.WorkspaceID, proposal)
		if err != nil {
			return zero, err
		}
		if row.Status != protocol.ProposalOpen || row.Version != in.Version || row.Author != in.Author || row.Digest != in.Digest {
			return zero, protocol.ErrProposalChanged
		}
		return s.workspaceSkills.ResolveReviewTarget(root, proposal.Ref)
	}
	return zero, protocol.ErrProposalChanged
}

func skillDecisionError(err error) error {
	switch {
	case errors.Is(err, skills.ErrConflict), errors.Is(err, skills.ErrNotFound), errors.Is(err, skills.ErrProposalChanged), errors.Is(err, plugin.ErrStale), errors.Is(err, plugin.ErrCommandRetired):
		return protocol.ErrProposalChanged
	case errors.Is(err, plugin.ErrUnavailable), errors.Is(err, plugin.ErrDisabled):
		return protocol.ErrWorkflowRefused
	case errors.Is(err, plugin.ErrCommandUnconfirmed), errors.Is(err, skills.ErrPublicationUnconfirmed):
		return protocol.ErrEffectUnresolved
	}
	if _, refused := frame.RefusalOf(err); refused {
		return protocol.ErrWorkflowRefused
	}
	return workspaceTargetError(err, protocol.ErrPathForbidden)
}

func settleSkillReview(call keyedCall, in protocol.ReviewSkillRequest, err error, recovering bool) ([]byte, error) {
	if errors.Is(err, frame.ErrConflict) {
		return nil, err
	}
	if errors.Is(err, plugin.ErrCommandUnconfirmed) || errors.Is(err, skills.ErrPublicationUnconfirmed) ||
		recovering && (errors.Is(err, plugin.ErrUnavailable) || errors.Is(err, plugin.ErrDisabled) || errors.Is(err, plugin.ErrStale)) {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	if err != nil && !errors.Is(err, skills.ErrPublicationRefused) {
		failure := projectError(skillDecisionError(err))
		if errors.Is(failure, protocol.ErrInternal) {
			return nil, errors.Join(operation.ErrOutcomePending, err)
		}
		return encodeStoredOutcome(failed(failure))
	}
	review := protocol.SkillProposal{ID: in.ProposalID, WorkspaceID: in.WorkspaceID, Author: in.Author, Digest: in.Digest, Status: protocol.ProposalRejected}
	result := &protocol.Publication{ProposalID: in.ProposalID, Decision: protocol.PublicationRejected, State: protocol.PublicationNotRequired, Effects: []protocol.Effect{}}
	if in.Decision == protocol.SkillApprove {
		review.Status = protocol.ProposalApproved
		result.Decision = protocol.PublicationApproved
		result.State = protocol.PublicationPublished
		effect := protocol.Effect{ID: in.ProposalID, Kind: "skill.publication", State: protocol.EffectConfirmed, Source: &in.Author, UpdatedAt: time.Now().UTC()}
		if errors.Is(err, skills.ErrPublicationRefused) {
			result.State = protocol.PublicationFailed
			result.Problem = new(protocol.NewFailure(protocol.ErrProposalChanged, "The approved document could not be published at its reviewed target.").Problem())
			effect.State = protocol.EffectFailed
			effect.Problem = result.Problem
		}
		result.Effects = append(result.Effects, effect)
	}
	result.Version = skillProposalVersion(review)
	return encodeAtomicResult(call.method, result)
}
