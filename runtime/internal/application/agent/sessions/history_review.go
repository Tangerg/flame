package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type HistorySelection struct {
	SessionID        identity.SessionID
	HistoryID        string
	RunID            identity.RunID
	Before, Latest   bool
	SourceVersion    string
	Destination      *session.Draft
	Files, FilesOnly bool
}

type HistoryReview struct {
	Basis             HistoryBasis
	Workspace         session.Workspace
	Through           identity.RunID
	Opening           identity.ItemID
	Retained, Removed int
	AffectedRoots     []identity.RunID
	Attachments       int
	Evidence          CheckpointEvidence
}

func (c *Coordinator) ReviewHistory(ctx context.Context, selection HistorySelection) (HistoryReview, error) {
	var out HistoryReview
	material, err := c.snapshots.ReadForkMaterial(ctx, selection.SessionID)
	if err != nil {
		return out, err
	}
	if material.Info.HistoryID != selection.HistoryID {
		return out, ErrHistoryChanged
	}
	basis := material.Info.RemovableBasis
	if selection.Destination != nil {
		if selection.SourceVersion != "" && material.Info.Version() != selection.SourceVersion {
			return out, session.ErrRevisionConflict
		}
		if err := c.requireProject(ctx, selection.Destination.Project); err != nil {
			return out, err
		}
		basis = material.Info.HistoryBasis
	}
	out.Basis, err = basis()
	if err != nil {
		return out, err
	}
	out.Workspace = material.Session.Workspace()
	timeline := transcript.TimelineFromRuns(runsOf(material.Runs))
	through, err := timeline.ResolveRoot(selection.RunID, selection.Before, selection.Latest)
	if err != nil {
		return out, err
	}
	out.Through = through
	boundary, err := timeline.BoundaryAt(through)
	if err != nil {
		return out, err
	}
	if count, ok := boundary.KeepMessageMark.Count(); !ok || count > len(material.Messages) {
		return out, transcript.ErrRunNotFound
	}
	if selection.Files {
		if through.IsZero() {
			return out, ErrCheckpointUnavailable
		}
		out.Evidence, err = c.checkpoints.Review(ctx, selection.SessionID, out.Workspace, through)
		if err != nil {
			return out, err
		}
	}
	dropped := make(map[identity.RunID]bool, len(boundary.Dropped))
	for _, node := range boundary.Dropped {
		dropped[node.ID] = true
	}
	for _, value := range material.Runs {
		if !value.State().IsTerminal() {
			return out, run.ErrSessionBusy
		}
		if !value.Lineage().IsRoot() {
			continue
		}
		cut := dropped[value.ID()]
		if cut && !selection.FilesOnly {
			out.Removed++
		} else {
			out.Retained++
		}
		if cut == (selection.Destination == nil) {
			out.AffectedRoots = append(out.AffectedRoots, value.ID())
		}
	}
	if selection.FilesOnly {
		return out, nil
	}
	for _, input := range material.Inputs {
		cut := dropped[input.RootRunID]
		if cut != (selection.Destination == nil) {
			continue
		}
		if cut && input.Body.Origin == transcript.UserInputOpening && out.Opening.IsZero() {
			out.Opening = input.ItemID
		}
		for _, part := range input.Body.Content {
			if part.Kind == transcript.ImageContent || part.Kind == transcript.AttachmentContent {
				out.Attachments++
			}
		}
	}
	return out, nil
}
