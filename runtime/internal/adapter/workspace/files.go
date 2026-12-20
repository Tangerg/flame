package workspace

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/repository"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	"github.com/Tangerg/frame/sdk/go"
)

const maxListEntries = 20000

func insideGitMetadata(physical string) bool {
	return slices.Contains(strings.Split(physical, "/"), git.MetadataDirectory)
}

var backstopExclude = map[string]bool{
	git.MetadataDirectory: true, "node_modules": true, ".next": true, "dist": true,
	"build": true, "target": true, "vendor": true, ".venv": true,
	"venv": true, "__pycache__": true, ".idea": true, ".vscode": true,
	".cache": true, "coverage": true, ".turbo": true, ".svn": true, ".hg": true,
}

func (b FileBrowser) SearchFiles(ctx context.Context, root session.Workspace, selected, glob string) (_ []workspaceapp.FileEntry, err error) {
	scope, err := resolveFileSelection(root, selected)
	if err != nil {
		return nil, err
	}
	catalog, err := scope.openCatalog(ctx, b.repository(ctx), glob, false)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, catalog.scope.handle.Close()) }()
	slices.Sort(catalog.paths)
	entries := make([]workspaceapp.FileEntry, 0, len(catalog.paths))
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
}

func (scope fileSelection) openCatalog(ctx context.Context, backend git.Workspace, pattern string, includeIgnored bool) (_ fileCatalog, err error) {
	if err := frame.ContextError(ctx); err != nil {
		return fileCatalog{}, err
	}
	glob, err := compileGlob(pattern)
	if err != nil {
		return fileCatalog{}, fmt.Errorf("%w: %w", workspaceapp.ErrInvalidFileGlob, err)
	}
	scope.handle, err = openBoundRoot(scope.root)
	if err != nil {
		return fileCatalog{}, fmt.Errorf("open listing root: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, scope.handle.Close())
		}
	}()
	if insideGitMetadata(scope.physical) {
		return fileCatalog{scope: scope}, nil
	}
	paths, tracked, err := scope.trackedFiles(ctx, backend, includeIgnored)
	if err != nil {
		return fileCatalog{}, err
	}
	if !tracked {
		switch {
		case !includeIgnored && scope.backstopExcluded():
			return fileCatalog{scope: scope}, nil
		case !scope.directory:
			paths = []string{scope.logical}
		default:
			paths, err = walkFiles(ctx, scope, includeIgnored, maxListEntries)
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
			if relative, ok := listingRelativePath(candidate, scope.logical); ok && glob.matches(relative) {
				matches = append(matches, candidate)
			}
		}
		paths = matches
	}
	return fileCatalog{scope: scope, paths: paths}, nil
}

func (scope fileSelection) trackedFiles(ctx context.Context, backend git.Workspace, includeIgnored bool) ([]string, bool, error) {
	if includeIgnored {
		return nil, false, nil
	}
	// A pathspec in the enclosing repository stops at a Git link.
	directory, selectedFile := scope.selectedPath(), ""
	if !scope.directory {
		directory, selectedFile = filepath.Split(directory)
	}
	files, err := backend.ListFiles(ctx, directory, selectedFile, maxListEntries)
	switch {
	case errors.Is(err, git.ErrNotRepo), errors.Is(err, git.ErrUnavailable):
		return nil, false, nil
	case errors.Is(err, git.ErrResultTooLarge):
		return nil, false, fmt.Errorf("%w: %w", workspaceapp.ErrFileListTooLarge, err)
	case err != nil:
		return nil, false, err
	}
	if selectedFile != "" {
		if slices.Contains(files, selectedFile) {
			return []string{scope.logical}, true, nil
		}
		return nil, true, nil
	}
	if scope.logical != "" {
		for index, file := range files {
			files[index] = scope.logical + "/" + file
		}
	}
	return files, true, nil
}

