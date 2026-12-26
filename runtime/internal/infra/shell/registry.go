package shell

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/environment"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/procgroup"
	"github.com/Tangerg/flame/sdk/go/sandbox"
)

const (
	maxOutputPageBytes     = 256 << 10
	maxShellOutputBytes    = 8 << 20
	maxRetainedOutputBytes = 64 << 20
	maxRetainedShells      = 256
	processWaitDelay       = time.Second
)

type Registry struct {
	lifecycle     sync.Mutex
	mu            sync.Mutex
	epoch         string
	nextID        uint64
	shells        map[string]*Shell
	closed        bool
	closeOnce     sync.Once
	closeErr      error
	retainedBytes atomic.Int64
	program       string
	environment   []string
	confiner      *sandbox.Confiner
	unconfinable  error
	alwaysJail    bool
	changed       func(string)
}

type Config struct {
	// Program runs the commands. Without one, no command starts.
	Program string
	// Environment is what a command sees that is not confined.
	Environment []string
	// Confiner confines a command, or Unconfinable says why nothing can.
	Confiner     *sandbox.Confiner
	Unconfinable error
	AlwaysJail   bool
	// Changed learns the Session whose retained commands changed.
	Changed func(sessionID string)
}

var (
	errShellsClosed           = errors.New("shell: registry closed")
	errShellIdentityExhausted = errors.New("shell: identity sequence exhausted")
	errShellCapacity          = errors.New("shell: capacity reached; release completed output or stop owned shells")
	errShellUnavailable       = errors.New("shell: no provider is selected")
)

func NewRegistry(config Config) (*Registry, error) {
	if config.Program != "" {
		if !filepath.IsAbs(config.Program) {
			return nil, errors.New("shell: provider must be an absolute executable path")
		}
		if _, err := exec.LookPath(config.Program); err != nil {
			return nil, fmt.Errorf("shell: locate provider: %w", err)
		}
	}
	if (config.Confiner == nil) == (config.Unconfinable == nil) {
		return nil, errors.New("shell: a confiner or the reason it is unavailable is required")
	}
	if config.Program != "" && config.AlwaysJail && config.Confiner == nil {
		return nil, fmt.Errorf("shell: confine every command: %w", config.Unconfinable)
	}
	return &Registry{
		epoch:        rand.Text(),
		shells:       make(map[string]*Shell),
		program:      config.Program,
		environment:  config.Environment,
		confiner:     config.Confiner,
		unconfinable: config.Unconfinable,
		alwaysJail:   config.AlwaysJail,
		changed:      config.Changed,
	}, nil
}

func (s *Registry) command(cwd, command string, isolated bool) (name string, args, env []string, err error) {
	if s.program == "" {
		return "", nil, nil, errShellUnavailable
	}
	if !s.alwaysJail && !isolated {
		return s.program, []string{"-c", command}, environment.With(s.environment, "PWD="+cwd), nil
	}
	if s.confiner == nil {
		return "", nil, nil, fmt.Errorf("shell: confine isolated command: %w", s.unconfinable)
	}
	confined, err := s.confiner.Confine(cwd, s.program, []string{"-c", command})
	if err != nil {
		return "", nil, nil, err
	}
	return confined.Name, confined.Args, confined.Env, nil
}

type Shell struct {
	id          string
	retained    bool // guarded by the registry; only retained handles are externally addressable
	cancel      context.CancelFunc
	process     *shellProcessOwner
	started     time.Time
	origin      session.ShellOrigin
	cwd         string
	command     string
	done        chan struct{}
	outputReady chan struct{}

	mu          sync.Mutex
	log         *os.File
	logPath     string
	logBytes    int64
	spoolBytes  *atomic.Int64
	logReleased bool
	stopping    bool
	outputErr   error
	exit        session.ShellExit
	cleanup     error
}

const noExitStatus = -1

