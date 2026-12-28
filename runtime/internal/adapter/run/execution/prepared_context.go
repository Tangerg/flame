package execution

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/scope/agent/interaction"
)

// preparedAnnotation is what a context preparation commits with its model
// call: the estimate the provider's report calibrates, and the compaction
// boundary the call adopts once it is dispatched.
type preparedAnnotation struct {
	EstimatedTokens int                      `json:"estimatedTokens"`
	Compaction      *conversation.Compaction `json:"compaction,omitempty"`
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
