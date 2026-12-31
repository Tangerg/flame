package workspace

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/repository"
	frame "github.com/Tangerg/frame/sdk/go"
)

const maxListEntries = 100_000

var backstopExclude = map[string]bool{
	repository.MetadataDirectory: true, "node_modules": true, ".next": true, "dist": true,
	"build": true, "target": true, "vendor": true, ".venv": true,
	"venv": true, "__pycache__": true, ".idea": true, ".vscode": true,
	".cache": true, "coverage": true, ".turbo": true, ".svn": true, ".hg": true,
}

func (b FileBrowser) SearchFiles(ctx context.Context, root session.Workspace, selected, glob string) (_ []workspace.FileEntry, err error) {
	scope, err := resolveFileSelection(root, selected)
	if err != nil {
		return nil, err
	}
	catalog, err := scope.openCatalog(ctx, b.repository(ctx), glob, false)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, catalog.scope.directories.Close()) }()
	slices.Sort(catalog.paths)
	entries := make([]workspace.FileEntry, 0, len(catalog.paths))
	for _, candidate := range catalog.paths {
		if err := frame.ContextError(ctx); err != nil {
			return nil, err
		}
		entry, exists, err := catalog.scope.inspect(candidate)
		if err != nil {
			return nil, err
		}
		if exists {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

type fileCatalog struct {
	scope fileSelection
	paths []string
	// closed counts the folders that could not be opened. What is beside them
	// is still in the catalog.
	closed int
}

func (s fileSelection) openCatalog(ctx context.Context, backend git.Workspace, pattern string, includeIgnored bool) (_ fileCatalog, err error) {
	if err := frame.ContextError(ctx); err != nil {
		return fileCatalog{}, err
	}
	glob, err := compileGlob(pattern)
	if err != nil {
		return fileCatalog{}, fmt.Errorf("%w: %w", workspace.ErrInvalidFileGlob, err)
	}
	handle, err := openBoundRoot(s.root)
	if err != nil {
		return fileCatalog{}, fmt.Errorf("open listing root: %w", err)
	}
	s.directories = &directoryTrail{root: handle}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.directories.Close())
		}
	}()
	if repository.InMetadata(s.physical) {
		return fileCatalog{scope: s}, nil
	}
	paths, tracked, err := s.trackedFiles(ctx, backend, includeIgnored)
	if err != nil {
		return fileCatalog{}, err
	}
	if len(paths) > maxListEntries {
		return fileCatalog{}, workspace.ErrFileListTooLarge
	}
	closed := 0
	if !tracked {
		switch {
		case !includeIgnored && s.backstopExcluded():
			return fileCatalog{scope: s}, nil
		case !s.directory:
			paths = []string{s.logical}
		default:
			paths, closed, err = walkFiles(ctx, s, includeIgnored, maxListEntries)
			if err != nil {
				return fileCatalog{}, err
			}
		}
	}
	if len(glob) > 0 {
		matches := paths[:0]
		for _, candidate := range paths {
			if err := frame.ContextError(ctx); err != nil {
				return fileCatalog{}, err
			}
			if relative, ok := listingRelativePath(candidate, s.logical); ok && glob.matches(relative) {
				matches = append(matches, candidate)
			}
		}
		paths = matches
	}
	return fileCatalog{scope: s, paths: paths, closed: closed}, nil
}

func (s fileSelection) trackedFiles(ctx context.Context, backend git.Workspace, includeIgnored bool) ([]string, bool, error) {
	if includeIgnored {
		return nil, false, nil
	}
	// A pathspec in the enclosing repository stops at a Git link.
	directory, selectedFile := s.selectedPath(), ""
	if !s.directory {
		directory, selectedFile = filepath.Split(directory)
	}
	files, err := backend.ListFiles(ctx, directory, selectedFile)
	switch {
	case errors.Is(err, git.ErrNotRepo), errors.Is(err, git.ErrUnavailable):
		return nil, false, nil
	case errors.Is(err, git.ErrResultTooLarge):
		return nil, false, workspace.ErrFileListTooLarge
	case err != nil:
		return nil, false, err
	}
	if selectedFile != "" {
		if slices.Contains(files, selectedFile) {
			return []string{s.logical}, true, nil
		}
		return nil, true, nil
	}
	if s.logical != "" {
		for index, file := range files {
			files[index] = s.logical + "/" + file
		}
	}
	return files, true, nil
}

func (s fileSelection) backstopExcluded() bool {
	directory := s.physical
	if !s.directory {
		directory = path.Dir(directory)
	}
	for _, part := range strings.Split(directory, "/") {
		if backstopExclude[part] {
			return true
		}
	}
	return false
}

type fileSelection struct {
	root        session.Workspace
	logical     string
	physical    string
	directory   bool
	directories *directoryTrail
}

