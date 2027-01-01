package execution

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/compaction"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
)

// SessionCompactor writes the summary a user asked for between two Runs.
type SessionCompactor struct {
	compactor *compaction.Compactor
	composer  *WorkingContextComposer
}

func NewSessionCompactor(compactor *compaction.Compactor, composer *WorkingContextComposer) (*SessionCompactor, error) {
	if compactor == nil || composer == nil {
		return nil, errors.New("execution: compactor and working contexts are required")
	}
	return &SessionCompactor{compactor: compactor, composer: composer}, nil
}

func (s *SessionCompactor) AuthorizeCompaction(ctx context.Context, scope runs.ExecutionScope) error {
	return s.composer.authorizeCompaction(ctx, scope.SessionID, scope.Workspace)
}

func (s *SessionCompactor) CompactContext(ctx context.Context, input runs.ContextCompaction) (conversation.Compaction, error) {
	ctx = executionctx.WithRun(executionctx.WithRunScope(ctx, input.ExecutionScope, run.Capabilities{}), input.RunID)
	return s.compactor.Summarize(ctx, input.SessionID, input.Direction)
}

var _ runs.ContextCompactor = (*SessionCompactor)(nil)
