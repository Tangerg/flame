package plan

import (
	"errors"
	"strings"
)

type ReviewVerdict string

const (
	Approve        ReviewVerdict = "approvePlan"
	RequestChanges ReviewVerdict = "requestChanges"
	Reject         ReviewVerdict = "rejectPlan"
)

type Decision struct {
	Verdict ReviewVerdict `json:"verdict"`
	Reason  string        `json:"reason,omitempty"`
}

func (d Decision) Validate() error {
	if strings.TrimSpace(d.Reason) != d.Reason {
		return errors.New("plan: review reason contains surrounding whitespace")
	}
	switch d.Verdict {
	case Approve:
		if d.Reason != "" {
			return errors.New("plan: approval cannot include a rejection reason")
		}
	case RequestChanges:
		if d.Reason == "" {
			return errors.New("plan: changes require a reason")
		}
	case Reject:
	default:
		return errors.New("plan: invalid review verdict")
	}
	return nil
}

// Preserve the exact authored proposal even when a later revision becomes current.
type Review struct {
	Proposal Snapshot  `json:"proposal"`
	Prompt   string    `json:"prompt"`
	Decision *Decision `json:"decision,omitzero"`
}

func (r Review) Validate() error {
	proposed, err := Restore(r.Proposal)
	if err != nil {
		return err
	}
	if strings.TrimSpace(r.Prompt) == "" || len(proposed.document.Steps) == 0 {
		return errors.New("plan: review requires a prompt and proposed steps")
	}
	if r.Decision != nil {
		return r.Decision.Validate()
	}
	return nil
}

func (r *Review) Clone() *Review {
	if r == nil {
		return nil
	}
	cloned := *r
	cloned.Proposal.Document = r.Proposal.Document.Clone()
	if r.Decision != nil {
		cloned.Decision = new(*r.Decision)
	}
	return &cloned
}

func (r *Review) Equal(other *Review) bool {
	if r == nil || other == nil {
		return r == other
	}
	a, b := r.Proposal, other.Proposal
	return r.Prompt == other.Prompt && a.Document.Equal(b.Document) && a.Revision == b.Revision &&
		a.UpdatedAt.Equal(b.UpdatedAt) &&
		(r.Decision == other.Decision || r.Decision != nil && other.Decision != nil && *r.Decision == *other.Decision)
}
