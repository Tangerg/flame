package workspace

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

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/fsnotify/fsnotify"
)

type GitWatcher struct {
	backend  git.Workspace
	lifetime context.Context
}

func newGitWatcher(lifetime context.Context, backend git.Workspace) GitWatcher {
	return GitWatcher{backend: backend, lifetime: lifetime}
}

const gitWatchDebounce = 200 * time.Millisecond

const gitObservationTimeout = 10 * time.Second

func (g GitWatcher) Watch(roots []string, notify func([]string), report func(error)) (io.Closer, error) {
	if g.lifetime == nil || notify == nil || report == nil {
		return nil, errors.New("workspace: Git watcher lifetime, notifier and reporter are required")
	}
	if g.backend.Command.Path() == "" {
		return nopWatch{}, nil
	}
	lifetime, stop := context.WithCancel(g.lifetime)
	repositories, err := g.watchedRepositories(lifetime, roots)
	if err != nil {
		stop()
		return nil, vcsError(err)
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
		backend: g.backend,
		fsw:     fsw, notify: notify, report: report, repositories: repositories, lifetime: lifetime, stop: stop,
		done: make(chan struct{}), exited: make(chan struct{}),
	}
	if err := w.reconcileDirectories(); err != nil {
		stop()
		return nil, closeFailedWatch(fsw, err)
	}
	go w.run()
	return w, nil
}

type watchedRepository struct {
	root        string
	gitDir      string
	commonDir   string
	fingerprint [sha256.Size]byte
}

func (g GitWatcher) watchedRepositories(lifetime context.Context, roots []string) ([]watchedRepository, error) {
	type repositoryWatchKey struct {
		workspace string
		gitDir    string
	}
	seen := make(map[repositoryWatchKey]struct{}, len(roots))
	repositories := make([]watchedRepository, 0, len(roots))
	for _, root := range roots {
		gitDir, commonDir, ok, err := g.gitDirectoriesOf(lifetime, root)
		if err != nil {
			return nil, fmt.Errorf("discover git watch directories for %q: %w", root, err)
		}
		if !ok {
			continue
		}
		// Multiple WorkspaceRefs may point at different subtrees of the same
		// repository. Their fingerprints are intentionally separate because Git
		// pathspecs scope staged entries to each resource root.
		identity := repositoryWatchKey{workspace: filepath.Clean(root), gitDir: gitDir}
		if _, duplicate := seen[identity]; duplicate {
			continue
		}
		seen[identity] = struct{}{}
		fingerprint, err := semanticGitFingerprint(lifetime, g.backend, root)
		if err != nil {
			return nil, fmt.Errorf("read initial git state for %q: %w", root, err)
		}
		repositories = append(repositories, watchedRepository{
			root: root, gitDir: gitDir, commonDir: commonDir,
			fingerprint: fingerprint,
		})
	}
	return repositories, nil
}

func (g GitWatcher) gitDirectoriesOf(lifetime context.Context, root string) (gitDir, commonDir string, found bool, err error) {
	ctx, cancel := context.WithTimeout(lifetime, gitObservationTimeout)
	defer cancel()
	found, err = g.backend.IsRepo(ctx, root)
	if err != nil || !found {
		return "", "", false, err
	}
	gitDirOutput, err := gitObservation(ctx, g.backend, root, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", "", false, err
	}
	gitDir = strings.TrimRight(string(gitDirOutput), "\r\n")
	commonDirOutput, err := gitObservation(ctx, g.backend, root, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", "", false, err
	}
	commonDir = strings.TrimRight(string(commonDirOutput), "\r\n")
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(root, commonDir)
	}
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

func addGitWatch(watcher *fsnotify.Watcher, added map[string]struct{}, directory string) error {
	if _, exists := added[directory]; exists {
		return nil
	}
	if err := watcher.Add(directory); err != nil {
		return fmt.Errorf("watch git directory %q: %w", directory, err)
	}
	added[directory] = struct{}{}
	return nil
}

type gitWatch struct {
	backend      git.Workspace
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
	err = errors.Join(err, g.reconcileDirectories())
	if err != nil && g.lifetime.Err() == nil {
		slog.ErrorContext(g.lifetime, "workspace: read watched git state failed", telemetry.Error(err))
		if !debounce.retry() {
			g.fail(fmt.Errorf("git observation failed after retries: %w", err))
			return false
		}
	} else {
		debounce.failures = 0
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

func (g *gitWatch) reconcileDirectories() error {
	registered := make(map[string]struct{})
	for _, directory := range g.fsw.WatchList() {
		registered[directory] = struct{}{}
	}
	for _, repository := range g.repositories {
		for _, directory := range []string{repository.gitDir, repository.commonDir} {
			if err := addGitWatch(g.fsw, registered, directory); err != nil {
				return err
			}
		}
		// A fresh repository has no branch directory until its first commit.
		heads := filepath.Join(repository.commonDir, "refs", "heads")
		if err := addGitWatch(g.fsw, registered, heads); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// diff may replace .git/index without any semantic change; publishing that would
// let a diff refetch wake its own watcher forever, so only HEAD and staged entries
// are compared.
func (g *gitWatch) semanticStateChanged() ([]string, error) {
	var changed []string
	var failures []error
	for index := range g.repositories {
		repository := &g.repositories[index]
		next, err := semanticGitFingerprint(g.lifetime, g.backend, repository.root)
		if err != nil {
			failures = append(failures, fmt.Errorf("read git state for %q: %w", repository.root, err))
			continue
		}
		if next != repository.fingerprint {
			changed = append(changed, repository.root)
		}
		repository.fingerprint = next
	}
	return changed, errors.Join(failures...)
}

func semanticGitFingerprint(lifetime context.Context, backend git.Workspace, root string) ([sha256.Size]byte, error) {
	head, err := gitObservation(lifetime, backend, root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		// An unborn repository has no commit yet. Its symbolic ref still matters:
		// changing the branch name is a semantic move even before the first commit.
		head, err = gitObservation(lifetime, backend, root, "symbolic-ref", "--quiet", "HEAD")
		if err != nil {
			return [sha256.Size]byte{}, err
		}
	}
	index, err := gitObservation(lifetime, backend, root, "ls-files", "--stage", "-z")
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	state := make([]byte, 0, len(head)+len(index)+2)
	state = append(state, head...)
	state = append(state, 0)
	state = append(state, index...)
	return sha256.Sum256(state), nil
}

func gitObservation(lifetime context.Context, backend git.Workspace, root string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(lifetime, gitObservationTimeout)
	defer cancel()
	result, err := backend.Command.At(ctx, root, args...)
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("git %s: exit code %d: %s", strings.Join(args, " "), result.ExitCode, strings.TrimSpace(result.Stderr))
	}
	return result.Stdout, nil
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
