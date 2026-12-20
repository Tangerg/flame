package runs

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type ResumeAcceptance struct {
	rulesVersion    string
	validUntil      time.Time
	historyID       string
	sessionID       identity.SessionID
	expected        Pending
	itemChanges     []transcript.Replacement
	rememberedRules []approval.Rule
}

func (c *Coordinator) prepareResumeAcceptance(ctx context.Context, workspaceID string, segmentID identity.SegmentID, parked parkedTree, cmd ResumeCommand) (ResumeAcceptance, error) {
	pending, items := parked.pending, parked.items
	interrupts, err := pending.ProjectInterrupts(items)
	if err != nil {
		return ResumeAcceptance{}, fmt.Errorf("runs: project open interrupts: %w", err)
	}
	if len(interrupts) != len(cmd.Responses) {
		return ResumeAcceptance{}, ErrAnswersIncomplete
	}
	result := ResumeAcceptance{sessionID: cmd.SessionID, historyID: cmd.HistoryID, expected: pending.Clone()}
	stamps := make(map[identity.ItemID]transcript.DecisionStamp, len(interrupts))
	requests := make(map[identity.ItemID]OpenInterrupt, len(interrupts))
	for _, open := range pending.Interrupts {
		requests[open.ItemID] = open
	}
	candidates := map[string]approval.Rule{}
	for _, response := range cmd.Responses {
		open, found := requests[response.ItemID]
		if !found {
			return ResumeAcceptance{}, ErrInterruptNotOpen
		}
		if _, duplicate := stamps[response.ItemID]; duplicate {
			return ResumeAcceptance{}, ErrInvalidInterruptResponse
		}
		stamp := transcript.DecisionStamp{By: transcript.ResolutionOwnerUser, SegmentID: segmentID, ProposalDigest: response.ProposalDigest, Declined: response.Declined}
		if open.Approval != nil {
			prompt, err := open.Approval.Prompt(items[open.ItemID])
			if err != nil {
				return ResumeAcceptance{}, err
			}
			answer := response.Resolution.Approval()
			if answer == nil || stamp.ProposalDigest == "" {
				return ResumeAcceptance{}, ErrInvalidInterruptResponse
			}
			if answer.EditedArguments != "" || answer.RememberScope != "" {
				if response.PreviewExpiresAt.IsZero() {
					return ResumeAcceptance{}, ErrPreviewChanged
				}
				if result.validUntil.IsZero() || response.PreviewExpiresAt.Before(result.validUntil) {
					result.validUntil = response.PreviewExpiresAt
				}
			}
			if answer.RememberScope != "" {
				args, err := prompt.EffectiveArguments(answer.EditedArguments)
				if err != nil {
					return ResumeAcceptance{}, err
				}
				review, err := c.approvalRules.PrepareRule(ctx, prompt.Remember(cmd.SessionID, workspaceID, args, answer.RememberScope, answer.Decision))
				if err != nil {
					return ResumeAcceptance{}, fmt.Errorf("runs: prepare remembered approval rule: %w", err)
				}
				if review.Version != response.RulesVersion || result.rulesVersion != "" && review.Version != result.rulesVersion {
					return ResumeAcceptance{}, ErrPreviewChanged
				}
				result.rulesVersion = review.Version
				if len(review.Conflicts) > 0 {
					return ResumeAcceptance{}, approval.ErrRuleConflict
				}
				rule := review.Candidate
				selector := rule.Selector()
				if prior, exists := candidates[selector]; exists {
					if prior.Decision() != rule.Decision() {
						return ResumeAcceptance{}, approval.ErrRuleConflict
					}
					rule = prior
				} else {
					candidates[selector] = rule
					result.rememberedRules = append(result.rememberedRules, rule)
				}
				stamp.RuleID = rule.ID()
			} else if answer.Decision == approval.Allow {
				if err := c.approvalRules.CheckSource(ctx, prompt.Tool, prompt.SourceFingerprint); err != nil {
					return ResumeAcceptance{}, err
				}
			}
		}
		stamps[response.ItemID] = stamp
	}
	at := time.Now().UTC()
	for id, stamp := range stamps {
		stamp.At = at
		stamps[id] = stamp
	}
	result.itemChanges, err = settleResumeAnswers(interrupts, items, cmd.Responses, stamps)
	if err != nil {
		return ResumeAcceptance{}, err
	}
	return result, nil
}

func (r ResumeAcceptance) HistoryID() string    { return r.historyID }
func (r ResumeAcceptance) RulesVersion() string { return r.rulesVersion }
func (r ResumeAcceptance) ValidAt(t time.Time) bool {
	return r.validUntil.IsZero() || r.validUntil.After(t)
}

func (r ResumeAcceptance) SessionID() identity.SessionID { return r.sessionID }

func (r ResumeAcceptance) Pending() Pending { return r.expected.Clone() }

func (r ResumeAcceptance) RememberedRules() []approval.Rule { return slices.Clone(r.rememberedRules) }

func (r ResumeAcceptance) ItemReplacements() []transcript.Replacement {
	return slices.Clone(r.itemChanges)
}
