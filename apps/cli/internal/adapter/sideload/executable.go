package sideload

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

type executableSource struct {
	path    string
	version os.FileInfo
	digest  [sha256.Size]byte
}

func captureExecutable(ctx context.Context, directory, relative string) (_ executableSource, err error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return executableSource{}, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	path := filepath.Join(directory, relative)
	file, err := filesystem.In(root, relative).Open(filesystem.AnySize)
	if err != nil {
		return executableSource{}, fmt.Errorf("could not open the program %s: %w", path, localfile.Unusable(err))
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if !file.HasExecutableMode() {
		return executableSource{}, fmt.Errorf("entry %q is not executable", path)
	}
	digest, err := file.SHA256(ctx)
	if err != nil {
		return executableSource{}, fmt.Errorf("could not read the program %s: %w", path, localfile.Unusable(err))
	}
	return executableSource{path: path, version: file.Info(), digest: digest}, nil
}

// Executing the source path would reopen it after admission. The private copy
// pins the exact bytes for both native images and interpreter-backed scripts.
func (s executableSource) stage(ctx context.Context, directory string) (_ string, err error) {
	source, err := filesystem.At(s.path).Expect(s.version).Open(filesystem.AnySize)
	if errors.Is(err, filesystem.ErrChanged) {
		return "", fmt.Errorf("entry changed since discovery: %w", err)
	}
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	path := filepath.Join(directory, filepath.Base(s.path))
	target, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, filesystem.PrivateExecutableMode)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	if err := errors.Join(source.CopyTo(ctx, io.MultiWriter(target, hash)), target.Close()); err != nil {
		return "", fmt.Errorf("stage executable: %w", err)
	}
	if s.digest != [sha256.Size]byte(hash.Sum(nil)) {
		return "", errors.New("entry changed since discovery")
	}
	return path, nil
}
