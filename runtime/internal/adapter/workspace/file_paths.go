package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/sdk/go/repository"

	"github.com/Tangerg/frame/sdk/go"
)

// ListPaths names the files below a directory. A folder that cannot be opened
// has none to offer, but does not hide those beside it.
func (b FileBrowser) ListPaths(ctx context.Context, root session.Workspace, directory string) (_ workspaceapp.FileNames, err error) {
	handle, err := openBoundRoot(root)
	if err != nil {
		return workspaceapp.FileNames{}, fmt.Errorf("open listing root: %w", err)
	}
	listing := pathListing{
		root: root, git: b.repository(ctx), directories: &directoryTrail{root: handle},
		FileNames: workspaceapp.FileNames{Paths: []string{}}, repositories: []string{directory},
	}
	defer func() { err = errors.Join(err, listing.directories.Close()) }()
	for len(listing.repositories) > 0 && !listing.Truncated {
		next := listing.repositories[0]
		listing.repositories = listing.repositories[1:]
		if err := listing.add(ctx, next); err != nil && (next == directory || !outOfReach(err)) {
			return workspaceapp.FileNames{}, err
		}
	}
	slices.Sort(listing.Paths)
	return listing.FileNames, nil
}

// pathListing collects names. Git leaves a repository inside another folder to
// itself, so each one is asked for its own.
type pathListing struct {
	workspaceapp.FileNames
	root         session.Workspace
	git          git.Workspace
	directories  *directoryTrail
	repositories []string
}

func outOfReach(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, workspaceapp.ErrWorkspaceChanged)
}

func (l *pathListing) add(ctx context.Context, directory string) error {
	scope, err := resolveFileSelection(l.root, directory)
	if err != nil {
		return err
	}
	if !scope.directory {
		return workspaceapp.ErrNotDirectory
	}
	if insideGitMetadata(scope.physical) {
		return nil
	}
	scope.directories = l.directories
	files, tracked, err := scope.trackedFiles(ctx, l.git, false)
	switch {
	case err != nil:
		return err
	case tracked:
		return l.addTracked(ctx, scope, files)
	case scope.backstopExcluded():
		return nil
	default:
		return l.walk(ctx, scope)
	}
}

func (l *pathListing) addTracked(ctx context.Context, scope fileSelection, files []string) error {
	if room := maxListEntries - len(l.Paths); len(files) > room {
		slices.SortStableFunc(files, func(a, b string) int {
			return cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/"))
		})
		files, l.Truncated = files[:room], true
	}
	for _, name := range files {
		if err := frame.ContextError(ctx); err != nil {
			return err
		}
		name = strings.TrimSuffix(name, "/")
		found, exists, err := scope.find(name)
		if err != nil && !outOfReach(err) {
			return err
		}
		if err != nil || !exists {
			continue
		}
		if found.info.IsDir() {
			if _, err := found.directory.Lstat(path.Join(found.name(), repository.MetadataDirectory)); err == nil {
				l.repositories = append(l.repositories, name)
			}
			continue
		}
		l.addFile(name, found.path, found.info.Mode())
	}
	return nil
}

// addFile takes a link for the file that it leads to.
func (l *pathListing) addFile(logical, physical string, mode fs.FileMode) {
	if mode&fs.ModeSymlink != 0 {
		target, err := l.directories.root.Stat(physical)
		if err != nil {
			return
		}
		mode = target.Mode()
	}
	if mode.IsRegular() {
		l.Paths = append(l.Paths, logical)
	}
}

// walk goes through a folder that Git does not know, level by level, so that the
// files nearest to it come before there are too many.
func (l *pathListing) walk(ctx context.Context, scope fileSelection) error {
	visited := len(l.Paths)
	for pending := []string{""}; len(pending) > 0 && !l.Truncated; pending = pending[1:] {
		if err := frame.ContextError(ctx); err != nil {
			return err
		}
		directory := pending[0]
		children, more, err := scope.directories.read(path.Join(scope.physical, directory), maxListEntries-visited)
		if err != nil && directory != "" && outOfReach(err) {
			continue
		}
		if err != nil {
			return err
		}
		if directory != "" && slices.ContainsFunc(children, isGitMetadata) {
			l.repositories = append(l.repositories, path.Join(scope.logical, directory))
			continue
		}
		visited, l.Truncated = visited+len(children), more
		for _, child := range children {
			name := path.Join(directory, child.Name())
			switch {
			case child.IsDir() && !backstopExclude[child.Name()]:
				pending = append(pending, name)
			case !child.IsDir() && !isGitMetadata(child):
				l.addFile(path.Join(scope.logical, name), path.Join(scope.physical, name), child.Type())
			}
		}
	}
	return nil
}

func isGitMetadata(entry fs.DirEntry) bool { return entry.Name() == repository.MetadataDirectory }
