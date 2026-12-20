package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/infra/git/checkpoint"
)

type Checkpoints struct {
	store *checkpoint.Store
	git   git.Workspace
}

func NewCheckpoints(checkpointDir string, backend git.Workspace) *Checkpoints {
	var store *checkpoint.Store
	if checkpointDir != "" && backend.Command.Path() != "" {
		store = checkpoint.NewStore(checkpointDir, backend)
	}
	return &Checkpoints{store: store, git: backend}
}

func (c *Checkpoints) CheckpointsEnabled() bool {
	return c.store != nil
}

func (c *Checkpoints) Snapshot(ctx context.Context, sessionID identity.SessionID, cwd string, runID identity.RunID) error {
	if !c.CheckpointsEnabled() {
		return nil
	}
	// Only a real git repo is checkpointed: its .gitignore bounds the whole-tree git
	// add, while a non-repo directory such as home would stage millions of files.
	repository, err := c.git.IsRepo(ctx, cwd)
	if err != nil {
		return fmt.Errorf("checkpoints: inspect workspace: %w", err)
	}
	if !repository {
		return nil
	}
	return c.store.Snapshot(ctx, sessionID.String(), cwd, runID.String())
}

func (c *Checkpoints) Review(ctx context.Context, sessionID identity.SessionID, cwd string, runID identity.RunID) (sessions.CheckpointEvidence, error) {
	if !c.CheckpointsEnabled() {
		return sessions.CheckpointEvidence{}, sessions.ErrCheckpointUnavailable
	}
	evidence, err := c.store.Review(ctx, sessionID.String(), cwd, runID.String())
	return sessions.CheckpointEvidence(evidence), checkpointError(err)
}
func (c *Checkpoints) Restore(ctx context.Context, sessionID identity.SessionID, cwd string, runID identity.RunID, approved sessions.CheckpointEvidence) error {
	if !c.CheckpointsEnabled() {
		return sessions.ErrCheckpointUnavailable
	}
	return checkpointError(c.store.Restore(ctx, sessionID.String(), cwd, runID.String(), checkpoint.Evidence(approved)))
}
func checkpointError(err error) error {
	switch {
	case errors.Is(err, checkpoint.ErrChanged):
		return sessions.ErrWorkspaceChanged
	case errors.Is(err, checkpoint.ErrUnavailable):
		return fmt.Errorf("%w: %w", sessions.ErrCheckpointUnavailable, err)
	case errors.Is(err, checkpoint.ErrConflict):
		return fmt.Errorf("%w: %w", sessions.ErrCheckpointConflict, err)
	case errors.Is(err, checkpoint.ErrRestoreIncomplete):
		return fmt.Errorf("%w: %w", sessions.ErrCheckpointRestoreIncomplete, err)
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
