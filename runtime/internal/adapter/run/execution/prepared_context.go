package execution

import (
	"errors"
	"fmt"
	"maps"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
)

// preparedAnnotation is what a context preparation commits with its model
// call: the estimate the provider's report calibrates, and the compaction
// boundary the call adopts once it is dispatched.
type preparedAnnotation struct {
	EstimatedTokens int                 `json:"estimatedTokens"`
	Compaction      *preparedCompaction `json:"compaction,omitempty"`
}

type preparedCompaction struct {
	Summary        string                       `json:"summary"`
	MessagesBefore int                          `json:"messagesBefore"`
	MessagesAfter  int                          `json:"messagesAfter"`
	Rewrite        *preparedConversationRewrite `json:"rewrite,omitempty"`
}

type preparedConversationRewrite struct {
	ExpectedCount int                `json:"expectedCount"`
	Cutoff        int                `json:"cutoff"`
	PrefixAfter   int                `json:"prefixAfter"`
	Messages      []corechat.Message `json:"messages"`
}

func (p preparedCompaction) fact() (runs.CompactionBoundary, error) {
	if p.Summary == "" || p.MessagesBefore < 1 || p.MessagesAfter < 1 {
		return runs.CompactionBoundary{}, errors.New("execution: invalid prepared context compaction")
	}
	fact := runs.CompactionBoundary{Summary: p.Summary, MessagesBefore: p.MessagesBefore, MessagesAfter: p.MessagesAfter}
	if rewrite := p.Rewrite; rewrite != nil {
		compaction, err := conversation.NewCompaction(rewrite.ExpectedCount, rewrite.Cutoff, rewrite.PrefixAfter, rewrite.Messages)
		if err != nil {
			return runs.CompactionBoundary{}, err
		}
		fact.Rewrite = &compaction
	}
	return fact, nil
}

func encodePreparedAnnotation(annotation preparedAnnotation) (scoperun.Payload, error) {
	if annotation.EstimatedTokens < 0 {
		return scoperun.Payload{}, errors.New("execution: prepared request token estimate is negative")
	}
	return scoperun.EncodePayload(annotation)
}

func decodePreparedAnnotation(intent interaction.ModelCallIntent) (preparedAnnotation, error) {
	if !intent.Annotation.Valid() {
		return preparedAnnotation{}, errors.New("execution: model call has no prepared context annotation")
	}
	annotation, err := intent.Annotation.Decode[preparedAnnotation]()
	if err != nil {
		return preparedAnnotation{}, fmt.Errorf("execution: prepared context annotation: %w", err)
	}
	if annotation.EstimatedTokens < 0 {
		return preparedAnnotation{}, errors.New("execution: prepared request token estimate is negative")
	}
	if annotation.Compaction != nil {
		if _, err := annotation.Compaction.fact(); err != nil {
			return preparedAnnotation{}, err
		}
	}
	return annotation, nil
}

// contextCalibrations holds, per Process, how the provider's reported input
// tokens compare with Runtime's estimate for the last dispatched model call.
type contextCalibrations struct {
	mu      sync.Mutex
	process map[scoperun.ProcessID]ModelContextTokenCalibration
}

func newContextCalibrations() contextCalibrations {
	return contextCalibrations{process: make(map[scoperun.ProcessID]ModelContextTokenCalibration)}
}

func (c *contextCalibrations) observe(process scoperun.ProcessID, estimatedTokens int, reportedTokens int64) error {
	if reportedTokens <= 0 || estimatedTokens == 0 {
		return nil
	}
	calibration, err := newModelContextTokenCalibration(reportedTokens, estimatedTokens)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.process[process] = calibration
	return nil
}

func (c *contextCalibrations) calibration(process scoperun.ProcessID) ModelContextTokenCalibration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.process[process]
}

func (c *contextCalibrations) checkpoint() map[scoperun.ProcessID]ModelContextTokenCalibration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.process)
}

func (c *contextCalibrations) restore(values map[scoperun.ProcessID]ModelContextTokenCalibration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.process)
	maps.Copy(c.process, values)
}