func (s *Registry) admitShellLocked(ctx context.Context, sh *Shell) error {
	if s.closed {
		return errShellsClosed
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	if s.nextID == math.MaxUint64 {
		return errShellIdentityExhausted
	}
	if len(s.shells) >= maxRetainedShells {
		return errShellCapacity
	}
	log, logPath, err := openShellLog()
	if err != nil {
		return fmt.Errorf("shell: open output spool: %w", err)
	}
	sh.log, sh.logPath, sh.spoolBytes = log, logPath, &s.retainedBytes
	s.nextID++
	sh.id = "bg_" + s.epoch + "_" + strconv.FormatUint(s.nextID, 10)
	return nil
}

// A leader that exited while a descendant held a copied pipe keeps its real
// status; process-group cleanup owns the descendant.
func exitStatus(cmd *exec.Cmd, err error) (string, int) {
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil {
		code := cmd.ProcessState.ExitCode()
		return "exit " + strconv.Itoa(code), code
	}
	if err == nil {
		return "exit 0", 0
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return "exit " + strconv.Itoa(exitErr.ExitCode()), exitErr.ExitCode()
	}
	return err.Error(), noExitStatus
}

func (s *Registry) Launch(ctx context.Context, origin session.ShellOrigin, cwd, command string, timeout time.Duration, isolated bool) (*Shell, error) {
	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	if timeout < 0 {
		return nil, errors.New("shell: negative execution timeout")
	}
	treeIdentity := ""
	if cwd != "" {
		resolved, resolveErr := filesystem.ResolvePath("", cwd)
		if resolveErr != nil {
			return nil, fmt.Errorf("shell: resolve working tree %q: %w", cwd, resolveErr)
		}
		treeIdentity = resolved
	}
	name, args, env, err := s.command(cwd, command, isolated)
	if err != nil {
		return nil, err
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	sh := &Shell{
		origin: origin, cwd: treeIdentity, command: command,
		done: make(chan struct{}),
	}
	if err := s.admitShellLocked(ctx, sh); err != nil {
		return nil, err
	}
	// A retained process can outlive its Run. Keep its timeout and stop
	// function independent of the caller's event publishers and credentials.
	base := context.Background()
	var (
		runCtx context.Context
		cancel context.CancelFunc
	)
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(base, timeout)
	} else {
		runCtx, cancel = context.WithCancel(base)
	}
	cmd := exec.CommandContext(runCtx, name, args...)
	cmd.Dir = cwd
	cmd.Env = env
	// On kill/timeout, force-close the pipes shortly after so the Wait goroutine
	// (and thus Done) returns promptly even when a child the shell spawned still
	// holds them — otherwise Wait blocks until that child exits.
	cmd.WaitDelay = processWaitDelay
	process := newShellProcessOwner(cmd)
	sh.cancel, sh.process, sh.started = cancel, process, time.Now()
	cmd.Stdout = sh
	cmd.Stderr = sh

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, errors.Join(fmt.Errorf("shell: start command: %w", err), sh.releaseLog())
	}
	s.shells[sh.id] = sh
	go func() {
		err := cmd.Wait()
		killed := runCtx.Err() != nil
		cancel()
		cleanupErr := process.stop()
		info, code := exitStatus(cmd, err)
		// Serialize exit with retention so a finished foreground command
		// cannot publish a second change just as Collect exposes its log.
		s.mu.Lock()
		var signal string
		if cmd.ProcessState != nil {
			if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				signal = status.Signal().String()
			}
		}
		sh.finish(info, code, signal, killed, cleanupErr)
		retained := sh.retained && s.shells[sh.id] == sh
		s.mu.Unlock()
		if retained {
			s.notify(sh.origin.SessionID)
		}
	}()
	return sh, nil
}

func (s *Registry) notify(sessionID string) {
	if s.changed != nil {
		s.changed(sessionID)
	}
}

func (s *Registry) Retain(sh *Shell) (session.ShellOutput, error) {
	return s.collect(sh, true)
}

// Collect observes the foreground result before the registry can expose its log
// to another caller. Only output still needed after this read, and a command
// that cannot be released yet, gets a handle.
func (s *Registry) Collect(sh *Shell) (session.ShellOutput, error) {
	return s.collect(sh, false)
}

func (s *Registry) collect(sh *Shell, keep bool) (session.ShellOutput, error) {
	s.mu.Lock()
	if s.shells[sh.id] != sh {
		s.mu.Unlock()
		return session.ShellOutput{}, session.ErrShellNotFound
	}
	output, err := sh.ReadOutput(0)
	if err == nil && !keep && output.Exit != nil && !output.HasMore && sh.release() == nil {
		delete(s.shells, sh.id)
		s.mu.Unlock()
		output.ShellID = ""
		return output, nil
	}
	sh.retained = true
	s.mu.Unlock()
	s.notify(sh.origin.SessionID)
	return output, err
}

