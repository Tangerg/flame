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
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/repository"
	"github.com/fsnotify/fsnotify"
	"golang.org/x/sync/errgroup"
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
	fsw, err := fileobservation.NewPathWatcher()
	if err != nil {
		stop()
		return nil, err
	}
	w := &gitWatch{
		backend: g,
		fsw:     fsw, notify: notify, report: report, workspaces: workspaces, lifetime: lifetime, stop: stop,
		done: make(chan struct{}), exited: make(chan struct{}),
	}
	if _, err := w.reconcileInputs(); err != nil {
		stop()
		return nil, closeFailedWatch(fsw, err)
	}
	go w.run()
	return w, nil
}

type watchedWorkspace struct {
	root     string
	observed comparisonObservation
	pending  bool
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

type gitWatch struct {
	backend    Workspace
	fsw        fileobservation.PathWatcher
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
			if g.invalidate(event) {
				debounce.arm()
			}
		case err, ok := <-g.fsw.Errors:
			if !ok {
				g.fail(errors.New("git observation channel closed"))
				return
			}
			slog.ErrorContext(g.lifetime, "workspace: git watcher notification failed", telemetry.Error(err))
			// An overflow can lose the event that would have armed a resync.
			for i := range g.workspaces {
				g.workspaces[i].pending = true
			}
			debounce.arm()
		case <-debounce.due:
			debounce.due = nil
			if !g.readState(debounce) {
				return
			}
		}
	}
}

func (g *gitWatch) invalidate(event fsnotify.Event) bool {
	var affected bool
	for i := range g.workspaces {
		workspace := &g.workspaces[i]
		if workspace.observed.inputs.changed(event) {
			workspace.pending = true
			affected = true
		}
	}
	return affected
}

func (g *gitWatch) readState(debounce *gitWatchDebouncer) bool {
	changed, err := g.refreshWorkspaces()
	added, registrationErr := g.reconcileInputs()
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
			// Newly registered inputs could have changed during the preceding scan.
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
	due      <-chan time.Time
	failures int
}

func newGitWatchDebouncer() *gitWatchDebouncer {
	timer := time.NewTimer(gitWatchDebounce)
	timer.Stop()
	return &gitWatchDebouncer{timer: timer}
}

func (d *gitWatchDebouncer) arm() {
	if d.due == nil {
		d.timer.Reset(gitWatchDebounce)
		d.due = d.timer.C
	}
}

func (d *gitWatchDebouncer) retry() bool {
	d.failures++
	if d.failures >= gitWatchMaxFailures {
		return false
	}
	d.timer.Reset(gitWatchDebounce << d.failures)
	d.due = d.timer.C
	return true
}

func (g *gitWatch) reconcileInputs() (bool, error) {
	paths := make(map[string]struct{})
	for _, workspace := range g.workspaces {
		for path := range workspace.observed.inputs {
			paths[path] = struct{}{}
		}
	}
	added, err := g.fsw.Replace(paths)
	for i := range g.workspaces {
		for _, path := range added {
			if g.workspaces[i].observed.inputs[path] != 0 {
				g.workspaces[i].pending = true
				break
			}
		}
	}
	return len(added) > 0, err
}

// Comparing staged entries keeps a diff read that rewrites .git/index from
// waking its own watcher.
func (g *gitWatch) refreshWorkspaces() ([]string, error) {
	var changed []string
	var failures []error
	for index := range g.workspaces {
		workspace := &g.workspaces[index]
		if !workspace.pending {
			continue
		}
		next, err := g.backend.observeComparison(g.lifetime, workspace.root)
		if err != nil {
			failures = append(failures, fmt.Errorf("read git state for %q: %w", workspace.root, err))
			continue
		}
		if next.state != workspace.observed.state {
			changed = append(changed, workspace.root)
		}
		workspace.observed = next
		workspace.pending = false
	}
	return changed, errors.Join(failures...)
}

type comparisonState struct {
	gitDir, head, headRef, baseTip string
	upstreamBranch, upstreamURL    string
	staged                         [sha256.Size]byte
}

type comparisonObservation struct {
	state  comparisonState
	inputs watchInputs
}

type watchInputs map[string]watchInputKind

type watchInputKind uint8

const (
	watchGitMarker watchInputKind = iota + 1
	watchDirectoryContents
	watchFile
)

func (inputs watchInputs) changed(event fsnotify.Event) bool {
	switch inputs[event.Name] {
	case watchGitMarker:
		if event.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
			return true
		}
		// A directory hint can be for an unrelated sibling of .git.
		locator := filepath.Join(event.Name, repository.MetadataDirectory)
		_, err := os.Lstat(locator)
		if err == nil {
			return inputs[locator] == 0
		}
		return !errors.Is(err, os.ErrNotExist) || inputs[locator] != 0
	case watchDirectoryContents, watchFile:
		return true
	}
	parent := inputs[filepath.Dir(event.Name)]
	return parent == watchDirectoryContents || parent == watchGitMarker && filepath.Base(event.Name) == repository.MetadataDirectory
}

