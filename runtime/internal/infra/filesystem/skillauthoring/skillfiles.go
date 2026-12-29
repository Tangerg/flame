package skillauthoring

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	skillspec "github.com/Tangerg/scope/skills"
)

func readSkill(ctx context.Context, root *os.Root, dir string) (_ []byte, found bool, _ error) {
	content, err := filesystem.In(root, filepath.Join(dir, skillspec.FileName)).Read(ctx, skills.MaxAuthoredSkillDocumentBytes)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case errors.Is(err, filesystem.ErrFileTooLarge):
		return nil, false, fmt.Errorf("skillauthoring: read %q: %w: %w", dir, skills.ErrDocumentTooLarge, err)
	case err != nil:
		return nil, false, fmt.Errorf("skillauthoring: read %q: %w", dir, err)
	}
	return content, true, nil
}

func writeFile(root *os.Root, path string, content []byte, mode fs.FileMode) (err error) {
	file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("skillauthoring: create %q: %w", path, err)
	}
	defer func() {
		err = errors.Join(err, file.Close())
		if err != nil {
			err = errors.Join(err, root.Remove(path))
		}
	}()
	if _, err := file.Write(content); err != nil {
		return fmt.Errorf("skillauthoring: write %q: %w", path, err)
	}
	if err := file.Chmod(mode); err != nil {
		return fmt.Errorf("skillauthoring: set permissions for %q: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("skillauthoring: sync %q: %w", path, err)
	}
	return nil
}

func replaceFile(ctx context.Context, root *os.Root, destination string, content []byte, mode fs.FileMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	temporary := filepath.Join(filepath.Dir(destination), ".skill-replace-"+rand.Text())
	if err := writeFile(root, temporary, content, mode); err != nil {
		return err
	}
	err := ctx.Err()
	if err == nil {
		err = root.Rename(temporary, destination)
	}
	if err != nil {
		return errors.Join(err, root.Remove(temporary))
	}
	return nil
}
