package delivery

import (
	"context"
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
)

func (h *handler) replaySkillReview(ctx context.Context, in protocol.ReviewSkillRequest, call keyedCall) protocol.OperationResult {
	payload, err := call.replay.InvokeDeferred(ctx, call.key, call.fingerprint, operation.WorkflowSettlement, call.admit, func() (settlement, outcome []byte, err error) {
		review, err := h.prepareSkillReview(ctx, in)
		if err != nil {
			outcome, err = encodeAcknowledgement(err)
			return nil, outcome, err
		}
		settlement, err = json.Marshal(review)
		return settlement, nil, err
	}, func(data []byte, recovering bool) ([]byte, error) {
		work := call.dispatch()
		var review workspace.SkillReview
		if err := json.Unmarshal(data, &review, json.RejectUnknownMembers(true)); err != nil {
			return nil, err
		}
		if err := review.Validate(); err != nil {
			return nil, err
		}
		root, err := h.skillRoot(work, in.WorkspaceID, protocol.ErrPathForbidden)
		if err != nil {
			if recovering {
				return nil, errors.Join(operation.ErrOutcomePending, err)
			}
			return encodeAcknowledgement(err)
		}
		if in.Decision == protocol.SkillApprove {
			err = h.WorkspaceSkills.Approve(work, root, review)
		} else {
			err = h.WorkspaceSkills.Reject(work, review)
		}
		return settleSkillReview(call, in, err, recovering)
	})
	return call.result(ctx, payload, err)
}

func (h *handler) prepareSkillReview(ctx context.Context, in protocol.ReviewSkillRequest) (workspace.SkillReview, error) {
	var zero workspace.SkillReview
	root, err := h.skillRoot(ctx, in.WorkspaceID, protocol.ErrPathForbidden)
	if err != nil {
		return zero, err
	}
	author, err := parseChoice(in.Author)
	if err != nil {
		return zero, err
	}
	review, err := h.WorkspaceSkills.Review(ctx, root, author, in.ProposalID)
	if err != nil {
		return zero, wireSkillDecisionError(err)
	}
	row, err := presentSkillProposal(in.WorkspaceID, review)
	if err != nil {
		return zero, err
	}
	if row.Status != protocol.ProposalOpen || row.Version != in.Version || row.Digest != in.Digest {
		return zero, protocol.ErrProposalChanged
	}
	return review, nil
}

func wireSkillDecisionError(err error) error {
	switch {
	case errors.Is(err, skills.ErrConflict), errors.Is(err, skills.ErrNotFound), errors.Is(err, skills.ErrProposalChanged), errors.Is(err, plugin.ErrStale), errors.Is(err, plugin.ErrCommandRetired):
		return protocol.ErrProposalChanged
	}
	return wirePluginProviderError(wireWorkspaceTargetError(err, protocol.ErrPathForbidden), protocol.ErrPluginRefused)
}

func settleSkillReview(call keyedCall, in protocol.ReviewSkillRequest, err error, recovering bool) ([]byte, error) {
	if errors.Is(err, frame.ErrConflict) {
		return nil, err
	}
	if errors.Is(err, plugin.ErrCommandUnconfirmed) || errors.Is(err, skills.ErrPublicationUnconfirmed) ||
		recovering && (errors.Is(err, plugin.ErrUnavailable) || errors.Is(err, plugin.ErrStale)) {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	if err != nil && !errors.Is(err, skills.ErrPublicationRefused) {
		failure := toFailure(wireSkillDecisionError(err))
		if errors.Is(failure, protocol.ErrInternal) {
			return nil, errors.Join(operation.ErrOutcomePending, err)
		}
		return encodeStoredOutcome(failed(failure))
	}
	review := protocol.SkillProposal{ID: in.ProposalID, WorkspaceID: in.WorkspaceID, Author: in.Author, Digest: in.Digest, Status: protocol.ProposalRejected}
	result := &protocol.Publication{ProposalID: in.ProposalID, Decision: protocol.PublicationRejected, State: protocol.PublicationNotRequired}
	if in.Decision == protocol.SkillApprove {
		review.Status = protocol.ProposalApproved
		result.Decision = protocol.PublicationApproved
		result.State = protocol.PublicationPublished
		if errors.Is(err, skills.ErrPublicationRefused) {
			result.State = protocol.PublicationFailed
			result.Problem = new(protocol.NewFailure(protocol.ErrProposalChanged, "The approved document could not be published at its reviewed target.").Problem())
		}
	}
	result.Version = skillProposalVersion(review)
	return encodeAtomicResult(call.method, result)
}
