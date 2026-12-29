package shell

import (
	"context"
	"crypto/rand"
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
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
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
	epoch         string
	program       string
	environment   []string
	confiner      *sandbox.Confiner
	unconfinable  error
	alwaysJail    bool
	changed       func(string)
	retainedBytes atomic.Int64

	// lifecycle keeps commands from starting while others are being stopped. It is
	// taken before mu, which is free while a stopped command exits.
	lifecycle sync.Mutex
	closeOnce sync.Once
	closeErr  error

	mu     sync.Mutex
	nextID uint64
	shells map[string]*Shell
	closed bool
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

func (r *Registry) command(cwd, command string, isolated bool) (sandbox.Command, error) {
	if r.program == "" {
		return sandbox.Command{}, errShellUnavailable
	}
	args := []string{"-c", command}
	if !r.alwaysJail && !isolated {
		return sandbox.Command{Dir: cwd, Name: r.program, Args: args, Env: environment.With(r.environment, "PWD="+cwd)}, nil
	}
	if r.confiner == nil {
		return sandbox.Command{}, fmt.Errorf("shell: confine isolated command: %w", r.unconfinable)
	}
	return r.confiner.Prepare(cwd, r.program, args)
}

type Shell struct {
	id          string
	retained    bool // guarded by the registry; only retained handles are externally addressable
	cancel      context.CancelFunc
	process     *shellProcessOwner
	started     time.Time
	origin      session.ShellOrigin
	cwd         string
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

func (r *Registry) admitShellLocked(ctx context.Context, sh *Shell) error {
	if r.closed {
		return errShellsClosed
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	if r.nextID == math.MaxUint64 {
		return errShellIdentityExhausted
	}
	if len(r.shells) >= maxRetainedShells {
		return errShellCapacity
	}
	log, logPath, err := openShellLog()
	if err != nil {
		return fmt.Errorf("shell: open output spool: %w", err)
	}
	sh.log, sh.logPath, sh.spoolBytes = log, logPath, &r.retainedBytes
	r.nextID++
	sh.id = "bg_" + r.epoch + "_" + strconv.FormatUint(r.nextID, 10)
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

func (r *Registry) Launch(ctx context.Context, origin session.ShellOrigin, directory session.Workspace, command string, timeout time.Duration, isolated bool) (*Shell, error) {
	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	if timeout < 0 {
		return nil, errors.New("shell: negative execution timeout")
	}
	cwd := directory.Path()
	r.lifecycle.Lock()
	defer r.lifecycle.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := directoryid.Verify(directory); err != nil {
		return nil, fmt.Errorf("shell: working directory is unavailable: %w", err)
	}
	sh := &Shell{
		origin: origin, cwd: cwd,
		done: make(chan struct{}),
	}
	if err := r.admitShellLocked(ctx, sh); err != nil {
		return nil, err
	}
	spec, err := r.command(cwd, command, isolated)
	if err != nil {
		return nil, errors.Join(err, sh.releaseLog())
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
	cmd := exec.CommandContext(runCtx, spec.Name, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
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
		return nil, errors.Join(fmt.Errorf("shell: start command: %w", err), spec.Close(), sh.releaseLog())
	}
	r.shells[sh.id] = sh
	go func() {
		err := cmd.Wait()
		killed := runCtx.Err() != nil
		cancel()
		cleanupErr := process.stop()
		if cleanupErr != nil {
			cleanupErr = fmt.Errorf("a process of the command may still be running: %w", cleanupErr)
		}
		cleanupErr = errors.Join(cleanupErr, spec.Close())
		info, code := exitStatus(cmd, err)
		// Serialize exit with retention so a finished foreground command
		// cannot publish a second change just as Collect exposes its log.
		r.mu.Lock()
		var signal string
		if cmd.ProcessState != nil {
			if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				signal = status.Signal().String()
			}
		}
		sh.finish(info, code, signal, killed, cleanupErr)
		retained := sh.retained && r.shells[sh.id] == sh
		r.mu.Unlock()
		if retained {
			r.notify(sh.origin.SessionID)
		}
	}()
	return sh, nil
}

func (r *Registry) notify(sessionID string) {
	if r.changed != nil {
		r.changed(sessionID)
	}
}

func (r *Registry) Retain(sh *Shell) (session.ShellOutput, error) {
	return r.collect(sh, true)
}

// Collect observes the foreground result before the registry can expose its log
// to another caller. Only output still needed after this read, and a command
// that cannot be released yet, gets a handle.
func (r *Registry) Collect(sh *Shell) (session.ShellOutput, error) {
	return r.collect(sh, false)
}

func (r *Registry) collect(sh *Shell, keep bool) (session.ShellOutput, error) {
	r.mu.Lock()
	if r.shells[sh.id] != sh {
		r.mu.Unlock()
		return session.ShellOutput{}, session.ErrShellNotFound
	}
	output, err := sh.ReadOutput(0)
	if err == nil && !keep && output.Shell.Exit != nil && !output.HasMore() && sh.release("") == nil {
		delete(r.shells, sh.id)
		r.mu.Unlock()
		output.Shell.ID = ""
		return output, nil
	}
	sh.retained = true
	r.mu.Unlock()
	r.notify(sh.origin.SessionID)
	return output, err
}

func (r *Registry) Retained(sessionID, id string) (*Shell, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.retainedLocked(sessionID, id)
}

func (r *Registry) retainedLocked(sessionID, id string) (*Shell, error) {
	sh := r.shells[id]
	if sh == nil || !sh.retained || sh.origin.SessionID != sessionID {
		return nil, fmt.Errorf("%w: %q", session.ErrShellNotFound, id)
	}
	return sh, nil
}

func (r *Registry) RetainedForSession(sessionID string) []session.Shell {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []session.Shell
	for _, sh := range r.shells {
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
	return session.Shell{ShellOrigin: s.origin, ID: s.id, Next: s.logBytes, Stopping: s.stopping, Exit: s.observedExit()}
}

func (r *Registry) Stop(sessionID, id string) (session.Shell, bool, error) {
	sh, err := r.Retained(sessionID, id)
	if err != nil {
		return session.Shell{}, false, err
	}
	requested, err := sh.RequestStop()
	if requested {
		r.notify(sessionID)
	}
	return sh.snapshot(), requested, err
}

func (r *Registry) Read(sessionID, id string, offset int64) (session.ShellOutput, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sh, err := r.retainedLocked(sessionID, id)
	if err != nil {
		return session.ShellOutput{}, err
	}
	return sh.ReadOutput(offset)
}

func (r *Registry) ObserveOutput(sessionID, id string, offset int64) (session.ShellOutput, <-chan struct{}, error) {
	sh, err := r.Retained(sessionID, id)
	if err != nil {
		return session.ShellOutput{}, nil, err
	}
	// Arm the wakeup at the same boundary as the read. Otherwise a write
	// between reading the last page and waiting could be missed forever.
	sh.mu.Lock()
	defer sh.mu.Unlock()
	page, err := sh.readOutputLocked(offset)
	if err != nil || page.Shell.Exit != nil || page.HasMore() {
		return page, nil, err
	}
	return page, sh.outputChangedLocked(), nil
}

func (r *Registry) Release(sessionID, id, version string) error {
	r.mu.Lock()
	sh, err := r.retainedLocked(sessionID, id)
	if err == nil {
		err = sh.release(version)
	}
	if err != nil {
		r.mu.Unlock()
		return err
	}
	delete(r.shells, id)
	r.mu.Unlock()
	r.notify(sessionID)
	return nil
}

func (r *Registry) StopSession(sessionID string) error {
	return r.stopMatching("for session "+strconv.Quote(sessionID), func(sh *Shell) (bool, error) {
		return sh.origin.SessionID == sessionID, nil
	})
}

// A destructive working-tree restore must not race a detached process that can
// rewrite the restored files.
func (r *Registry) StopWorkspace(root string) error {
	if root == "" {
		return errors.New("shell: workspace root is required")
	}
	physicalRoot, err := filesystem.CanonicalPath(root)
	if err != nil {
		return fmt.Errorf("shell: resolve workspace root %q: %w", root, err)
	}
	return r.stopMatching("for workspace "+strconv.Quote(root), func(sh *Shell) (bool, error) {
		inside, err := filesystem.PathsOverlap(physicalRoot, sh.cwd)
		if err != nil {
			return false, fmt.Errorf("shell: compare workspace of %q: %w", sh.id, err)
		}
		return inside, nil
	})
}

func (r *Registry) stopMatching(action string, matches func(*Shell) (bool, error)) error {
	r.lifecycle.Lock()
	defer r.lifecycle.Unlock()
	r.mu.Lock()
	selected := make(map[string]*Shell)
	var errs []error
	for id, sh := range r.shells {
		match, err := matches(sh)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if match {
			selected[id] = sh
		}
	}
	r.mu.Unlock()
	stopped, stopErr := stopDetachedShells(selected, action)
	errs = append(errs, stopErr)
	changed := make(map[string]struct{})
	r.mu.Lock()
	for _, id := range stopped {
		if sh := r.shells[id]; sh != nil && sh.retained {
			changed[sh.origin.SessionID] = struct{}{}
		}
		delete(r.shells, id)
	}
	r.mu.Unlock()
	for sessionID := range changed {
		r.notify(sessionID)
	}
	return errors.Join(errs...)
}

func (r *Registry) Close() error {
	r.closeOnce.Do(func() {
		r.lifecycle.Lock()
		defer r.lifecycle.Unlock()
		r.mu.Lock()
		r.closed = true
		shells := maps.Clone(r.shells)
		r.mu.Unlock()
		stopped, err := stopDetachedShells(shells, "during shutdown")
		r.mu.Lock()
		for _, id := range stopped {
			delete(r.shells, id)
		}
		r.closeErr = err
		r.mu.Unlock()
	})
	return r.closeErr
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
		if err := sh.release(""); err != nil {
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
	s.cleanup = cleanup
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

func (s *Shell) release(version string) error {
	if !s.finished() {
		return session.ErrShellRunning
	}
	if version != "" && s.snapshot().Version() != version {
		return session.ErrShellChanged
	}
	if s.cleanup != nil {
		return s.cleanup
	}
	return s.releaseLog()
}
