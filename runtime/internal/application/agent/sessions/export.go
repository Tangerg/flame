package sessions

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/scope/core/chat"
)

type ExportSnapshot struct {
	Info        Info
	Messages    []chat.Message
	Runs        []run.Run
	Items       []ItemRecord
	Inputs      []InputRecord
	ToolResults []transcript.ToolResultBlob
}

func (c *Coordinator) ExportSession(ctx context.Context, id identity.SessionID, history string) (ExportSnapshot, error) {
	release, err := c.ClaimIdleSession(ctx, id)
	if err != nil {
		return ExportSnapshot{}, err
	}
	defer release()
	return c.snapshots.ReadExport(ctx, id, history)
}

// A replacement must still be overwriting the exact history and metadata
// that were reviewed. In particular an intervening Run may leave title and
// workspace untouched.
type RestoreBasis struct {
	HistoryID   string
	Version     string
	Defaults    string
	Preferences string
	LastRoot    string
	Plan        uint64
}

var ErrRestoreChanged = errors.New("sessions: restore target changed")

func (i Info) RestoreBasis() (RestoreBasis, error) {
	if i.Maintenance != nil || i.ActiveRoot != nil || (i.Goal != nil && i.Goal.Status() == goal.StatusActive) {
		return RestoreBasis{}, run.ErrSessionBusy
	}
	if i.HasUnresolvedEffects {
		return RestoreBasis{}, ErrUnresolvedHistory
	}
	b := RestoreBasis{HistoryID: i.HistoryID, Version: i.Version(), Defaults: i.Session.Defaults().Version, Preferences: i.Preferences.Version}
	if i.LastRoot != nil {
		b.LastRoot = i.LastRoot.ID().String()
	}
	if state, ok := i.Plan.State(); ok {
		b.Plan = state.Revision()
	}
	return b, nil
}

var ErrUnresolvedHistory = errors.New("sessions: history contains unresolved external effects")

func (c *Coordinator) CheckRestore(ctx context.Context, snapshot Snapshot) (RestoreBasis, error) {
	if err := snapshot.Validate(); err != nil {
		return RestoreBasis{}, err
	}
	if err := c.snapshots.CheckIdentities(ctx, snapshot.HistorySnapshot); err != nil {
		return RestoreBasis{}, err
	}
	info, err := c.Info(ctx, snapshot.Session.ID())
	if errors.Is(err, session.ErrNotFound) {
		return RestoreBasis{}, nil
	}
	if err != nil {
		return RestoreBasis{}, err
	}
	return info.RestoreBasis()
}