func (s *Registry) Retained(sessionID, id string) (*Shell, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.retainedLocked(sessionID, id)
}

func (s *Registry) retainedLocked(sessionID, id string) (*Shell, error) {
	sh := s.shells[id]
	if sh == nil || !sh.retained || sh.origin.SessionID != sessionID {
		return nil, fmt.Errorf("%w: %q", session.ErrShellNotFound, id)
	}
	return sh, nil
}

func (s *Registry) RetainedForSession(sessionID string) []session.Shell {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []session.Shell
	for _, sh := range s.shells {
		if sh.retained && sh.origin.SessionID == sessionID {
			out = append(out, sh.snapshot())
		}
	}
	slices.SortFunc(out, func(a, b session.Shell) int { return strings.Compare(a.ID, b.ID) })
	return out
}

func (s *Shell) snapshot() session.Shell {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *Shell) snapshotLocked() session.Shell {
	exit := s.observedExit()
	version := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s:%d:%t:%t", s.id, s.logBytes, s.stopping, exit != nil)))
	return session.Shell{ShellOrigin: s.origin, ID: s.id, Version: version, Command: s.command, Next: s.logBytes, Stopping: s.stopping, Exit: exit}
}

func (s *Registry) Stop(sessionID, id string) (session.Shell, bool, error) {
	sh, err := s.Retained(sessionID, id)
	if err != nil {
		return session.Shell{}, false, err
	}
	requested, err := sh.RequestStop()
	if requested {
		s.notify(sessionID)
	}
	return sh.snapshot(), requested, err
}

func (s *Registry) Read(sessionID, id string, offset int64) (session.ShellOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sh, err := s.retainedLocked(sessionID, id)
	if err != nil {
		return session.ShellOutput{}, err
	}
	return sh.ReadOutput(offset)
}

func (s *Registry) ObserveOutput(sessionID, id string, offset int64) (session.Shell, session.ShellOutput, <-chan struct{}, error) {
	sh, err := s.Retained(sessionID, id)
	if err != nil {
		return session.Shell{}, session.ShellOutput{}, nil, err
	}
	// Arm the wakeup at the same boundary as the read. Otherwise a write
	// between reading the last page and waiting could be missed forever.
	sh.mu.Lock()
	defer sh.mu.Unlock()
	page, err := sh.readOutputLocked(offset)
	if err != nil {
		return session.Shell{}, session.ShellOutput{}, nil, err
	}
	if page.Exit != nil || page.HasMore {
		return sh.snapshotLocked(), page, nil, nil
	}
	return sh.snapshotLocked(), page, sh.outputChangedLocked(), nil
}

func (s *Registry) Release(sessionID, id, version string) error {
	s.mu.Lock()
	sh, err := s.retainedLocked(sessionID, id)
	if err == nil && sh.finished() && version != "" && sh.snapshot().Version != version {
		err = session.ErrShellChanged
	}
	if err == nil {
		err = sh.release()
	}
	if err != nil {
		s.mu.Unlock()
		return err
	}
	delete(s.shells, id)
	s.mu.Unlock()
	s.notify(sessionID)
	return nil
}

func (s *Registry) StopSession(sessionID string) error {
	return s.stopMatching("for Session "+strconv.Quote(sessionID), func(sh *Shell) (bool, error) {
		return sh.origin.SessionID == sessionID, nil
	})
}

// A destructive working-tree restore must not race a detached process that can
// rewrite the restored files.
func (s *Registry) StopWorkspace(root string) error {
	if root == "" {
		return errors.New("shell: workspace root is required")
	}
	physicalRoot, err := filesystem.ResolvePath("", root)
	if err != nil {
		return fmt.Errorf("shell: resolve workspace root %q: %w", root, err)
	}
	return s.stopMatching("for workspace "+strconv.Quote(root), func(sh *Shell) (bool, error) {
		if sh.cwd == "" {
			return false, nil
		}
		inside, err := filesystem.PathsOverlap(physicalRoot, sh.cwd)
		if err != nil {
			return false, fmt.Errorf("shell: compare workspace of %q: %w", sh.id, err)
		}
		return inside, nil
	})
}

