package sessions

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"
)

var ErrWorkspaceMutationPending = errors.New("sessions: workspace mutation is pending")

type WorkspaceRollbackSpec struct {
	SessionID      identity.SessionID
	ToRunID        identity.RunID
	RestoreHistory bool
	Evidence       CheckpointEvidence
	Receipt        WorkspaceRollbackReceipt
}

type WorkspaceRollbackReceipt struct {
	Owner       string
	Key         string
	Fingerprint string
}

type WorkspaceMutation struct {
	WorkspaceRollbackSpec
	CWD       string
	Operation Maintenance
}

type CheckpointEvidence struct {
	Before string
	Target string
}

var ErrWorkspaceChanged = errors.New("sessions: workspace changed since review")

type MaintenanceState string

const (
	Restoring           MaintenanceState = "restoring"
	NeedsReconciliation MaintenanceState = "needsReconciliation"
	Committed           MaintenanceState = "committed"
	Failed              MaintenanceState = "failed"
)

type Maintenance struct {
	ID             string
	SessionID      identity.SessionID
	PriorHistoryID string
	HistoryID      string
	State          MaintenanceState
	Files          bool
	UpdatedAt      time.Time
}

var ErrOperationNotFound = errors.New("sessions: history operation not found")

func (c *Coordinator) beginMaintenance(ctx context.Context, id identity.SessionID, expected HistoryBasis, files bool) (Maintenance, error) {
	info, err := c.Info(ctx, id)
	if err != nil {
		return Maintenance{}, err
	}
	basis, err := info.RemovableBasis()
	if err != nil {
		return Maintenance{}, err
	}
	if basis != expected {
		return Maintenance{}, ErrRestoreChanged
	}
	return Maintenance{ID: rand.Text(), SessionID: id, PriorHistoryID: basis.HistoryID, State: Restoring, Files: files, UpdatedAt: c.now().UTC()}, nil
}

func (c *Coordinator) HistoryOperation(ctx context.Context, id identity.SessionID, operationID string) (Maintenance, error) {
	return c.mutations.Operation(ctx, id, operationID)
}

func (c *Coordinator) advanceOperation(ctx context.Context, m Maintenance, state MaintenanceState) (Maintenance, error) {
	m.State = state
	m.UpdatedAt = c.now().UTC()
	if state == Committed {
		entry, err := c.sessions.CatalogEntry(ctx, m.SessionID)
		if err != nil {
			return Maintenance{}, err
		}
		if entry.HistoryID != m.PriorHistoryID {
			m.HistoryID = entry.HistoryID
		}
	}
	return m, c.mutations.SaveOperation(ctx, m)
}
