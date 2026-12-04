package checkpoint

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	"github.com/Tangerg/frame/sdk/go"
)

func (s *Store) checkStorageBoundary(ctx context.Context, cwd string) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	workspace, err := filesystem.ResolvePath("", cwd)
	if err != nil {
		return fmt.Errorf("checkpoint: resolve workspace: %w", err)
	}
	storage, err := filesystem.ResolvePath("", s.root)
	if err != nil {
		return fmt.Errorf("checkpoint: resolve storage: %w", err)
	}
	overlaps, err := filesystem.PathsOverlap(workspace, storage)
	if err != nil {
		return fmt.Errorf("checkpoint: compare workspace and storage: %w", err)
	}
	if overlaps {
		return fmt.Errorf("%w: workspace overlaps checkpoint storage", ErrUnavailable)
	}
	return nil
}
