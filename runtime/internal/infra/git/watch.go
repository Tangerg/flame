package git

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/fileobservation"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/fsnotify/fsnotify"
)

const gitWatchDebounce = 200 * time.Millisecond

const gitObservationTimeout = 10 * time.Second

func (g Workspace) WatchChanges(lifetime context.Context, roots []string, notify func([]string), report func(error)) (io.Closer, error) {
	if lifetime == nil || notify == nil || report == nil {
		return nil, errors.New("git: watcher lifetime, notifier and reporter are required")
	}
	if g.Command.Path() == "" {
		return nopWatch{}, nil
	}
	lifetime, stop := context.WithCancel(lifetime)
	workspaces, err := g.watchedWorkspaces(lifetime, roots)
	if err != nil {
		stop()
		return nil, err
	}
	if len(workspaces) == 0 {
		stop()
		return nopWatch{}, nil
	}
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		stop()
		return nil, err
	}
	w := &gitWatch{
		backend: g,
		fsw:     fsw, notify: notify, report: report, workspaces: workspaces, lifetime: lifetime, stop: stop,
		done: make(chan struct{}), exited: make(chan struct{}),
	}
	if _, err := w.reconcileDirectories(); err != nil {
		stop()
		return nil, closeFailedWatch(fsw, err)
	}
	go w.run()
	return w, nil
}

type watchedWorkspace struct {
	root     string
	observed comparisonObservation
}

func (g Workspace) watchedWorkspaces(lifetime context.Context, roots []string) ([]watchedWorkspace, error) {
	seen := make(map[string]struct{}, len(roots))
	workspaces := make([]watchedWorkspace, 0, len(roots))
	for _, root := range roots {
		root = filepath.Clean(root)
		if _, duplicate := seen[root]; duplicate {
			continue
		}
		seen[root] = struct{}{}
		observed, err := g.observeComparison(lifetime, root)
		if err != nil {
			return nil, fmt.Errorf("read initial git state for %q: %w", root, err)
		}
		workspaces = append(workspaces, watchedWorkspace{root: root, observed: observed})
	}
	return workspaces, nil
}

func (g Workspace) gitDirectoriesOf(ctx context.Context, root string) (gitDir, commonDir string, err error) {
	gitDirOutput, err := g.run(ctx, root, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", "", err
	}
	gitDir = strings.TrimSuffix(string(gitDirOutput), "\n")
	commonDirOutput, err := g.run(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", err
	}
	commonDir = strings.TrimSuffix(string(commonDirOutput), "\n")
	gitDir, err = filesystem.ResolvePath("", gitDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve git directory: %w", err)
	}
	commonDir, err = filesystem.ResolvePath("", commonDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve common git directory: %w", err)
	}
	for _, directory := range []string{gitDir, commonDir} {
		info, err := os.Stat(directory)
		if err != nil {
			return "", "", fmt.Errorf("stat git directory: %w", err)
		}
		if !info.IsDir() {
			return "", "", fmt.Errorf("git directory %q is not a directory", directory)
		}
	}
	return gitDir, commonDir, nil
}

type gitWatch struct {
	backend    Workspace
	fsw        *fsnotify.Watcher
	notify     func([]string)
	report     func(error)
	workspaces []watchedWorkspace
	lifetime   context.Context
	stop       context.CancelFunc
	done       chan struct{}
	exited     chan struct{}
	closeOnce  sync.Once
	closeErr   error
}

func (g *gitWatch) run() {
	defer close(g.exited)
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("workspace: git watch panicked", telemetry.Panic(recovered))
			g.fail(errors.New("git observation stopped after a defect"))
		}
	}()
	debounce := newGitWatchDebouncer()
	defer debounce.timer.Stop()
	// The initial comparison predates registration of its filesystem inputs.
	debounce.arm()
	for {
		select {
		case <-g.done:
			return
		case event, ok := <-g.fsw.Events:
			if !ok {
				g.fail(errors.New("git observation channel closed"))
				return
			}
			if g.observesPath(event.Name) {
				debounce.arm()
			}
		case err, ok := <-g.fsw.Errors:
			if !ok {
				g.fail(errors.New("git observation channel closed"))
				return
			}
			slog.ErrorContext(g.lifetime, "workspace: git watcher notification failed", telemetry.Error(err))
			// An overflow can lose the event that would have armed a resync.
			debounce.arm()
		case <-debounce.timer.C:
			debounce.armed = false
			if !g.readState(debounce) {
				return
			}
		}
	}
}

