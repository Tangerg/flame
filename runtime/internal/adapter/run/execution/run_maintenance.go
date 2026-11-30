package execution

import (
	"context"
	"log/slog"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
)

type RunMaintenance interface {
	Maintain(ctx context.Context, runID identity.RunID) []error
}

type compactionHook interface {
	BeforeCompaction(ctx context.Context, sessionID identity.SessionID, cwd string) (bool, error)
}

func (i *interactionSession) maintainCompletedRoot() {
	if i.start.SessionID.IsZero() {
		return
	}
	for _, err := range i.maintenance.Maintain(i.lifetime.execution, i.start.RunID) {
		if err != nil {
			slog.ErrorContext(i.lifetime.execution, "execution: run maintenance failed",
				telemetry.SessionID(i.start.SessionID), telemetry.Error(err),
			)
		}
	}
}
