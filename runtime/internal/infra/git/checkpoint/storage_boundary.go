package checkpoint

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	frame "github.com/Tangerg/frame/sdk/go"
)

func (s *Store) checkStorageBoundary(ctx context.Context, root session.Workspace) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	if err := directoryid.Verify(root); err != nil {
		return err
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
