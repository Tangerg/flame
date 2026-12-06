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
	"slices"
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
	repositories, err := g.watchedRepositories(lifetime, roots)
	if err != nil {
		stop()
		return nil, err
	}
	if len(repositories) == 0 {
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
		fsw:     fsw, notify: notify, report: report, repositories: repositories, lifetime: lifetime, stop: stop,
		done: make(chan struct{}), exited: make(chan struct{}),
	}
	if _, err := w.reconcileDirectories(); err != nil {
		stop()
		return nil, closeFailedWatch(fsw, err)
	}
	go w.run()
	return w, nil
}

type watchedRepository struct {
	root      string
	gitDir    string
	commonDir string
	observed  comparisonObservation
}

func (g Workspace) watchedRepositories(lifetime context.Context, roots []string) ([]watchedRepository, error) {
	seen := make(map[string]struct{}, len(roots))
	repositories := make([]watchedRepository, 0, len(roots))
	for _, root := range roots {
		root = filepath.Clean(root)
		if _, duplicate := seen[root]; duplicate {
			continue
		}
		seen[root] = struct{}{}
		gitDir, commonDir, ok, err := g.gitDirectoriesOf(lifetime, root)
		if err != nil {
			return nil, fmt.Errorf("discover git watch directories for %q: %w", root, err)
		}
		if !ok {
			continue
		}
		repository := watchedRepository{root: root, gitDir: gitDir, commonDir: commonDir}
		repository.observed, err = g.observeComparison(lifetime, repository)
		if err != nil {
			return nil, fmt.Errorf("read initial git state for %q: %w", root, err)
		}
		repositories = append(repositories, repository)
	}
	return repositories, nil
}

func (g Workspace) gitDirectoriesOf(lifetime context.Context, root string) (gitDir, commonDir string, found bool, err error) {
	ctx, cancel := context.WithTimeout(lifetime, gitObservationTimeout)
	defer cancel()
	found, err = g.IsRepo(ctx, root)
	if err != nil || !found {
		return "", "", false, err
	}
	gitDirOutput, err := g.run(ctx, root, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", "", false, err
	}
	gitDir = strings.TrimSuffix(string(gitDirOutput), "\n")
	commonDirOutput, err := g.run(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", false, err
	}
	commonDir = strings.TrimSuffix(string(commonDirOutput), "\n")
	gitDir, err = filesystem.ResolvePath("", gitDir)
	if err != nil {
		return "", "", false, fmt.Errorf("resolve git directory: %w", err)
	}
	commonDir, err = filesystem.ResolvePath("", commonDir)
	if err != nil {
		return "", "", false, fmt.Errorf("resolve common git directory: %w", err)
	}
	for _, directory := range []string{gitDir, commonDir} {
		info, err := os.Stat(directory)
		if err != nil {
			return "", "", false, fmt.Errorf("stat git directory: %w", err)
		}
		if !info.IsDir() {
			return "", "", false, fmt.Errorf("git directory %q is not a directory", directory)
		}
	}
	return gitDir, commonDir, true, nil
}

type gitWatch struct {
	backend      Workspace
	fsw          *fsnotify.Watcher
	notify       func([]string)
	report       func(error)
	repositories []watchedRepository
	lifetime     context.Context
	stop         context.CancelFunc
	done         chan struct{}
	exited       chan struct{}
	closeOnce    sync.Once
	closeErr     error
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
	for {
		select {
		case <-g.done:
			return
		case _, ok := <-g.fsw.Events:
			if !ok {
				g.fail(errors.New("git observation channel closed"))
				return
			}
			debounce.arm()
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

func (g *gitWatch) readState(debounce *gitWatchDebouncer) bool {
	changed, err := g.semanticStateChanged()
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
	for _, repository := range g.repositories {
		for directory := range repository.observed.directories {
			directories[directory] = struct{}{}
		}
	}
	return fileobservation.ReplacePaths(g.fsw, directories)
}

// diff may replace .git/index without any semantic change; publishing that would
// let a diff refetch wake its own watcher forever, so only HEAD and staged entries
// are compared.
func (g *gitWatch) semanticStateChanged() ([]string, error) {
	var changed []string
	var failures []error
	for index := range g.repositories {
		repository := &g.repositories[index]
		next, err := g.backend.observeComparison(g.lifetime, *repository)
		if err != nil {
			failures = append(failures, fmt.Errorf("read git state for %q: %w", repository.root, err))
			continue
		}
		if next.state != repository.observed.state {
			changed = append(changed, repository.root)
		}
		repository.observed = next
	}
	return changed, errors.Join(failures...)
}

type comparisonState struct {
	head, headRef, baseTip string
	staged                 [sha256.Size]byte
}

type comparisonObservation struct {
	state       comparisonState
	directories map[string]struct{}
}

func (w Workspace) observeComparison(lifetime context.Context, repository watchedRepository) (comparisonObservation, error) {
	ctx, cancel := context.WithTimeout(lifetime, gitObservationTimeout)
	defer cancel()
	root := repository.root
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

	directories, err := w.referenceWatchDirectories(ctx, repository, append(base.references, remoteDefaultRef, headRef))
	if err != nil {
		return comparisonObservation{}, err
	}
	return comparisonObservation{
		state:       comparisonState{head: head, headRef: headRef, baseTip: base.tip, staged: sha256.Sum256(index)},
		directories: directories,
	}, nil
}

func (w Workspace) referenceWatchDirectories(ctx context.Context, repository watchedRepository, refs []string) (map[string]struct{}, error) {
	storage, err := w.runAllowingExitCode(ctx, repository.root, 1, "config", "--local", "--get", "extensions.refStorage")
	if err != nil {
		return nil, err
	}
	var paths []string
	switch format := strings.TrimSpace(string(storage)); format {
	case "", "files":
		slices.Sort(refs)
		for _, ref := range slices.Compact(refs) {
			if ref == "" {
				continue
			}
			out, err := w.run(ctx, repository.root, "rev-parse", "--path-format=absolute", "--git-path", ref)
			if err != nil {
				return nil, err
			}
			paths = append(paths, filepath.Dir(strings.TrimSuffix(string(out), "\n")))
		}
	case "reftable":
		paths = []string{
			filepath.Join(repository.gitDir, "reftable"),
			filepath.Join(repository.commonDir, "reftable"),
		}
	default:
		return nil, fmt.Errorf("git: unsupported reference storage %q", format)
	}
	directories := map[string]struct{}{repository.gitDir: {}, repository.commonDir: {}}
	for _, path := range paths {
		directory, err := fileobservation.NearestExistingDirectory(path)
		if err != nil {
			return nil, err
		}
		directories[directory] = struct{}{}
	}
	return directories, nil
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
