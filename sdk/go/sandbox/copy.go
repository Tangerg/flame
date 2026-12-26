package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

const (
	sourceRole      = "source"
	destinationRole = "destination"
)

const (
	maxWorkspaceCopyBytes     = 512 << 20
	maxWorkspaceCopyFileBytes = 128 << 20
	maxWorkspaceCopyEntries   = 100_000
)

func copyTree(ctx context.Context, source, destination string) error {
	if ctx == nil {
		return errors.New("workspace copy context is required")
	}
	if !filepath.IsAbs(source) {
		return errors.New("workspace copy source must be absolute")
	}
	if !filepath.IsAbs(destination) {
		return errors.New("workspace copy destination must be absolute")
	}
	resolvedSource, err := resolveCopyRoot(source, sourceRole)
	if err != nil {
		return err
	}
	resolvedDestination, err := resolveCopyRoot(destination, destinationRole)
	if err != nil {
		return err
	}
	contained, err := filesystem.ContainsPath(resolvedSource.path, resolvedDestination.path)
	if err != nil {
		return err
	}
	if contained {
		return errors.New("workspace copy destination must not be inside source")
	}

	sourceRoot, sourceInfo, err := openCopyRoot(resolvedSource, sourceRole)
	if err != nil {
		return err
	}
	defer func() { _ = sourceRoot.Close() }()
	destinationRoot, _, err := openCopyRoot(resolvedDestination, destinationRole)
	if err != nil {
		return err
	}
	defer func() { _ = destinationRoot.Close() }()

	copier := treeCopier{source: sourceRoot, destination: destinationRoot}
	if err := copier.copyDirectory(ctx, ".", sourceInfo); err != nil {
		return err
	}
	return copier.restoreDirectoryModes(ctx)
}

type copyRoot struct {
	path string
	info os.FileInfo
}

func resolveCopyRoot(name, role string) (copyRoot, error) {
	physical, err := filepath.EvalSymlinks(name)
	if err != nil {
		return copyRoot{}, fmt.Errorf("resolve workspace copy %s: %w", role, err)
	}
	info, err := os.Stat(physical)
	if err != nil {
		return copyRoot{}, fmt.Errorf("stat workspace copy %s: %w", role, err)
	}
	if !info.IsDir() {
		return copyRoot{}, fmt.Errorf("workspace copy %s %q is not a directory", role, name)
	}
	return copyRoot{path: physical, info: info}, nil
}

func openCopyRoot(expected copyRoot, role string) (*os.Root, os.FileInfo, error) {
	root, err := os.OpenRoot(expected.path)
	if err != nil {
		return nil, nil, fmt.Errorf("open workspace copy %s: %w", role, err)
	}
	opened, err := root.Stat(".")
	if err != nil {
		_ = root.Close()
		return nil, nil, fmt.Errorf("stat opened workspace copy %s: %w", role, err)
	}
	if !opened.IsDir() || !filesystem.SameVersion(expected.info, opened) {
		_ = root.Close()
		return nil, nil, fmt.Errorf("workspace copy %s changed while it was being opened", role)
	}
	return root, opened, nil
}

type directoryMode struct {
	name string
	mode fs.FileMode
}

type treeCopier struct {
	source      *os.Root
	destination *os.Root
	directories []directoryMode
	entries     int
	totalBytes  int64
}

func (t *treeCopier) copyDirectory(ctx context.Context, name string, expected fs.FileInfo) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	portableName := filepath.ToSlash(name)
	directory, err := filesystem.In(t.source, name).Expect(expected).OpenDirectory()
	if err != nil {
		return fmt.Errorf("open source directory %q: %w", portableName, err)
	}
	defer func() { err = errors.Join(err, directory.Close()) }()
	entries, more, err := directory.List(maxWorkspaceCopyEntries - t.entries)
	if err != nil {
		return fmt.Errorf("read source directory %q: %w", portableName, err)
	}
	if more {
		return fmt.Errorf("workspace has more than %d entries", maxWorkspaceCopyEntries)
	}
	t.entries += len(entries)
	for _, entry := range entries {
		if err := t.copyEntry(ctx, filepath.Join(name, entry.Name()), entry); err != nil {
			return err
		}
	}
	if err := directory.Verify(); err != nil {
		return fmt.Errorf("copy source directory %q: %w", portableName, err)
	}
	return nil
}

