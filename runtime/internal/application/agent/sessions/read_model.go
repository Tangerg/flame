package sessions

import (
	"context"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type Preferences struct {
	Version  string
	Favorite bool
}

type SettledRoot struct {
	Ordinal int64
	ID      identity.RunID
	Ending  run.Ending
}

type CatalogEntry struct {
	InheritedThrough identity.RunID
	Session          session.Session
	HistoryID        string
	Preferences      Preferences
	LastActivityAt   time.Time
	ActiveRoot       *runs.ActiveRoot
	OpenRequests     int
	LastRoot         *SettledRoot
	HasFailedChild   bool
}

func (e CatalogEntry) Version() string {
	return e.HistoryID + "." + strconv.FormatUint(e.Session.Revision(), 10)
}

func (e CatalogEntry) LastRootID() identity.RunID {
	if e.LastRoot == nil {
		return identity.RunID{}
	}
	return e.LastRoot.ID
}

type Activity string

const (
	ActivityIdle       Activity = "idle"
	ActivityStopping   Activity = "stopping"
	ActivityRecovering Activity = "recovering"
)

type Card struct {
	CatalogEntry
	Activity Activity
}

func (e CatalogEntry) Card(control func(runs.ActiveRoot) runs.ControlState) Card {
	if e.ActiveRoot == nil {
		return Card{e, ActivityIdle}
	}
	state := control(*e.ActiveRoot)
	switch {
	case state.Stopping:
		return Card{e, ActivityStopping}
	case state.Recovering:
		return Card{e, ActivityRecovering}
	default:
		return Card{e, Activity(e.ActiveRoot.State())}
	}
}

func (c *Coordinator) Info(ctx context.Context, id identity.SessionID) (Info, error) {
	return c.material.ReadInfo(ctx, id)
}
