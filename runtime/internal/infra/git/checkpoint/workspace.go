package checkpoint

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	frame "github.com/Tangerg/frame/sdk/go"
)

var errNoWorktree = fmt.Errorf("%w: workspace has no Git worktree", ErrUnavailable)

func (s *Store) checkWorkspace(ctx context.Context, root session.Workspace) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	if err := directoryid.Verify(root); err != nil {
		return err
	}
	// Only a Git worktree bounds the candidate set. A plain workspace such
	// as the user's home may contain the checkpoint store itself.
	inWorktree, err := s.backend.IsRepo(ctx, root.Path())
	if err != nil {
		return fmt.Errorf("checkpoint: inspect workspace: %w", err)
	}
	if !inWorktree {
		return errNoWorktree
	}
	storage, err := filesystem.CanonicalPath(s.root)
	if err != nil {
		return fmt.Errorf("checkpoint: resolve storage: %w", err)
	}
	overlaps, err := filesystem.PathsOverlap(root.Path(), storage)
	if err != nil {
		return fmt.Errorf("checkpoint: compare workspace and storage: %w", err)
	}
	if overlaps {
		return fmt.Errorf("%w: workspace overlaps checkpoint storage", ErrUnavailable)
	}
	return nil
}