func (t *treeCopier) copyEntry(ctx context.Context, name string, entry fs.DirEntry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := entry.Info()
	if err != nil {
		return fmt.Errorf("inspect source entry %q: %w", filepath.ToSlash(name), err)
	}
	portableName := filepath.ToSlash(name)
	localName := filepath.FromSlash(portableName)
	if parent := filepath.Dir(localName); parent != "." {
		if err := t.destination.MkdirAll(parent, filesystem.PrivateDirectoryMode); err != nil {
			return fmt.Errorf("create parent for %q: %w", portableName, err)
		}
	}

	switch mode := info.Mode(); {
	case mode.IsDir():
		if err := t.destination.MkdirAll(localName, filesystem.PrivateDirectoryMode); err != nil {
			return fmt.Errorf("create directory %q: %w", portableName, err)
		}
		t.directories = append(t.directories, directoryMode{name: localName, mode: mode.Perm()})
		return t.copyDirectory(ctx, localName, info)
	case mode.IsRegular():
		return t.copyFile(ctx, portableName, localName, info)
	case mode&os.ModeSymlink != 0:
		return t.copySymlink(portableName, localName, info)
	default:
		return fmt.Errorf("unsupported file type %s at %q", mode.Type(), portableName)
	}
}

func (t *treeCopier) copyFile(ctx context.Context, portableName, localName string, info fs.FileInfo) (err error) {
	size := info.Size()
	if size > maxWorkspaceCopyFileBytes {
		return fmt.Errorf("file %q is %d bytes; limit is %d", portableName, size, maxWorkspaceCopyFileBytes)
	}
	if size > maxWorkspaceCopyBytes-t.totalBytes {
		return fmt.Errorf("workspace content exceeds %d bytes", maxWorkspaceCopyBytes)
	}
	t.totalBytes += size

	source, err := filesystem.In(t.source, localName).Expect(info).Open(maxWorkspaceCopyFileBytes)
	if err != nil {
		return fmt.Errorf("open source file %q: %w", portableName, err)
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	destination, err := t.destination.OpenFile(localName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("create destination file %q: %w", portableName, err)
	}
	if err := errors.Join(source.CopyTo(ctx, destination), destination.Close()); err != nil {
		return fmt.Errorf("copy file %q: %w", portableName, err)
	}
	return nil
}

func (t *treeCopier) copySymlink(portableName, localName string, expected fs.FileInfo) error {
	before, err := t.source.Lstat(localName)
	if err != nil || !filesystem.SameVersion(expected, before) || before.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("source symlink %q changed before copy: %w", portableName, errors.Join(err, filesystem.ErrChanged))
	}
	target, err := t.source.Readlink(localName)
	if err != nil {
		return fmt.Errorf("read symlink %q: %w", portableName, err)
	}
	after, err := t.source.Lstat(localName)
	if err != nil || !filesystem.SameVersion(before, after) {
		return fmt.Errorf("source symlink %q changed during copy: %w", portableName, errors.Join(err, filesystem.ErrChanged))
	}
	portableTarget := filepath.ToSlash(target)
	if err := validateSymlinkTarget(portableName, portableTarget); err != nil {
		return err
	}
	// A lexically contained target can escape through another symlink followed
	// by ..; Root resolves that chain against the pinned source authority.
	if _, err := t.source.Stat(localName); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("resolve source symlink %q: %w", portableName, err)
	}
	if err := t.destination.Symlink(filepath.FromSlash(portableTarget), localName); err != nil {
		return fmt.Errorf("create symlink %q: %w", portableName, err)
	}
	return nil
}

func (t *treeCopier) restoreDirectoryModes(ctx context.Context) error {
	slices.Reverse(t.directories)
	for _, directory := range t.directories {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := t.destination.Chmod(directory.name, directory.mode); err != nil {
			return fmt.Errorf("chmod directory %q: %w", directory.name, err)
		}
	}
	return nil
}

func validateSymlinkTarget(name, target string) error {
	const nullCharacter rune = 0

	platformTarget := filepath.FromSlash(target)
	if target == "" ||
		strings.ContainsRune(target, nullCharacter) ||
		strings.ContainsRune(target, '\\') ||
		isAbsolutePortablePath(target, platformTarget) {
		return fmt.Errorf("workspace symlink %q has unsafe target %q", name, target)
	}
	resolved := path.Clean(path.Join(path.Dir(name), target))
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return fmt.Errorf("workspace symlink %q escapes via %q", name, target)
	}
	return nil
}

func isAbsolutePortablePath(portableName, platformName string) bool {
	if path.IsAbs(portableName) ||
		filepath.IsAbs(platformName) ||
		filepath.VolumeName(platformName) != "" {
		return true
	}
	return len(portableName) >= 2 &&
		((portableName[0] >= 'a' && portableName[0] <= 'z') ||
			(portableName[0] >= 'A' && portableName[0] <= 'Z')) &&
		portableName[1] == ':'
}
