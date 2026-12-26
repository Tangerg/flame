package approvals

import (
	"context"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
)

type RuleStore interface {
	Visible(ctx context.Context, sessionID identity.SessionID, workspaceID string, limit int) ([]approval.Rule, error)
	Add(ctx context.Context, rule approval.Rule) error
	Remove(ctx context.Context, target approval.RuleTarget) (createdAt time.Time, err error)
}