func (scope fileSelection) backstopExcluded() bool {
	directory := scope.physical
	if !scope.directory {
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
	root      session.Workspace
	logical   string
	physical  string
	directory bool
	handle    *os.Root
}

func resolveFileSelection(root session.Workspace, sub string) (fileSelection, error) {
	sub = path.Clean(filepath.ToSlash(sub))
	if sub == "." {
		sub = ""
	}
	if path.IsAbs(sub) {
		return fileSelection{}, fmt.Errorf("%w: %q is not relative to the workspace", workspaceapp.ErrInvalidFileListPath, sub)
	}
	physicalRoot := root.Path()
	physicalPath, err := filesystem.ResolvePath(physicalRoot, filepath.FromSlash(sub))
	if err != nil {
		return fileSelection{}, fmt.Errorf("inspect listing path %q: %w", sub, err)
	}
	inside, err := filesystem.ContainsPath(physicalRoot, physicalPath)
	if err != nil {
		return fileSelection{}, fmt.Errorf("inspect listing path %q: %w", sub, err)
	}
	if !inside {
		return fileSelection{}, fmt.Errorf("%w: %q escapes the workspace", workspaceapp.ErrInvalidFileListPath, sub)
	}
	info, err := os.Stat(physicalPath)
	if errors.Is(err, os.ErrNotExist) {
		return fileSelection{}, fmt.Errorf("%w: %q does not exist", workspaceapp.ErrInvalidFileListPath, sub)
	}
	if err != nil {
		return fileSelection{}, fmt.Errorf("inspect listing path %q: %w", sub, err)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return fileSelection{}, fmt.Errorf("%w: %q is not a regular file or directory", workspaceapp.ErrInvalidFileListPath, sub)
	}
	physical, err := filepath.Rel(physicalRoot, physicalPath)
	if err != nil {
		return fileSelection{}, fmt.Errorf("inspect listing path %q: %w", sub, err)
	}
	if physical == "." {
		physical = ""
	}
	return fileSelection{
		root: root, logical: sub, physical: filepath.ToSlash(physical), directory: info.IsDir(),
	}, nil
}

func (scope fileSelection) selectedPath() string {
	return filepath.Join(scope.root.Path(), filepath.FromSlash(scope.physical))
}

func (scope fileSelection) inspect(logical string) (workspaceapp.FileEntry, bool, error) {
	_, info, err := scope.lstat(logical)
	if info == nil || err != nil {
		return workspaceapp.FileEntry{}, false, err
	}
	var kind workspaceapp.FileEntryKind
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		kind = workspaceapp.FileEntrySymlink
	case info.IsDir():
		kind = workspaceapp.FileEntryDir
	case info.Mode().IsRegular():
		kind = workspaceapp.FileEntryFile
	default:
		return workspaceapp.FileEntry{}, false, nil
	}
	return workspaceapp.FileEntry{
		Path: logical, Version: fileVersion(logical, info),
		Kind:       kind,
		SizeBytes:  info.Size(),
		ModifiedAt: info.ModTime(),
	}, true, nil
}

func (scope fileSelection) lstat(logical string) (string, os.FileInfo, error) {
	physical := logical
	if scope.logical != scope.physical {
		if !scope.directory && logical == scope.logical {
			physical = scope.physical
		} else {
			relative, ok := listingRelativePath(logical, scope.logical)
			if !ok {
				return "", nil, nil
			}
			physical = path.Join(scope.physical, relative)
		}
	}
	info, err := scope.handle.Lstat(filepath.FromSlash(physical))
	if errors.Is(err, os.ErrNotExist) {
		// git ls-files includes tracked deletions.
		return "", nil, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("inspect %q: %w", logical, err)
	}
	return physical, info, nil
}

