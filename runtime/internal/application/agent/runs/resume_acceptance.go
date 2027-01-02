package runs

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type ResumeAcceptance struct {
	validUntil      time.Time
	historyID       string
	sessionID       identity.SessionID
	expected        Pending
	itemChanges     []transcript.Replacement
	rememberedRules []approval.Rule
}

func (c *Coordinator) prepareResumeAcceptance(ctx context.Context, workspaceID string, segmentID identity.SegmentID, parked parkedTree, cmd ResumeCommand) (ResumeAcceptance, []InterruptAnswer, error) {
	pending, items := parked.pending, parked.items
	requests, err := pending.OpenRequests(cmd.SessionID, items)
	if err != nil {
		return ResumeAcceptance{}, nil, fmt.Errorf("runs: read open requests: %w", err)
	}
	if len(requests) != len(cmd.Responses) {
		return ResumeAcceptance{}, nil, ErrAnswersIncomplete
	}
	result := ResumeAcceptance{sessionID: cmd.SessionID, historyID: cmd.HistoryID, expected: pending}
	answers := make([]InterruptAnswer, len(requests))
	stamps := make([]transcript.DecisionStamp, len(requests))
	candidates := map[string]approval.Rule{}
	for i, request := range requests {
		response, found := cmd.Responses[request.Item.ID()]
		if !found {
			return ResumeAcceptance{}, nil, ErrInterruptNotOpen
		}
		stamp := transcript.DecisionStamp{By: transcript.ResolutionOwnerUser, SegmentID: segmentID, ProposalDigest: response.ProposalDigest}
		if prompt := request.Approval; prompt != nil {
			answer := response.Resolution.Approval()
			if answer == nil || stamp.ProposalDigest == "" {
				return ResumeAcceptance{}, nil, ErrInvalidInterruptResponse
			}
			if answer.EditedArguments() != nil || answer.RememberScope() != "" {
				if response.PreviewExpiresAt.IsZero() {
					return ResumeAcceptance{}, nil, ErrPreviewChanged
				}
				if result.validUntil.IsZero() || response.PreviewExpiresAt.Before(result.validUntil) {
					result.validUntil = response.PreviewExpiresAt
				}
			}
			if answer.RememberScope() != "" {
				target, err := prompt.Tool.Ref.ApprovalTarget(answer.EffectiveArguments(prompt.Arguments))
				if err != nil {
					return ResumeAcceptance{}, nil, fmt.Errorf("runs: resolve remembered approval target: %w", err)
				}
				review, err := c.approvalRules.PrepareRule(ctx, prompt.Remember(cmd.SessionID, workspaceID, target, answer.RememberScope(), answer.Decision()))
				if err != nil {
					return ResumeAcceptance{}, nil, fmt.Errorf("runs: prepare remembered approval rule: %w", err)
				}
				if len(review.Conflicts) > 0 {
					return ResumeAcceptance{}, nil, approval.ErrRuleConflict
				}
				rule := review.Candidate
				selector := rule.Selector()
				if prior, exists := candidates[selector]; exists {
					if prior.Decision() != rule.Decision() {
						return ResumeAcceptance{}, nil, approval.ErrRuleConflict
					}
					rule = prior
				} else {
					candidates[selector] = rule
					result.rememberedRules = append(result.rememberedRules, rule)
				}
				stamp.RuleID = rule.ID()
			} else if answer.Decision() == approval.Allow {
				if err := c.approvalRules.CheckSource(ctx, prompt.Tool); err != nil {
					return ResumeAcceptance{}, nil, err
				}
			}
		}
		stamps[i] = stamp
		answers[i] = pending.record.Interrupts[i].answer(response.Resolution, request.Approval)
	}
	at := treeTime(maps.Values(parked.runs))
	result.itemChanges = make([]transcript.Replacement, len(requests))
	for i, request := range requests {
		id := request.Item.ID()
		stamps[i].At = at
		change, err := request.resolve(answers[i].Resolution, stamps[i])
		if err != nil {
			return ResumeAcceptance{}, nil, fmt.Errorf("%w: item %q: %w", ErrInvalidInterruptResponse, id, err)
		}
		items[id] = change.State()
		result.itemChanges[i] = change
	}
	return result, answers, nil
}

func (r ResumeAcceptance) HistoryID() string { return r.historyID }

func (r ResumeAcceptance) ValidAt(t time.Time) bool {
	return r.validUntil.IsZero() || r.validUntil.After(t)
}

func (r ResumeAcceptance) SessionID() identity.SessionID { return r.sessionID }

func (r ResumeAcceptance) Pending() Pending { return r.expected }

func (r ResumeAcceptance) RememberedRules() []approval.Rule { return slices.Clone(r.rememberedRules) }

func (r ResumeAcceptance) ItemReplacements() []transcript.Replacement {
	return slices.Clone(r.itemChanges)
}
