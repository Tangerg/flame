package skillauthoring

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/Tangerg/flame/runtime/internal/domain/skills"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

func moveDirectoryID(root *os.Root, path string) (string, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%w: %q is not a directory", skills.ErrConflict, path)
	}
	return openedID(filesystem.In(root, path).Expect(info).OpenDirectory())
}

func documentFileID(root *os.Root, path string) (string, error) {
	info, err := root.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return openedID(filesystem.In(root, path).Expect(info).Open(filesystem.AnySize))
}

func openedID(file *filesystem.File, err error) (string, error) {
	if err != nil {
		return "", err
	}
	id, err := file.ID()
	return id, errors.Join(err, file.Close())
}