func (g *gitWatch) observesPath(path string) bool {
	parent := filepath.Dir(path)
	marker := filepath.Base(path) == MetadataDirectory
	for _, workspace := range g.workspaces {
		directories := workspace.observed.directories
		if directories[path] != 0 || directories[parent] == watchDirectoryContents ||
			marker && directories[parent] == watchGitMarker {
			return true
		}
	}
	return false
}

func (g *gitWatch) readState(debounce *gitWatchDebouncer) bool {
	changed, err := g.refreshWorkspaces()
	added, registrationErr := g.reconcileDirectories()
	err = errors.Join(err, registrationErr)
	if err != nil && g.lifetime.Err() == nil {
		slog.ErrorContext(g.lifetime, "workspace: read watched git state failed", telemetry.Error(err))
		if !debounce.retry() {
			g.fail(fmt.Errorf("git observation failed after retries: %w", err))
			return false
		}
	} else {
		debounce.failures = 0
		if added {
			// Newly registered directories could have changed during the preceding scan.
			debounce.arm()
		}
	}
	if len(changed) > 0 {
		g.notify(changed)
	}
	return true
}

const gitWatchMaxFailures = 5

type gitWatchDebouncer struct {
	timer    *time.Timer
	armed    bool
	failures int
}

func newGitWatchDebouncer() *gitWatchDebouncer {
	timer := time.NewTimer(gitWatchDebounce)
	timer.Stop()
	return &gitWatchDebouncer{timer: timer}
}

func (d *gitWatchDebouncer) arm() {
	if !d.armed {
		d.timer.Reset(gitWatchDebounce)
		d.armed = true
	}
}

func (d *gitWatchDebouncer) retry() bool {
	d.failures++
	if d.failures >= gitWatchMaxFailures {
		return false
	}
	d.timer.Reset(gitWatchDebounce << d.failures)
	d.armed = true
	return true
}

func (g *gitWatch) reconcileDirectories() (bool, error) {
	directories := make(map[string]struct{})
	for _, workspace := range g.workspaces {
		for directory := range workspace.observed.directories {
			directories[directory] = struct{}{}
		}
	}
	return fileobservation.ReplacePaths(g.fsw, directories)
}

// Comparing staged entries keeps a diff read that rewrites .git/index from
// waking its own watcher.
func (g *gitWatch) refreshWorkspaces() ([]string, error) {
	var changed []string
	var failures []error
	for index := range g.workspaces {
		workspace := &g.workspaces[index]
		next, err := g.backend.observeComparison(g.lifetime, workspace.root)
		if err != nil {
			failures = append(failures, fmt.Errorf("read git state for %q: %w", workspace.root, err))
			continue
		}
		if next.state != workspace.observed.state {
			changed = append(changed, workspace.root)
		}
		workspace.observed = next
	}
	return changed, errors.Join(failures...)
}

type comparisonState struct {
	gitDir, head, headRef, baseTip string
	staged                         [sha256.Size]byte
}

type comparisonObservation struct {
	state       comparisonState
	directories map[string]watchDirectoryKind
}

type watchDirectoryKind uint8

const (
	watchGitMarker watchDirectoryKind = iota + 1
	watchDirectoryContents
)

func (w Workspace) observeComparison(lifetime context.Context, root string) (comparisonObservation, error) {
	ctx, cancel := context.WithTimeout(lifetime, gitObservationTimeout)
	defer cancel()
	repository, err := w.IsRepo(ctx, root)
	if err != nil {
		return comparisonObservation{}, err
	}
	if !repository {
		directories, err := watchDiscoveryDirectories(root, "")
		return comparisonObservation{directories: directories}, err
	}
	worktree, err := w.run(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		return comparisonObservation{}, err
	}
	directories, err := watchDiscoveryDirectories(root, strings.TrimSuffix(string(worktree), "\n"))
	if err != nil {
		return comparisonObservation{}, err
	}
	gitDir, commonDir, err := w.gitDirectoriesOf(ctx, root)
	if err != nil {
		return comparisonObservation{}, err
	}
	head, err := w.referenceTip(ctx, root, "HEAD")
	if err != nil {
		return comparisonObservation{}, err
	}
	symbolic, err := w.runAllowingExitCode(ctx, root, 1, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return comparisonObservation{}, err
	}
	headRef := strings.TrimSpace(string(symbolic))
	base, err := w.defaultBranch(ctx, root)
	if err != nil {
		return comparisonObservation{}, err
	}
	index, err := w.run(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return comparisonObservation{}, err
	}

	metadata, err := w.referenceWatchDirectories(ctx, root, gitDir, commonDir, append(base.referenceRoots, "HEAD"))
	if err != nil {
		return comparisonObservation{}, err
	}
	for _, directory := range metadata {
		directories[directory] = watchDirectoryContents
	}
	return comparisonObservation{
		state:       comparisonState{gitDir: gitDir, head: head, headRef: headRef, baseTip: base.tip, staged: sha256.Sum256(index)},
		directories: directories,
	}, nil
}