func readDirectoryEntries(root *os.Root, directory string, limit int) (_ []fs.DirEntry, err error) {
	if limit < 0 {
		return nil, errors.New("workspace: directory entry limit must not be negative")
	}
	name := rootPath(directory)
	dir, _, err := filesystem.OpenDirectoryAt(root, name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, filesystem.ErrNotDirectory) || errors.Is(err, filesystem.ErrChanged) {
			return nil, fmt.Errorf("%w: %q: %w", workspaceapp.ErrInvalidFileListPath, directory, err)
		}
		return nil, fmt.Errorf("list %q: %w", directory, err)
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close listing directory %q: %w", directory, closeErr))
		}
	}()

	// Read one sentinel entry beyond the contract limit. os.ReadDir(directory)
	// would materialize an unbounded directory before the safety policy had a
	// chance to reject it.
	children, err := dir.ReadDir(limit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("list %q: %w", directory, err)
	}
	if len(children) > limit {
		return nil, fmt.Errorf("%w: more than %d entries in %q", workspaceapp.ErrFileListTooLarge, limit, directory)
	}
	return children, nil
}

func walkFiles(ctx context.Context, scope fileSelection, includeIgnored bool, maximumEntries int) ([]string, error) {
	var files []string
	pendingDirectories := []string{scope.physical}
	visitedEntries := 0
	for len(pendingDirectories) > 0 {
		if err := frame.ContextError(ctx); err != nil {
			return nil, err
		}
		directory := pendingDirectories[0]
		pendingDirectories[0] = ""
		pendingDirectories = pendingDirectories[1:]
		children, err := readDirectoryEntries(scope.handle, directory, maximumEntries-visitedEntries)
		if err != nil {
			return nil, fmt.Errorf("walk %q: %w", scope.physical, err)
		}
		visitedEntries += len(children)
		for _, child := range children {
			if err := frame.ContextError(ctx); err != nil {
				return nil, err
			}
			if child.Name() == git.MetadataDirectory {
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
				return nil, fmt.Errorf("walk path %q is outside root %q", candidate, scope.physical)
			}
			files = append(files, path.Join(scope.logical, relative))
		}
	}
	return files, nil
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
func (c fileCatalog) snapshot(ctx context.Context) (map[string]workspaceapp.FileEntry, string, error) {
	versions := sha256.New()
	entries := make(map[string]workspaceapp.FileEntry, len(c.paths))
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

func (c fileCatalog) listEntries(ctx context.Context, backend git.Workspace, plan workspaceapp.FileCatalogPlan) (workspaceapp.FilePage, error) {
	glob, err := compileGlob(plan.Glob)
	if err != nil {
		return workspaceapp.FilePage{}, fmt.Errorf("%w: %w", workspaceapp.ErrInvalidFileGlob, err)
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
		return workspaceapp.FilePage{}, err
	}
	var ignored map[string]bool
	if plan.IncludeIgnored && len(c.paths) > 0 {
		ignored, err = backend.IgnoredChildren(ctx, c.scope.root.Path(), c.paths)
		if errors.Is(err, git.ErrNotRepo) || errors.Is(err, git.ErrUnavailable) {
			ignored = map[string]bool{}
			for candidate, entry := range entries {
				directory := candidate
				if entry.Kind != workspaceapp.FileEntryDir {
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
			return workspaceapp.FilePage{}, err
		}
	}
	values := make([]workspaceapp.FileEntry, 0, len(entries))
	for name, entry := range entries {
		if relative, ok := listingRelativePath(name, c.scope.logical); !ok || len(glob) != 0 && !glob.matches(relative) {
			continue
		}
		entry.Ignored = ignored[name]
		values = append(values, entry)
	}
	return plan.ReadPage(ctx, values, revision)
}

// Check the directory through the handle that will service the read. A
// second path lookup cannot prove which occupant OpenRoot captured.
func openBoundRoot(workspace session.Workspace) (*os.Root, error) {
	handle, err := os.OpenRoot(workspace.Path())
	if err != nil {
		return nil, err
	}
	directory, err := handle.Open(".")
	if err != nil {
		return nil, errors.Join(err, handle.Close())
	}
	id, err := repository.OpenedDirectoryID(workspace.Path(), directory)
	if err = errors.Join(err, directory.Close()); err != nil {
		return nil, errors.Join(err, handle.Close())
	}
	if id != workspace.ID() {
		return nil, errors.Join(workspaceapp.ErrPathOutsideRoot, handle.Close())
	}
	return handle, nil
}
