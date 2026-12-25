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
	Runs        []HistoryRun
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

// HistoryBasis identifies the exact history and metadata that were reviewed.
// An intervening Run may leave title and workspace untouched.
type HistoryBasis struct {
	HistoryID   string
	Version     string
	Defaults    string
	Preferences string
	LastRoot    string
	Plan        uint64
}

var ErrRestoreChanged = errors.New("sessions: restore target changed")

func (i Info) HistoryBasis() (HistoryBasis, error) {
	if i.Maintenance != nil || i.ActiveRoot != nil || (i.Goal != nil && i.Goal.Status() == goal.StatusActive) {
		return HistoryBasis{}, run.ErrSessionBusy
	}
	b := HistoryBasis{HistoryID: i.HistoryID, Version: i.Version(), Defaults: i.Session.Defaults().Version, Preferences: i.Preferences.Version}
	if i.LastRoot != nil {
		b.LastRoot = i.LastRoot.ID().String()
	}
	b.Plan, _ = i.Plan.Version().Revision()
	return b, nil
}

// RemovableBasis is for a change that removes Items. They are the only record
// of an unknown outcome, so the user must have seen it first.
func (i Info) RemovableBasis() (HistoryBasis, error) {
	basis, err := i.HistoryBasis()
	if err != nil {
		return HistoryBasis{}, err
	}
	if len(i.Unresolved) > 0 {
		return HistoryBasis{}, ErrUnresolvedHistory
	}
	return basis, nil
}

var ErrUnresolvedHistory = errors.New("sessions: history contains unresolved external effects")

func (c *Coordinator) CheckRestore(ctx context.Context, snapshot Snapshot) (HistoryBasis, error) {
	if err := snapshot.Validate(); err != nil {
		return HistoryBasis{}, err
	}
	if err := c.snapshots.CheckIdentities(ctx, snapshot.HistorySnapshot); err != nil {
		return HistoryBasis{}, err
	}
	info, err := c.Info(ctx, snapshot.Session.ID())
	if errors.Is(err, session.ErrNotFound) {
		return HistoryBasis{}, nil
	}
	if err != nil {
		return HistoryBasis{}, err
	}
	return info.RemovableBasis()
}
