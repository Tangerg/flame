package persistence

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/samber/lo"
)

type TrajectoryExportConfig struct {
	Snapshots        sessions.SnapshotReader
	Sessions         *SessionStore
	ModelInvocations *ModelInvocationStore
	ToolInvocations  *ToolInvocationStore
	Annotations      *annotationStore
	ReadSnapshot     Transactor
}

type trajectoryExportReader struct {
	snapshots        sessions.SnapshotReader
	sessions         *SessionStore
	modelInvocations *ModelInvocationStore
	toolInvocations  *ToolInvocationStore
	annotations      *annotationStore
	readSnapshot     Transactor
}

func NewTrajectoryExportReader(cfg TrajectoryExportConfig) (*trajectoryExportReader, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{"snapshots", cfg.Snapshots}, {"sessions", cfg.Sessions},
		{"model invocations", cfg.ModelInvocations}, {"Tool invocations", cfg.ToolInvocations},
		{"annotations", cfg.Annotations}, {"read snapshot", cfg.ReadSnapshot},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("persistence: trajectory export %s is required", required.name)
		}
	}
	return &trajectoryExportReader{
		snapshots: cfg.Snapshots, sessions: cfg.Sessions, modelInvocations: cfg.ModelInvocations,
		toolInvocations: cfg.ToolInvocations, annotations: cfg.Annotations, readSnapshot: cfg.ReadSnapshot,
	}, nil
}

func (r *trajectoryExportReader) ReadTrajectoryExport(ctx context.Context, sessionID identity.SessionID) (sessions.TrajectoryEvidence, error) {
	var evidence sessions.TrajectoryEvidence
	err := r.readSnapshot(ctx, func(ctx context.Context) error {
		records, bytes, err := r.sessions.TrajectoryExportSize(ctx, sessionID)
		if err != nil {
			return err
		}
		if records > sessions.MaximumTrajectoryExportRecords || bytes > sessions.MaximumTrajectoryExportBytes {
			return sessions.ErrExportTooLarge
		}
		evidence.Snapshot, err = r.snapshots.ReadSnapshot(ctx, sessionID)
		if err != nil {
			return err
		}
		if err := evidence.Snapshot.Validate(); err != nil {
			return err
		}
		entry, err := r.sessions.entryFor(ctx, evidence.Snapshot.Session)
		if err != nil {
			return err
		}
		evidence.RunOverview = entry.RunOverview
		evidence.Preferences = entry.Preferences
		evidence.HistoryID = entry.HistoryID
		evidence.ModelInvocations, err = r.modelInvocations.ListSessionInvocations(ctx, sessionID)
		if err != nil {
			return err
		}
		evidence.ModelEndpoints, err = r.modelInvocations.ListSessionEndpoints(ctx, sessionID)
		if err != nil {
			return err
		}
		evidence.ToolAttempts, err = r.toolInvocations.ListSession(ctx, sessionID)
		if err != nil {
			return err
		}
		evidence.Annotations, err = r.annotations.ListSession(ctx, sessionID)
		return err
	})
	if err != nil {
		return sessions.TrajectoryEvidence{}, err
	}
	return evidence, nil
}