func (s *Registry) stopMatching(action string, matches func(*Shell) (bool, error)) error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.mu.Lock()
	selected := make(map[string]*Shell)
	var errs []error
	for id, sh := range s.shells {
		match, err := matches(sh)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if match {
			selected[id] = sh
		}
	}
	s.mu.Unlock()
	stopped, stopErr := stopDetachedShells(selected, action)
	errs = append(errs, stopErr)
	changed := make(map[string]struct{})
	s.mu.Lock()
	for _, id := range stopped {
		if sh := s.shells[id]; sh != nil && sh.retained {
			changed[sh.origin.SessionID] = struct{}{}
		}
		delete(s.shells, id)
	}
	s.mu.Unlock()
	for sessionID := range changed {
		s.notify(sessionID)
	}
	return errors.Join(errs...)
}

func (s *Registry) Close() error {
	s.closeOnce.Do(func() {
		s.lifecycle.Lock()
		defer s.lifecycle.Unlock()
		s.mu.Lock()
		s.closed = true
		shells := maps.Clone(s.shells)
		s.mu.Unlock()
		stopped, err := stopDetachedShells(shells, "during shutdown")
		s.mu.Lock()
		for _, id := range stopped {
			delete(s.shells, id)
		}
		s.closeErr = err
		s.mu.Unlock()
	})
	return s.closeErr
}

func stopDetachedShells(shells map[string]*Shell, action string) ([]string, error) {
	ids := slices.Sorted(maps.Keys(shells))
	var errs []error
	stopped := make([]string, 0, len(ids))
	for _, id := range ids {
		sh := shells[id]
		if _, err := sh.RequestStop(); err != nil {
			errs = append(errs, fmt.Errorf("shell: stop %s: %w", action, err))
			continue
		}
		stopped = append(stopped, id)
	}
	released := make([]string, 0, len(stopped))
	for _, id := range stopped {
		sh := shells[id]
		<-sh.done
		if err := sh.release(); err != nil {
			errs = append(errs, fmt.Errorf("shell: release %q %s: %w", id, action, err))
			continue
		}
		released = append(released, id)
	}
	return released, errors.Join(errs...)
}

type shellProcessOwner struct {
	command *exec.Cmd
	once    sync.Once
	err     error
}

func newShellProcessOwner(command *exec.Cmd) *shellProcessOwner {
	procgroup.Prepare(command)
	owner := &shellProcessOwner{command: command}
	command.Cancel = owner.stop
	return owner
}

func (s *shellProcessOwner) stop() error {
	s.once.Do(func() {
		s.err = procgroup.Stop(s.command)
		if errors.Is(s.err, os.ErrProcessDone) {
			s.err = nil
		}
	})
	return s.err
}

func (s *Shell) finish(info string, code int, signal string, killed bool, cleanup error) {
	s.mu.Lock()
	ended := time.Now()
	s.exit = session.ShellExit{Info: info, Code: code, Signal: signal, Killed: killed, Duration: ended.Sub(s.started), EndedAt: ended.UTC()}
	if cleanup != nil {
		s.cleanup = fmt.Errorf("a process of the command may still be running: %w", cleanup)
	}
	close(s.done)
	s.signalOutputLocked()
	s.mu.Unlock()
}

func (s *Shell) Done() <-chan struct{} { return s.done }

func (s *Shell) RequestStop() (bool, error) {
	s.mu.Lock()
	if s.finished() {
		s.mu.Unlock()
		return false, nil
	}
	s.stopping = true
	s.mu.Unlock()
	s.cancel()
	if err := s.process.stop(); err != nil {
		return true, fmt.Errorf("the command could not be stopped: %w", err)
	}
	return true, nil
}

func (s *Shell) finished() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

func (s *Shell) observedExit() *session.ShellExit {
	if !s.finished() {
		return nil
	}
	return new(s.exit)
}

func (s *Shell) release() error {
	if !s.finished() {
		return session.ErrShellRunning
	}
	if s.cleanup != nil {
		return s.cleanup
	}
	return s.releaseLog()
}
