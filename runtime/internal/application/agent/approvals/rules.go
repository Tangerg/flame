package approvals

import (
	"context"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

type SessionLookup interface {
	Get(ctx context.Context, id identity.SessionID) (session.Session, error)
}

type RuleChange struct {
	// Replaces is zero for a rule about calls that none covers yet.
	Replaces  approval.RuleTarget
	Tool      tool.Ref
	Authority framevalue.Digest
	Scope     approval.RuleScope
	ExpiresAt time.Time
	Subject   approval.Subject
	Decision  approval.Decision
}
