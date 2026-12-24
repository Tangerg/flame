package conversation

import (
	"errors"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// QuestionRecord is what stays in the conversation of a question or a plan
// review that no longer waits for the user.
type QuestionRecord struct {
	Kind protocol.RequestKind `json:"kind"`
	// Decision is empty when the Run ended before the user made one.
	Decision protocol.AnswerDecision `json:"decision,omitzero"`
	Reason   string                  `json:"reason,omitzero"`
	Answers  []RecordedAnswer        `json:"answers,omitzero"`
}

// RecordedAnswer leaves Answer empty when the user skipped the question.
type RecordedAnswer struct {
	Question string `json:"question"`
	Answer   string `json:"answer,omitzero"`
}

// Verdict says what became of the whole request. Answers need none.
func (r QuestionRecord) Verdict() string {
	var verdict string
	switch r.Decision {
	case protocol.DecisionAnswer:
		return ""
	case protocol.DecisionDecline:
		verdict = "Declined"
	case protocol.DecisionApprovePlan:
		verdict = "Plan approved"
	case protocol.DecisionRequestChanges:
		verdict = "Changes requested"
	case protocol.DecisionRejectPlan:
		verdict = "Plan rejected"
	default:
		verdict = "Not answered"
		if r.Kind == protocol.RequestPlanReview {
			verdict = "Plan not reviewed"
		}
	}
	if r.Reason != "" {
		verdict += " · " + r.Reason
	}
	return verdict
}

func (r QuestionRecord) Validate() error {
	switch {
	case r.Kind == protocol.RequestPlanReview && len(r.Answers) == 0:
		return nil
	case r.Kind == protocol.RequestQuestion && len(r.Answers) > 0:
		return nil
	default:
		return errors.New("question record: its kind and answers disagree")
	}
}

func (r QuestionRecord) Clone() QuestionRecord {
	r.Answers = slices.Clone(r.Answers)
	return r
}

func (r QuestionRecord) Equal(other QuestionRecord) bool {
	return r.Kind == other.Kind && r.Decision == other.Decision && r.Reason == other.Reason && slices.Equal(r.Answers, other.Answers)
}

// Readable leaves out of a transcript what a reader finds elsewhere. A request
// that still waits is an interrupt, and the record of a settled one stands for
// the call that asked.
func Readable(transcript []Block) []Block {
	readable := make([]Block, 0, len(transcript))
	records := make(map[string]int)
	for _, block := range slices.Backward(transcript) {
		switch {
		case block.Question != nil:
			continue
		case block.Record != nil:
			records[block.RunID]++
		case records[block.RunID] > 0 && block.Tool != nil && block.Tool.AsksUser() && block.Tool.Status != ToolError:
			records[block.RunID]--
			continue
		}
		readable = append(readable, block)
	}
	slices.Reverse(readable)
	return readable
}