func watchDiscoveryDirectories(workspace, worktree string) (map[string]watchDirectoryKind, error) {
	directories := make(map[string]watchDirectoryKind)
	// Git discovers the nearest worktree from the selected directory. Its .git
	// entry can be created independently of, or point outside, the metadata store.
	for directory := workspace; ; directory = filepath.Dir(directory) {
		directories[directory] = watchGitMarker
		if directory == worktree {
			break
		}
		metadata := filepath.Join(directory, MetadataDirectory)
		info, err := os.Lstat(metadata)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("inspect pending git directory %q: %w", metadata, err)
		}
		if err == nil && info.IsDir() {
			// Git can create .git before the contents establish a repository.
			directories[metadata] = watchDirectoryContents
		}
		if filepath.Dir(directory) == directory {
			break
		}
	}
	return directories, nil
}

func (w Workspace) referenceWatchDirectories(ctx context.Context, root, gitDir, commonDir string, refs []string) ([]string, error) {
	storage, err := w.runAllowingExitCode(ctx, root, 1, "config", "--local", "--get", "extensions.refStorage")
	if err != nil {
		return nil, err
	}
	var paths []string
	switch format := strings.TrimSpace(string(storage)); format {
	case "", "files":
		paths, err = w.looseReferenceDirectories(ctx, root, refs)
		if err != nil {
			return nil, err
		}
	case "reftable":
		paths = []string{
			filepath.Join(gitDir, "reftable"),
			filepath.Join(commonDir, "reftable"),
		}
	default:
		return nil, fmt.Errorf("git: unsupported reference storage %q", format)
	}
	directories := []string{gitDir, commonDir}
	for _, path := range paths {
		directory, err := fileobservation.NearestExistingDirectory(path)
		if err != nil {
			return nil, err
		}
		directories = append(directories, directory)
	}
	return directories, nil
}

func (w Workspace) looseReferenceDirectories(ctx context.Context, root string, refs []string) ([]string, error) {
	var paths []string
	observed := make(map[string]bool)
	for _, ref := range refs {
		for ref != "" && !observed[ref] {
			observed[ref] = true
			location, err := w.run(ctx, root, "rev-parse", "--path-format=absolute", "--git-path", ref)
			if err != nil {
				return nil, err
			}
			paths = append(paths, filepath.Dir(strings.TrimSuffix(string(location), "\n")))

			// A link can retarget while both leaf refs remain unchanged.
			target, err := w.runAllowingExitCode(ctx, root, 1, "symbolic-ref", "--quiet", "--no-recurse", ref)
			if err != nil {
				return nil, err
			}
			ref = strings.TrimSuffix(string(target), "\n")
		}
	}
	return paths, nil
}

func (g *gitWatch) Close() error {
	g.closeOnce.Do(func() {
		g.stop()
		close(g.done)
		<-g.exited
		if err := g.fsw.Close(); err != nil {
			g.closeErr = fmt.Errorf("close git watcher: %w", err)
		}
	})
	return g.closeErr
}

func closeFailedWatch(watcher *fsnotify.Watcher, cause error) error {
	if err := watcher.Close(); err != nil {
		return errors.Join(cause, fmt.Errorf("close failed git watcher: %w", err))
	}
	return cause
}

type nopWatch struct{}

func (nopWatch) Close() error { return nil }

func (g *gitWatch) fail(err error) {
	if g.lifetime.Err() == nil {
		g.report(err)
	}
}
