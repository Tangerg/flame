package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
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

type HistoryIndex struct {
	Info         Info
	Runs         []run.Run
	MessageCount int
	Inputs       []IndexedInput
}

type IndexedInput struct {
	Root        identity.RunID
	Item        identity.ItemID
	Origin      transcript.UserInputOrigin
	Attachments int
}

func (c *Coordinator) ReviewHistory(ctx context.Context, selection HistorySelection) (HistoryReview, error) {
	var out HistoryReview
	index, err := c.snapshots.ReadHistoryIndex(ctx, selection.SessionID, selection.Scope)
	if err != nil {
		return out, err
	}
	if index.Info.HistoryID != selection.HistoryID {
		return out, ErrHistoryChanged
	}
	basis := index.Info.RemovableBasis
	fork := selection.Destination != nil
	if fork {
		if selection.SourceVersion != "" && index.Info.Version() != selection.SourceVersion {
			return out, session.ErrRevisionConflict
		}
		if err := c.requireProject(ctx, selection.Destination.Project); err != nil {
			return out, err
		}
		basis = index.Info.HistoryBasis
	}
	out.Basis, err = basis()
	if err != nil {
		return out, err
	}
	boundary, err := transcript.Split(index.Runs, selection.Position, selection.RunID)
	if err != nil {
		return out, err
	}
	if count, err := boundary.Kept.MessageCount(); err != nil || count > index.MessageCount {
		return out, transcript.ErrRunNotFound
	}
	out.Workspace = index.Info.Session.Workspace()
	out.Boundary.Through = boundary.Kept.LastRoot()
	if selection.Scope != HistoryOnly {
		if out.Boundary.Through.IsZero() {
			return out, ErrCheckpointUnavailable
		}
		out.Evidence, err = c.checkpoints.Review(ctx, selection.SessionID, out.Workspace, out.Boundary.Through)
		if err != nil {
			return out, err
		}
	}
	out.Retained, out.Removed = len(boundary.Kept), len(boundary.Dropped)
	if fork {
		out.AffectedRoots = boundary.Kept.RootIDs()
	} else {
		out.AffectedRoots = boundary.Dropped.RootIDs()
	}
	if selection.Scope == FilesOnly {
		out.Retained += out.Removed
		out.Removed = 0
		return out, nil
	}
	affected := make(map[identity.RunID]bool, len(out.AffectedRoots))
	for _, id := range out.AffectedRoots {
		affected[id] = true
	}
	for _, input := range index.Inputs {
		if !affected[input.Root] {
			continue
		}
		out.Attachments += input.Attachments
		if !fork && input.Origin == transcript.UserInputOpening && out.Boundary.Opening.IsZero() {
			out.Boundary.Opening = input.Item
		}
	}
	return out, nil
}
