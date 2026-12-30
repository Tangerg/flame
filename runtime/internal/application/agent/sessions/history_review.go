package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type HistoryScope uint8

const (
	HistoryOnly HistoryScope = iota
	FilesOnly
	HistoryAndFiles
)

type HistorySelection struct {
	SessionID     identity.SessionID
	HistoryID     string
	RunID         identity.RunID
	Position      transcript.Position
	SourceVersion string
	Destination   *session.Draft
	Scope         HistoryScope
}

type ReviewedBoundary struct {
	Through identity.RunID
	Opening identity.ItemID
}

type HistoryReview struct {
	Basis             HistoryBasis
	Workspace         session.Workspace
	Boundary          ReviewedBoundary
	Retained, Removed int
	AffectedRoots     []identity.RunID
	Attachments       int
	Evidence          CheckpointEvidence
}

func (s HistorySelection) Basis(info Info) (HistoryBasis, error) {
	if info.HistoryID != s.HistoryID {
		return HistoryBasis{}, ErrHistoryChanged
	}
	if s.Destination == nil {
		return info.RemovableBasis()
	}
	if s.SourceVersion != "" && info.Version() != s.SourceVersion {
		return HistoryBasis{}, session.ErrRevisionConflict
	}
	return info.HistoryBasis()
}

func (c *Coordinator) ReviewHistory(ctx context.Context, selection HistorySelection) (HistoryReview, error) {
	out, err := c.snapshots.ReadHistoryReview(ctx, selection)
	if err != nil {
		return HistoryReview{}, err
	}
	if selection.Destination != nil {
		if err := c.requireProject(ctx, selection.Destination.Project); err != nil {
			return HistoryReview{}, err
		}
	}
	if selection.Scope == FilesOnly {
		out.Retained += out.Removed
		out.Removed = 0
	}
	if selection.Scope != HistoryOnly {
		if out.Boundary.Through.IsZero() {
			return HistoryReview{}, ErrCheckpointUnavailable
		}
		out.Evidence, err = c.checkpoints.Review(ctx, selection.SessionID, out.Workspace, out.Boundary.Through)
	}
	return out, err
}
