package conversation

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

// QuestionRecord is what the conversation holds of a question or a plan review.
type QuestionRecord struct {
	Kind protocol.RequestKind `json:"kind"`
	// Asker is absent when the model asked.
	Asker *question.Asker `json:"asker,omitzero"`
	// Fields is empty for a plan review, and when the Asker wanted consent.
	Fields []question.Field `json:"fields,omitzero"`
	// Decision is empty until the user makes one, and when the Run ended before.
	Decision protocol.AnswerDecision `json:"decision,omitzero"`
	Values   []question.Value        `json:"values,omitzero"`
	Reason   string                  `json:"reason,omitzero"`
}

func (r QuestionRecord) Heading() string {
	if r.Kind == protocol.RequestPlanReview {
		return PlanReview{}.Heading()
	}
	return questionHeading(r.Asker)
}

// Verdict says what became of the whole request. Answers need none.
func (r QuestionRecord) Verdict() string {
	var verdict string
	switch r.Decision {
	case protocol.DecisionAnswer:
		if len(r.Fields) > 0 {
			return ""
		}
		verdict = "Accepted"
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
	if r.Kind == protocol.RequestPlanReview {
		if len(r.Fields) > 0 || len(r.Values) > 0 {
			return errors.New("question record: a plan review has no fields")
		}
		return nil
	}
	err := question.Validate(r.Asker, r.Fields)
	if err == nil && r.Decision == protocol.DecisionAnswer {
		err = question.Accept(r.Fields, r.Values)
	}
	if err != nil {
		return fmt.Errorf("question record: %w", err)
	}
	return nil
}

// Readable leaves out of a transcript what a reader finds elsewhere. A request
// that still waits is an interrupt, and the record of a settled one stands for
// the call that asked. The call of an MCP server goes on after its question.
func Readable(transcript []Block) []Block {
	readable := make([]Block, 0, len(transcript))
	records := make(map[string]int)
	for _, block := range slices.Backward(transcript) {
		switch {
		case block.Record != nil && block.Status == BlockStatusRunning:
			continue
		case block.Record != nil:
			if block.Record.Asker == nil {
				records[block.RunID]++
			}
		case records[block.RunID] > 0 && block.Tool != nil && block.Tool.AsksUser() && block.Tool.Status != ToolError:
			records[block.RunID]--
			continue
		}
		readable = append(readable, block)
	}
	slices.Reverse(readable)
	return readable
}
