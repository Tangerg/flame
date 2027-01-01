package delivery

import (
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func restoreArchiveDecision(snap *transcript.ItemSnapshot, item protocol.ArchiveItem) error {
	value := item.Body.Resolution
	if value == nil {
		return nil
	}
	if (value.ResolvedBy == protocol.ResolvedByOwner) != (value.Decision != "") {
		return errors.New("a request has a decision exactly when its owner made one")
	}
	snap.Decision = transcript.DecisionStamp{At: value.At, By: transcript.ResolutionOwner(value.ResolvedBy), RuleID: value.RuleID, ProposalDigest: value.ProposalDigest}
	return nil
}

func restoreArchivePrompt(snap *transcript.ItemSnapshot, item protocol.ArchiveItem) error {
	resolution := item.Body.Resolution
	if resolution == nil {
		return errors.New("unresolved prompt in terminal history")
	}
	if item.Kind == protocol.ItemQuestion {
		snap.Body = transcript.QuestionBody{Question: transcript.Question{
			Asker: item.Body.Asker, Fields: item.Body.Fields, Answers: resolution.Values, Declined: resolution.Decision == protocol.DecisionDecline,
		}}
		return nil
	}
	if item.Body.Plan == nil {
		return errors.New("missing plan under review")
	}
	proposed, err := restoreArchivePlan(snap.Identity.SessionID.String(), *item.Body.Plan)
	if err != nil {
		return err
	}
	review := &plan.Review{Proposal: proposed}
	if resolution.ResolvedBy == protocol.ResolvedByOwner {
		review.Decision = &plan.Decision{Verdict: plan.ReviewVerdict(resolution.Decision), Reason: resolution.Reason}
	}
	snap.Body = transcript.QuestionBody{Question: transcript.Question{Review: review}}
	return nil
}
