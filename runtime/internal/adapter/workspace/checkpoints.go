package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/infra/git/checkpoint"
)

type Checkpoints struct {
	store *checkpoint.Store
}

func OpenCheckpoints(ctx context.Context, checkpointDir string, backend git.Workspace) (*Checkpoints, error) {
	if checkpointDir == "" || backend.Command.Path() == "" {
		return &Checkpoints{}, nil
	}
	store, err := checkpoint.Open(ctx, checkpointDir, backend)
	if err != nil {
		return nil, err
	}
	return &Checkpoints{store: store}, nil
}

func (c *Checkpoints) CheckpointsEnabled() bool {
	return c.store != nil
}

func (c *Checkpoints) Snapshot(ctx context.Context, sessionID identity.SessionID, root session.Workspace, runID identity.RunID) error {
	if !c.CheckpointsEnabled() {
		return nil
	}
	return c.store.Snapshot(ctx, sessionID.String(), root, runID.String())
}

func (c *Checkpoints) Review(ctx context.Context, sessionID identity.SessionID, root session.Workspace, runID identity.RunID) (sessions.CheckpointEvidence, error) {
	if !c.CheckpointsEnabled() {
		return sessions.CheckpointEvidence{}, sessions.ErrCheckpointUnavailable
	}
	evidence, err := c.store.Review(ctx, sessionID.String(), root, runID.String())
	return sessions.CheckpointEvidence(evidence), checkpointError(err)
}

func (c *Checkpoints) Restore(ctx context.Context, sessionID identity.SessionID, root session.Workspace, runID identity.RunID, approved sessions.CheckpointEvidence) error {
	if !c.CheckpointsEnabled() {
		return sessions.ErrCheckpointUnavailable
	}
	return checkpointError(c.store.Restore(ctx, sessionID.String(), root, runID.String(), checkpoint.Evidence(approved)))
}

func checkpointError(err error) error {
	switch {
	case errors.Is(err, checkpoint.ErrChanged), errors.Is(err, directoryid.ErrChanged):
		return sessions.ErrWorkspaceChanged
	case errors.Is(err, checkpoint.ErrUnavailable):
		return fmt.Errorf("%w: %w", sessions.ErrCheckpointUnavailable, err)
	case errors.Is(err, checkpoint.ErrConflict):
		return fmt.Errorf("%w: %w", sessions.ErrCheckpointConflict, err)
	default:
		return err
	}
}

func (c *Checkpoints) DropSession(ctx context.Context, sessionID identity.SessionID) error {
	if !c.CheckpointsEnabled() {
		return nil
	}
	return c.store.DropSession(ctx, sessionID.String())
}
