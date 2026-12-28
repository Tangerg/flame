package execution

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/scope/agent/interaction"
)

// An input prepared for one provider release cannot authorize a different
// release. Keep its identity across dispatch, without retaining a connection.
type preparedAnnotation struct {
	Source     plugin.ContributionSource `json:"source"`
	Compaction *conversation.Compaction  `json:"compaction,omitempty"`
}

func decodePreparedAnnotation(intent interaction.ModelCallIntent) (preparedAnnotation, error) {
	if !intent.Annotation.Valid() {
		return preparedAnnotation{}, errors.New("execution: model call has no prepared context annotation")
	}
	annotation, err := intent.Annotation.Decode[preparedAnnotation]()
	if err != nil {
		return preparedAnnotation{}, fmt.Errorf("execution: prepared context annotation: %w", err)
	}
	return annotation, nil
}