func resolveFileSelection(root session.Workspace, sub string) (fileSelection, error) {
	sub = path.Clean(filepath.ToSlash(sub))
	if sub == "." {
		sub = ""
	}
	if path.IsAbs(sub) {
		return fileSelection{}, workspace.ErrPathOutsideRoot
	}
	selected, err := filesystem.ResolveInside(root.Path(), filepath.FromSlash(sub))
	if errors.Is(err, filesystem.ErrOutside) {
		return fileSelection{}, workspace.ErrPathOutsideRoot
	}
	if err != nil {
		return fileSelection{}, fmt.Errorf("inspect listing path %q: %w", sub, err)
	}
	info, err := os.Stat(selected.Path())
	if err != nil {
		return fileSelection{}, fmt.Errorf("inspect listing path %q: %w", sub, err)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return fileSelection{}, workspace.ErrNotDirectory
	}
	physical := selected.Relative
	if physical == "." {
		physical = ""
	}
	return fileSelection{
		root: root, logical: sub, physical: filepath.ToSlash(physical), directory: info.IsDir(),
	}, nil
}

func (s fileSelection) selectedPath() string {
	return filepath.Join(s.root.Path(), filepath.FromSlash(s.physical))
}

func (s fileSelection) inspect(logical string) (workspace.FileEntry, bool, error) {
	found, exists, err := s.find(logical)
	if errors.Is(err, fs.ErrPermission) {
		// Git also lists the files of a folder that cannot be opened.
		return workspace.FileEntry{}, false, nil
	}
	if !exists || err != nil {
		return workspace.FileEntry{}, false, err
	}
	entry, listed := found.entry(logical)
	return entry, listed, nil
}

type foundEntry struct {
	path string
	info os.FileInfo
	// The directory that holds the entry stays open until the next lookup.
	directory *os.Root
}

func (e foundEntry) name() string { return path.Base(e.path) }

// A selected directory can be a link. Bind the version to the resolved
// file that a subsequent read will open, even when listing an alias.
func (e foundEntry) version() string { return fileVersion(e.path, e.info) }

// Pipes, sockets and devices are not entries of a workspace.
func (e foundEntry) entry(logical string) (workspace.FileEntry, bool) {
	var kind workspace.FileEntryKind
	switch {
	case e.info.Mode()&os.ModeSymlink != 0:
		kind = workspace.FileEntrySymlink
	case e.info.IsDir():
		kind = workspace.FileEntryDir
	case e.info.Mode().IsRegular():
		kind = workspace.FileEntryFile
	default:
		return workspace.FileEntry{}, false
	}
	return workspace.FileEntry{
		Path: logical, Version: e.version(),
		Kind:       kind,
		SizeBytes:  e.info.Size(),
		ModifiedAt: e.info.ModTime(),
	}, true
}

func (s fileSelection) find(logical string) (foundEntry, bool, error) {
	physical := logical
	if s.logical != s.physical {
		if !s.directory && logical == s.logical {
			physical = s.physical
		} else {
			relative, ok := listingRelativePath(logical, s.logical)
			if !ok {
				return foundEntry{}, false, nil
			}
			physical = path.Join(s.physical, relative)
		}
	}
	directory, exists, err := s.directories.enter(path.Dir(physical))
	if err != nil {
		return foundEntry{}, false, fmt.Errorf("inspect %q: %w", logical, err)
	}
	if !exists {
		return foundEntry{}, false, nil
	}
	info, err := directory.Lstat(path.Base(physical))
	if errors.Is(err, os.ErrNotExist) {
		// git ls-files includes tracked deletions.
		return foundEntry{}, false, nil
	}
	if err != nil {
		return foundEntry{}, false, fmt.Errorf("inspect %q: %w", logical, err)
	}
	return foundEntry{path: physical, info: info, directory: directory}, true, nil
}

