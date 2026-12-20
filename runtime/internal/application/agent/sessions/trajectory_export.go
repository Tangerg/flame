package sessions

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/samber/lo"
)

const (
	MaximumTrajectoryExportBytes   = 64 << 20
	MaximumTrajectoryExportRecords = 100_000
)

var ErrExportTooLarge = errors.New("sessions: trajectory export exceeds resource limits")

type RecordedToolAttempt struct {
	RunID      identity.RunID
	Invocation runs.ToolAttempt
}

type TrajectoryEvidence struct {
	HistoryID        string
	Preferences      Preferences
	Snapshot         Snapshot
	RunOverview      RunOverview
	ModelInvocations []TrajectoryModel
	ModelEndpoints   []modelref.EndpointObservation
	ToolAttempts     []RecordedToolAttempt
	Annotations      []annotation.Entry
}

type trajectoryExportReader interface {
	ReadTrajectoryExport(context.Context, identity.SessionID) (TrajectoryEvidence, error)
}

type TrajectoryExport struct {
	Session     CatalogEntry
	Evidence    TrajectoryEvidence
	CollectedAt time.Time
}

type TrajectoryExporter struct {
	coordinator *Coordinator
	reader      trajectoryExportReader
}

func NewTrajectoryExporter(coordinator *Coordinator, reader trajectoryExportReader) (*TrajectoryExporter, error) {
	if coordinator == nil || lo.IsNil(reader) {
		return nil, errors.New("sessions: trajectory export requires session admission and snapshot reader")
	}
	return &TrajectoryExporter{coordinator: coordinator, reader: reader}, nil
}

func (e *TrajectoryExporter) Export(ctx context.Context, sessionID identity.SessionID) (TrajectoryExport, error) {
	releaseSession, err := e.coordinator.ClaimIdleSession(ctx, sessionID)
	if err != nil {
		return TrajectoryExport{}, err
	}
	defer releaseSession()

	evidence, err := e.reader.ReadTrajectoryExport(ctx, sessionID)
	if err != nil {
		return TrajectoryExport{}, err
	}
	collectedAt := e.coordinator.now().UTC()
	view := CatalogEntry{Session: evidence.Snapshot.Session, HistoryID: evidence.HistoryID, Preferences: evidence.Preferences, RunOverview: evidence.RunOverview}
	return TrajectoryExport{Session: view, Evidence: evidence, CollectedAt: collectedAt}, nil
}
