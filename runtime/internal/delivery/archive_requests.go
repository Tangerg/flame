package delivery

import (
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/protocol"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
)

func restoreArchiveDecision(snap *transcript.ItemSnapshot, item protocol.ArchiveItem) error {
	decisions := item.Body.Decisions
	if len(decisions) == 0 {
		return nil
	}
	if len(decisions) != 1 {
		return errors.New("expected a single request decision")
	}
	value := decisions[0]
	if value.ItemID != item.ID || value.RequestID != requestID(snap.Identity.ItemID) || value.At.IsZero() {
		return errors.New("invalid decision identity")
	}
	snap.Decision = transcript.DecisionStamp{At: value.At, By: transcript.ResolutionOwner(value.ResolvedBy), RuleID: value.RuleID, ProposalDigest: value.ProposalDigest, Declined: value.Decision == string(protocol.DecisionDecline)}
	if value.ResolvedBy != protocol.ResolvedByOwner && value.Decision != "withdrawn" {
		return errors.New("invalid request withdrawal")
	}
	return nil
}

func restoreArchivePrompt(snap *transcript.ItemSnapshot, item protocol.ArchiveItem) error {
	if len(item.Body.Decisions) != 1 {
		return errors.New("unresolved prompt in terminal history")
	}
	decision := item.Body.Decisions[0]
	var question transcript.Question
	if item.Kind == protocol.ItemPlanReview {
		if item.Proposal == nil {
			return errors.New("missing plan under review")
		}
		proposed, err := restoreArchivePlan(snap.Identity.SessionID.String(), *item.Proposal)
		if err != nil {
			return err
		}
		review := &plan.Review{Prompt: item.Body.Prompt, Proposal: proposed.Snapshot()}
		if decision.ResolvedBy == protocol.ResolvedByOwner {
			review.Decision = &plan.Decision{Verdict: plan.ReviewVerdict(decision.Decision), Reason: decision.Reason}
		}
		question.Review = review
	} else {
		question.Fields = archiveQuestionFields(item.Fields)
		if decision.ResolvedBy == protocol.ResolvedByOwner && !snap.Decision.Declined {
			fields := questionFields(question)
			if decision.Decision != string(protocol.DecisionAnswer) || len(fields) != len(decision.Values) {
				return errors.New("missing answer evidence")
			}
			for i, field := range fields {
				entry := decision.Values[i]
				values, ok := questionValue(field, entry)
				if !ok || field.Sensitive || entry.FieldID != field.ID {
					return errors.New("invalid recorded answer")
				}
				question.Answers = append(question.Answers, values)
			}
		}
	}
	snap.Body = transcript.QuestionBody{Question: question}
	return nil
}

func archiveQuestionFields(values []protocol.QuestionField) []transcript.QuestionField {
	fields := make([]transcript.QuestionField, len(values))
	for index, field := range values {
		var options []transcript.QuestionOption
		if len(field.Options) > 0 {
			options = make([]transcript.QuestionOption, len(field.Options))
			for optionIndex, option := range field.Options {
				options[optionIndex] = transcript.QuestionOption{Label: option.Label, Description: option.Description, Preview: option.Preview}
			}
		}
		fields[index] = transcript.QuestionField{
			Prompt: field.Prompt, Header: field.Header, Kind: questioncontract.Kind(field.Type),
			Options: options, Multiple: field.Multiple, AllowCustom: field.AllowCustom,
		}
	}
	return fields
}
