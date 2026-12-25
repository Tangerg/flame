package workspace

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
)

// directoryTrail keeps the directories open that led to the last entry.
// A lookup from the root opens every directory of every path again, which is
// most of the time a large workspace takes.
type directoryTrail struct {
	root *os.Root
	open []openDirectory
}

type openDirectory struct {
	name   string
	handle *os.Root
}

// enter returns the directory at a physical path, open until the next call.
// Git still lists the files of a directory that was deleted or replaced by a
// file or a link; there is none to enter then.
func (d *directoryTrail) enter(directory string) (*os.Root, bool, error) {
	var names []string
	if directory != "" && directory != "." {
		names = strings.Split(directory, "/")
	}
	shared := 0
	for shared < min(len(names), len(d.open)) && names[shared] == d.open[shared].name {
		shared++
	}
	if err := d.leave(shared); err != nil {
		return nil, false, err
	}
	parent := d.root
	if shared > 0 {
		parent = d.open[shared-1].handle
	}
	for _, name := range names[shared:] {
		handle, err := openChild(parent, name)
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		d.open = append(d.open, openDirectory{name: name, handle: handle})
		parent = handle
	}
	return parent, true, nil
}

func openChild(parent *os.Root, name string) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, os.ErrNotExist
	}
	return parent.OpenRoot(name)
}

func (d *directoryTrail) leave(depth int) error {
	var err error
	for _, directory := range d.open[depth:] {
		err = errors.Join(err, directory.handle.Close())
	}
	d.open = d.open[:depth]
	return err
}

func (d *directoryTrail) Close() error {
	return errors.Join(d.leave(0), d.root.Close())
}

func (d *directoryTrail) read(directory string, limit int) (_ []fs.DirEntry, err error) {
	if limit < 0 {
		return nil, errors.New("workspace: directory entry limit must not be negative")
	}
	handle, exists, err := d.enter(directory)
	if err != nil {
		return nil, fmt.Errorf("list %q: %w", directory, err)
	}
	if !exists {
		return nil, fmt.Errorf("%w: directory %q is gone", workspaceapp.ErrWorkspaceChanged, directory)
	}
	source, err := handle.Open(".")
	if err != nil {
		return nil, fmt.Errorf("list %q: %w", directory, err)
	}
	defer func() {
		if closeErr := source.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close listing directory %q: %w", directory, closeErr))
		}
	}()

	// Read one sentinel entry beyond the contract limit. os.ReadDir(directory)
	// would materialize an unbounded directory before the safety policy had a
	// chance to reject it.
	children, err := source.ReadDir(limit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("list %q: %w", directory, err)
	}
	if len(children) > limit {
		return nil, workspaceapp.ErrFileListTooLarge
	}
	return children, nil
}
