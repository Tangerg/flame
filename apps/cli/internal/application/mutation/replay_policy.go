package mutation

import (
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/duration"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type ReplayPolicy struct {
	scope     string
	retention time.Duration
	now       func() time.Time
}

func NewReplayPolicy(server protocol.ServerCapabilities, now func() time.Time) (ReplayPolicy, error) {
	if now == nil {
		return ReplayPolicy{}, errors.New("command replay policy clock is nil")
	}
	if server.Scope == "" || strings.TrimSpace(server.Scope) != server.Scope {
		return ReplayPolicy{}, errors.New("invalid command scope")
	}
	ms := server.Limits.ReceiptMs
	if ms <= 0 || ms > duration.MaxMilliseconds {
		return ReplayPolicy{}, errors.New("invalid command retention")
	}
	return ReplayPolicy{scope: server.Scope, retention: time.Duration(ms) * time.Millisecond, now: now}, nil
}

func (p ReplayPolicy) Now() time.Time { return p.now().UTC() }

func (p ReplayPolicy) NewGuard() (authoring.ReplayGuard, error) {
	return p.NewGuardAt(p.Now())
}

func (p ReplayPolicy) NewGuardAt(stagedAt time.Time) (authoring.ReplayGuard, error) {
	if stagedAt.IsZero() {
		return authoring.ReplayGuard{}, errors.New("command staging time is empty")
	}
	return authoring.NewProtectedGuard(p.scope, stagedAt.UTC().Add(p.retention))
}

func (p ReplayPolicy) SameStore(guard authoring.ReplayGuard) bool {
	if guard.Validate() != nil {
		return false
	}
	return guard.Protected() &&
		guard.Namespace() == p.scope
}

func (p ReplayPolicy) Replayable(guard authoring.ReplayGuard) bool {
	return p.SameStore(guard) && p.Now().Before(guard.Until())
}
