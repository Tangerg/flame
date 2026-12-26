package filesystem

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
)

// AnySize is the byte limit of a file that may have any size.
const AnySize int64 = math.MaxInt64

// Location is where a file or directory is looked up. What is there can change
// at any time.
type Location struct {
	files    files
	name     string
	expected os.FileInfo
}

type files interface {
	Stat(name string) (os.FileInfo, error)
	Lstat(name string) (os.FileInfo, error)
	OpenFile(name string, flag int, perm os.FileMode) (*os.File, error)
}

type hostFiles struct{}

func (hostFiles) Stat(path string) (os.FileInfo, error)  { return os.Stat(path) }
func (hostFiles) Lstat(path string) (os.FileInfo, error) { return os.Lstat(path) }
func (hostFiles) OpenFile(path string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(path, flag, perm)
}

// At is a path of the host.
func At(path string) Location { return Location{files: hostFiles{}, name: path} }

// In is a name beneath an open root. No link leads out of it.
func In(root *os.Root, name string) Location { return Location{files: root, name: name} }

func (l Location) Join(name string) Location {
	return Location{files: l.files, name: filepath.Join(l.name, name)}
}

// Expect admits only what was found there before: the same version of a file, or
// the same directory, whose entries can have changed.
func (l Location) Expect(found os.FileInfo) Location {
	l.expected = found
	return l
}

func (l Location) Stat() (os.FileInfo, error)  { return l.files.Stat(l.name) }
func (l Location) Lstat() (os.FileInfo, error) { return l.files.Lstat(l.name) }

// Verify fails with [ErrChanged] once the expected directory is not at the
// location any more.
func (l Location) Verify() error {
	current, err := l.Stat()
	if err != nil {
		return lost(err)
	}
	if !os.SameFile(l.expected, current) {
		return ErrChanged
	}
	return nil
}

func (l Location) find() (os.FileInfo, error) {
	if l.expected != nil {
		return l.expected, nil
	}
	return l.Stat()
}

// Open opens a regular file of at most maximumBytes.
func (l Location) Open(maximumBytes int64) (*File, error) {
	found, err := l.find()
	if err != nil {
		return nil, err
	}
	if !found.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: mode %s", ErrNotRegular, found.Mode().Type())
	}
	if found.Size() > maximumBytes {
		return nil, FileSizeLimitError{Size: found.Size(), Limit: maximumBytes}
	}
	file, err := l.open(maximumBytes)
	if err != nil {
		return nil, err
	}
	if !SameVersion(found, file.info) {
		return nil, errors.Join(ErrChanged, file.Close())
	}
	return file, nil
}

func (l Location) OpenDirectory() (*File, error) {
	found, err := l.find()
	if err != nil {
		return nil, err
	}
	if !found.IsDir() {
		return nil, ErrNotDirectory
	}
	directory, err := l.open(0)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(found, directory.info) {
		return nil, errors.Join(ErrChanged, directory.Close())
	}
	return directory, nil
}

func (l Location) open(maximumBytes int64) (*File, error) {
	handle, err := l.files.OpenFile(l.name, readOnly, 0)
	if err != nil {
		return nil, lost(err)
	}
	info, err := handle.Stat()
	if err != nil {
		return nil, errors.Join(err, handle.Close())
	}
	return &File{File: handle, info: info, location: l, limit: maximumBytes}, nil
}

// lost words that nothing is left where something was found before.
func lost(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %w", ErrChanged, err)
	}
	return err
}

// Read returns the complete content of a regular file of at most maximumBytes.
func (l Location) Read(ctx context.Context, maximumBytes int64) (_ []byte, returned error) {
	file, err := l.Open(maximumBytes)
	if err != nil {
		return nil, err
	}
	defer func() { returned = errors.Join(returned, file.Close()) }()
	return file.ReadAll(ctx)
}

// List returns what [File.List] does.
func (l Location) List(limit int) (_ []os.DirEntry, more bool, returned error) {
	directory, err := l.OpenDirectory()
	if err != nil {
		return nil, false, err
	}
	defer func() { returned = errors.Join(returned, directory.Close()) }()
	return directory.List(limit)
}