func (w Workspace) observeComparison(lifetime context.Context, root string) (comparisonObservation, error) {
	ctx, cancel := context.WithTimeout(lifetime, gitObservationTimeout)
	defer cancel()
	checkout, err := w.Checkout(ctx, root)
	if err != nil {
		return comparisonObservation{}, err
	}
	if checkout == nil {
		inputs, err := discoveryInputs(root, "")
		return comparisonObservation{inputs: inputs}, err
	}
	inputs, err := discoveryInputs(root, checkout.Root)
	if err != nil {
		return comparisonObservation{}, err
	}
	var upstream Upstream
	var base defaultBranchSource
	var index []byte
	var references []string
	var reads errgroup.Group
	reads.Go(func() (err error) {
		upstream, err = w.Upstream(ctx, checkout.Root, checkout.Reference, checkout.Head)
		return err
	})
	reads.Go(func() (err error) {
		index, err = w.run(ctx, root, "ls-files", "--stage", "-z")
		return err
	})
	reads.Go(func() (err error) {
		base, err = w.defaultBranch(ctx, root)
		if err != nil {
			return err
		}
		references, err = w.referencePaths(ctx, root, checkout.Refs, append(base.referenceRoots, "HEAD"))
		return err
	})
	if err := reads.Wait(); err != nil {
		return comparisonObservation{}, err
	}
	for _, path := range references {
		if _, err := inputs.addPath(path, watchDirectoryContents); err != nil {
			return comparisonObservation{}, err
		}
	}
	return comparisonObservation{
		state: comparisonState{
			gitDir: checkout.Refs.GitDir, head: checkout.Head, headRef: checkout.Reference, baseTip: base.tip, staged: sha256.Sum256(index),
			upstreamBranch: upstream.Branch, upstreamURL: upstream.URL,
		},
		inputs: inputs,
	}, nil
}

func discoveryInputs(workspace, worktree string) (watchInputs, error) {
	inputs := make(watchInputs)
	// Git discovers the nearest .git entry, which may name an external store.
	// Subscribe to its parent for creation and to the entry itself for in-place edits.
	for directory := workspace; ; directory = filepath.Dir(directory) {
		locator := filepath.Join(directory, repository.MetadataDirectory)
		isDirectory, err := inputs.addPath(locator, watchGitMarker)
		if err != nil {
			return nil, err
		}
		if isDirectory && directory != worktree {
			// git init can publish the directory before HEAD names a valid repository.
			if _, err := inputs.addPath(filepath.Join(locator, "HEAD"), watchDirectoryContents); err != nil {
				return nil, err
			}
		}
		if directory == worktree || directory == filepath.Dir(directory) {
			return inputs, nil
		}
	}
}

func (inputs watchInputs) addPath(path string, parentKind watchInputKind) (isDirectory bool, err error) {
	target, linkParents, err := filesystem.CanonicalPathWithLinkParents(path)
	if err != nil {
		return false, err
	}
	for _, parent := range linkParents {
		inputs[parent] = watchDirectoryContents
	}
	directory := filepath.Dir(target)
	parent, err := fileobservation.NearestExistingDirectory(directory)
	if err != nil {
		return false, err
	}
	if len(linkParents) > 0 || parent != directory {
		parentKind = watchDirectoryContents
	}
	if inputs[parent] != watchDirectoryContents {
		inputs[parent] = parentKind
	}
	info, err := os.Stat(target)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("inspect git watch input %q: %w", path, err)
	}
	if info.IsDir() {
		inputs[target] = watchDirectoryContents
		return true, nil
	}
	inputs[target] = watchFile
	return false, nil
}

// referencePaths are the files that decide what these references name.
func (w Workspace) referencePaths(ctx context.Context, root string, repository process.WorktreeRefs, refs []string) ([]string, error) {
	storage, err := w.runAllowingExitCode(ctx, root, 1, "config", "--local", "--get", "extensions.refStorage")
	if err != nil {
		return nil, err
	}
	paths := []string{
		filepath.Join(repository.GitDir, "HEAD"), filepath.Join(repository.GitDir, "index"), filepath.Join(repository.GitDir, "commondir"),
		filepath.Join(repository.GitDir, "config.worktree"), filepath.Join(repository.CommonDir, "config"), filepath.Join(repository.CommonDir, "packed-refs"),
	}
	switch format := strings.TrimSpace(string(storage)); format {
	case "", "files":
		loose, err := w.looseReferencePaths(ctx, root, refs)
		return append(paths, loose...), err
	case "reftable":
		return append(paths, filepath.Join(repository.GitDir, "reftable", "tables.list"), filepath.Join(repository.CommonDir, "reftable", "tables.list")), nil
	default:
		return nil, fmt.Errorf("git: unsupported reference storage %q", format)
	}
}

func (w Workspace) looseReferencePaths(ctx context.Context, root string, refs []string) ([]string, error) {
	args := []string{"rev-parse", "--path-format=absolute"}
	observed := make(map[string]bool)
	// A link can retarget while both leaf refs remain unchanged.
	for len(refs) > 0 {
		var links []string
		for _, ref := range refs {
			if ref != "" && !observed[ref] {
				observed[ref] = true
				links = append(links, ref)
				args = append(args, "--git-path", ref)
			}
		}
		targets := make([]string, len(links))
		var reads errgroup.Group
		for i, ref := range links {
			reads.Go(func() error {
				target, err := w.runAllowingExitCode(ctx, root, 1, "symbolic-ref", "--quiet", "--no-recurse", ref)
				targets[i] = strings.TrimSuffix(string(target), "\n")
				return err
			})
		}
		if err := reads.Wait(); err != nil {
			return nil, err
		}
		refs = targets
	}
	locations, err := w.run(ctx, root, args...)
	if err != nil {
		return nil, err
	}
	return process.Lines(locations, len(observed))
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

func closeFailedWatch(watcher fileobservation.PathWatcher, cause error) error {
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
