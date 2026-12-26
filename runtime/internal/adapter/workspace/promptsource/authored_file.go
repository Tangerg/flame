package promptsource

import (
	"context"
	"errors"
	"fmt"
	"os"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

func readAuthoredPromptFile(ctx context.Context, root *os.Root, path string) ([]byte, error) {
	document, err := filesystem.In(root, path).Read(ctx, workspaceapp.MaxAuthoredPromptDocumentBytes)
	switch {
	case errors.Is(err, filesystem.ErrFileTooLarge):
		return nil, fmt.Errorf("%w: %q: %w", workspaceapp.ErrPromptSourceTooLarge, path, err)
	case errors.Is(err, filesystem.ErrNotRegular), errors.Is(err, filesystem.ErrChanged):
		return nil, fmt.Errorf("%w: %q: %w", workspaceapp.ErrInvalidPromptSource, path, err)
	case err != nil:
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	if err := workspaceapp.ValidateAuthoredPromptDocument(document); err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	return document, nil
}
