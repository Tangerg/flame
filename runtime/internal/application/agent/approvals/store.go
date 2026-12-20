package approvals

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
)

type RuleStore interface {
	Save(ctx context.Context, rule approval.Rule, priorVersion string) error
	Lookup(ctx context.Context, id string) (approval.RuleStamp, error)

	Visible(ctx context.Context, sessionID identity.SessionID, workspaceID string, limit int) ([]approval.Rule, error)

	Delete(ctx context.Context, id string, version string) error
}
