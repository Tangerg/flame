package sideload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

type executableSource struct {
	path    string
	version os.FileInfo
	digest  []byte
}

func captureExecutable(ctx context.Context, directory, relative string) (executableSource, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return executableSource{}, err
	}
	defer func() { _ = root.Close() }()
	path := filepath.Join(directory, relative)
	file, err := filesystem.In(root, relative).Open(filesystem.AnySize)
	if err != nil {
		return executableSource{}, fmt.Errorf("could not open the program %s: %w", path, localfile.Unusable(err))
	}
	defer func() { _ = file.Close() }()
	if runtime.GOOS != "windows" && file.Info().Mode().Perm()&filesystem.ExecutableBits == 0 {
		return executableSource{}, fmt.Errorf("entry %q is not executable", path)
	}
	hash := sha256.New()
	if err := file.CopyTo(ctx, hash); err != nil {
		return executableSource{}, fmt.Errorf("could not read the program %s: %w", path, localfile.Unusable(err))
	}
	return executableSource{path: path, version: file.Info(), digest: hash.Sum(nil)}, nil
}

// Executing the source path would reopen it after admission. The private copy
// pins the exact bytes for both native images and interpreter-backed scripts.
func (s executableSource) stage(ctx context.Context, directory string) (string, error) {
	source, err := filesystem.At(s.path).Expect(s.version).Open(filesystem.AnySize)
	if errors.Is(err, filesystem.ErrChanged) {
		return "", fmt.Errorf("entry changed since discovery: %w", err)
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = source.Close() }()
	path := filepath.Join(directory, filepath.Base(s.path))
	target, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, filesystem.PrivateExecutableMode)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	if err := errors.Join(source.CopyTo(ctx, io.MultiWriter(target, hash)), target.Close()); err != nil {
		return "", fmt.Errorf("stage executable: %w", err)
	}
	if !bytes.Equal(s.digest, hash.Sum(nil)) {
		return "", errors.New("entry changed since discovery")
	}
	return path, nil
}