func walkFiles(ctx context.Context, scope fileSelection, includeIgnored bool, maximumEntries int) (files []string, closed int, err error) {
	pendingDirectories := []string{scope.physical}
	visitedEntries := 0
	for len(pendingDirectories) > 0 {
		if err := frame.ContextError(ctx); err != nil {
			return nil, 0, err
		}
		directory := pendingDirectories[0]
		pendingDirectories[0] = ""
		pendingDirectories = pendingDirectories[1:]
		children, more, err := scope.directories.read(directory, maximumEntries-visitedEntries)
		if errors.Is(err, fs.ErrPermission) && directory != scope.physical {
			closed++
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		if more {
			return nil, 0, workspace.ErrFileListTooLarge
		}
		visitedEntries += len(children)
		for _, child := range children {
			if err := frame.ContextError(ctx); err != nil {
				return nil, 0, err
			}
			if child.Name() == repository.MetadataDirectory {
				continue
			}
			candidate := path.Join(directory, child.Name())
			if child.IsDir() {
				if !includeIgnored && backstopExclude[child.Name()] {
					continue
				}
				pendingDirectories = append(pendingDirectories, candidate)
				continue
			}
			relative, inside := listingRelativePath(candidate, scope.physical)
			if !inside {
				return nil, 0, fmt.Errorf("walk path %q is outside root %q", candidate, scope.physical)
			}
			files = append(files, path.Join(scope.logical, relative))
		}
	}
	return files, closed, nil
}

func listingRelativePath(file, sub string) (string, bool) {
	if sub == "" {
		return file, true
	}
	if file == sub {
		return path.Base(file), true
	}
	return strings.CutPrefix(file, sub+"/")
}

func rootPath(relative string) string {
	if relative == "" {
		return "."
	}
	return relative
}

const (
	maxGlobBytes    = 4096
	maxGlobSegments = 128
)

type fileGlob []string

const anyDirectories = "**"

func compileGlob(pattern string) (fileGlob, error) {
	if pattern == "" {
		return nil, nil
	}
	if len(pattern) > maxGlobBytes || path.IsAbs(pattern) || strings.ContainsRune(pattern, 0) || strings.Count(pattern, "/") >= maxGlobSegments {
		return nil, path.ErrBadPattern
	}
	var glob fileGlob
	for part := range strings.SplitSeq(pattern, "/") {
		if part == "" || part == "." || part == ".." {
			return nil, path.ErrBadPattern
		}
		if part == anyDirectories && len(glob) > 0 && glob[len(glob)-1] == anyDirectories {
			continue
		}
		if _, err := path.Match(part, ""); err != nil {
			return nil, err
		}
		glob = append(glob, part)
	}
	return glob, nil
}

func (g fileGlob) matches(candidate string) bool {
	states := make([]bool, len(g)+1)
	states[0] = true
	for i, part := range g {
		states[i+1] = states[i] && part == anyDirectories
	}
	for component := range strings.SplitSeq(candidate, "/") {
		prev := states[0]
		states[0] = false
		for i, part := range g {
			before := states[i+1]
			if part == anyDirectories {
				states[i+1] = before || states[i]
			} else {
				match, _ := path.Match(part, component)
				states[i+1] = prev && match
			}
			prev = before
		}
	}
	return states[len(g)]
}

func fileVersion(name string, info os.FileInfo) string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q:%s:%d:%d:%d", name, fileStamp(info), info.Size(), info.Mode(), info.ModTime().UnixNano())))
}

// Search and recursive listing use the same ordered set of entry versions.
// A tracked deletion contributes its name to coverage without becoming a file.
func (c fileCatalog) snapshot(ctx context.Context) (map[string]workspace.FileEntry, string, error) {
	versions := sha256.New()
	entries := make(map[string]workspace.FileEntry, len(c.paths))
	slices.Sort(c.paths)
	for _, name := range c.paths {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		entry, exists, err := c.scope.inspect(name)
		if err != nil {
			return nil, "", err
		}
		if exists {
			entries[name] = entry
		}
		fmt.Fprintf(versions, "%q:%s\n", name, entry.Version)
	}
	return entries, fmt.Sprintf("%x", versions.Sum(nil)), nil
}

func (c fileCatalog) listEntries(ctx context.Context, backend git.Workspace, plan workspace.FileCatalogPlan) (workspace.FilePage, error) {
	glob, err := compileGlob(plan.Glob)
	if err != nil {
		return workspace.FilePage{}, fmt.Errorf("%w: %w", workspace.ErrInvalidFileGlob, err)
	}
	seen := make(map[string]bool)
	for _, name := range c.paths {
		for parent := path.Dir(name); parent != "." && parent != c.scope.logical && !seen[parent]; parent = path.Dir(parent) {
			seen[parent] = true
			c.paths = append(c.paths, parent)
		}
	}
	entries, revision, err := c.snapshot(ctx)
	if err != nil {
		return workspace.FilePage{}, err
	}
	var ignored map[string]bool
	if plan.IncludeIgnored && len(c.paths) > 0 {
		ignored, err = backend.IgnoredChildren(ctx, c.scope.root.Path(), c.paths)
		if errors.Is(err, git.ErrNotRepo) || errors.Is(err, git.ErrUnavailable) {
			ignored = map[string]bool{}
			for candidate, entry := range entries {
				directory := candidate
				if entry.Kind != workspace.FileEntryDir {
					directory = path.Dir(candidate)
				}
				for _, part := range strings.Split(directory, "/") {
					if backstopExclude[part] {
						ignored[candidate] = true
						break
					}
				}
			}
		} else if err != nil {
			return workspace.FilePage{}, err
		}
	}
	values := make([]workspace.FileEntry, 0, len(entries))
	for name, entry := range entries {
		if relative, ok := listingRelativePath(name, c.scope.logical); !ok || len(glob) != 0 && !glob.matches(relative) {
			continue
		}
		entry.Ignored = ignored[name]
		values = append(values, entry)
	}
	return plan.ReadPage(ctx, values, revision)
}

func openBoundRoot(bound session.Workspace) (*os.Root, error) {
	root, err := directoryid.OpenRoot(bound)
	if errors.Is(err, directoryid.ErrChanged) {
		return nil, fmt.Errorf("%w: %w", workspace.ErrPathOutsideRoot, err)
	}
	return root, err
}
