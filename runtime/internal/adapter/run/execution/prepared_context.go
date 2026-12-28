package execution

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/run/compaction"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/scope/agent/interaction"
)

// preparedAnnotation is what a context preparation commits with its model
// call: the estimate the provider's report calibrates, and the compaction
// boundary the call adopts once it is dispatched.
type preparedAnnotation struct {
	EstimatedTokens int                 `json:"estimatedTokens"`
	Compaction      *preparedCompaction `json:"compaction,omitempty"`
}

type preparedCompaction struct {
	Summary        string              `json:"summary"`
	MessagesBefore int                 `json:"messagesBefore"`
	MessagesAfter  int                 `json:"messagesAfter"`
	Rewrite        *compaction.Rewrite `json:"rewrite,omitempty"`
}

func (p preparedCompaction) fact() (runs.CompactionBoundary, error) {
	if p.Summary == "" || p.MessagesBefore < 1 || p.MessagesAfter < 1 {
		return runs.CompactionBoundary{}, errors.New("execution: invalid prepared context compaction")
	}
	fact := runs.CompactionBoundary{Summary: p.Summary, MessagesBefore: p.MessagesBefore, MessagesAfter: p.MessagesAfter}
	if rewrite := p.Rewrite; rewrite != nil {
		change, err := conversation.NewCompaction(rewrite.ExpectedCount, rewrite.Cutoff, rewrite.PrefixAfter, rewrite.Messages)
		if err != nil {
			return runs.CompactionBoundary{}, err
		}
		fact.Rewrite = &change
	}
	return fact, nil
}

func decodePreparedAnnotation(intent interaction.ModelCallIntent) (preparedAnnotation, error) {
	if !intent.Annotation.Valid() {
		return preparedAnnotation{}, errors.New("execution: model call has no prepared context annotation")
	}
	annotation, err := intent.Annotation.Decode[preparedAnnotation]()
	if err != nil {
		return preparedAnnotation{}, fmt.Errorf("execution: prepared context annotation: %w", err)
	}
	if annotation.EstimatedTokens <= 0 {
		return preparedAnnotation{}, errors.New("execution: prepared request token estimate must be positive")
	}
	return annotation, nil
}
