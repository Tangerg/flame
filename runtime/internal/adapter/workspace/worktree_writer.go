package workspace

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/repository"

	"github.com/google/uuid"
)

const (
	taskWriteDirectory  = "worktree-writes"
	taskWriteReceipt    = "receipt.json"
	taskWriteAttempts   = 2
	taskWriteTerminator = '\n'
	cancelTaskSetup     = 'c'
)

var errTaskWriteNotAdmitted = errors.New("workspace: the writer ended before it admitted the task")

type taskWriter struct {
	directory  string
	executable string
	git        taskGit
}

func openTaskWriter(ctx context.Context, dataDirectory, executable string, checkouts taskGit) (*taskWriter, error) {
	directory := filepath.Join(dataDirectory, taskWriteDirectory)
	if err := os.MkdirAll(directory, filesystem.PrivateDirectoryMode); err != nil {
		return nil, err
	}
	// A replacement Runtime must join the predecessor's admitted writes before
	// its in-memory workspace gate can admit Sessions or new writes.
	if err := joinLease(ctx, directory); err != nil {
		return nil, err
	}
	return &taskWriter{directory: directory, executable: executable, git: checkouts}, nil
}

func joinLease(ctx context.Context, directory string) error {
	lease, err := filesystem.At(directory).Lease(ctx)
	if err != nil {
		return err
	}
	return lease.Release()
}

type taskWriteRequest struct {
	ID   uuid.UUID      `json:"id"`
	Plan jsontext.Value `json:"plan"`
}

// Write carries the plan out once. A writer that was killed is followed by
// another one, which goes on from what the first left behind.
func (w *taskWriter) Write(ctx context.Context, id uuid.UUID, plan []byte) ([]byte, error) {
	unfinished := operation.ErrInProgress
	for range taskWriteAttempts {
		stopped := w.run(ctx, taskWriteRequest{ID: id, Plan: plan})
		receipt, err := w.readReceipt(id)
		if err == nil {
			return receipt, nil
		}
		if errors.Is(err, errTaskWriteNotAdmitted) {
			return nil, errors.Join(err, stopped)
		}
		slog.WarnContext(ctx, "task writer ended without a receipt", "write_id", id, "error", stopped)
		unfinished = errors.Join(unfinished, err, stopped)
	}
	return nil, unfinished
}

func (w *taskWriter) run(ctx context.Context, request taskWriteRequest) (err error) {
	if w.git.Command.Path() == "" {
		return workspace.ErrVCSUnavailable
	}
	message, err := json.Marshal(request)
	if err != nil {
		return err
	}
	command := exec.Command(w.executable, w.directory, w.git.Command.Path())
	command.Env = w.git.Command.Environment()
	detachTaskWriter(command)
	lease, err := filesystem.At(w.directory).LeaseTo(command)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Release()) }()
	input, err := command.StdinPipe()
	if err != nil {
		return err
	}
	defer input.Close()
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if err := command.Start(); err != nil {
		return err
	}
	if _, err := input.Write(append(message, taskWriteTerminator)); err != nil {
		input.Close()
		return errors.Join(err, command.Wait())
	}
	// Losing the observer closes the pipe. Only an explicit message cancels setup.
	stop := context.AfterFunc(ctx, func() { _, _ = input.Write([]byte{cancelTaskSetup}) })
	defer stop()
	if err := command.Wait(); err != nil {
		return fmt.Errorf("workspace: task writer: %w: %s", err, strings.TrimSpace(output.String()))
	}
	return nil
}

func (w *taskWriter) readReceipt(id uuid.UUID) ([]byte, error) {
	root, err := os.OpenRoot(w.directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	payload, err := root.ReadFile(filepath.Join(id.String(), taskWriteReceipt))
	if errors.Is(err, os.ErrNotExist) {
		if _, missing := root.Stat(id.String()); errors.Is(missing, os.ErrNotExist) {
			return nil, errTaskWriteNotAdmitted
		}
	}
	return payload, err
}

func (w *taskWriter) RetireReceipt(id uuid.UUID) error {
	root, err := os.OpenRoot(w.directory)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(id.String())
}

type taskWriteKind string

const (
	writeCreate  taskWriteKind = "create"
	writeHandoff taskWriteKind = "handoff"
	writeRelease taskWriteKind = "release"
	writeFork    taskWriteKind = "fork"
)

type taskWritePlan struct {
	Kind   taskWriteKind  `json:"kind"`
	Action jsontext.Value `json:"action"`
}

func encodeTaskPlan(kind taskWriteKind, action any) ([]byte, error) {
	encoded, err := json.Marshal(action)
	if err != nil {
		return nil, err
	}
	return json.Marshal(taskWritePlan{Kind: kind, Action: encoded})
}

// Running a write again has to finish it from wherever a killed writer left it.
type taskWrite interface {
	validate() error
	run(context.Context, taskWriteHost) ([]byte, error)
}

type taskWriteHost struct {
	git     taskGit
	scratch string
	encode  func(workspace.TaskWorktree) ([]byte, error)
	// Only the setup command of a new task can be stopped, never the write.
	setup context.Context
}

// The task already is what its record says, so a failure here refuses nothing.
func (h taskWriteHost) receipt(task workspace.TaskWorktree) ([]byte, error) {
	payload, err := h.encode(task)
	if err != nil {
		return nil, errors.Join(operation.ErrOutcomePending, err)
	}
	return payload, nil
}

func (p taskWritePlan) decode() (taskWrite, error) {
	var write taskWrite
	switch p.Kind {
	case writeCreate:
		write = new(createWrite)
	case writeHandoff:
		write = new(handoffWrite)
	case writeRelease:
		write = new(releaseWrite)
	case writeFork:
		write = new(forkWrite)
	default:
		return nil, errors.New("workspace: unknown task write")
	}
	if err := json.Unmarshal(p.Action, write, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	return write, write.validate()
}

func RunTaskWriter(ctx context.Context, directory, gitExecutable string, input io.Reader, encode func(workspace.TaskWorktree) ([]byte, error), refuse func(error) ([]byte, error)) error {
	command, err := process.Resolve(ctx, gitExecutable, os.Environ())
	if err != nil {
		return err
	}
	if command.Path() == "" {
		return workspace.ErrVCSUnavailable
	}
	lease := inheritedTaskWriterDirectory()
	if lease == nil {
		return errors.New("workspace: the task writer requires its original directory lease")
	}
	defer lease.Close()
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	original, err := lease.Stat()
	if err != nil {
		return err
	}
	current, err := root.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(original, current) {
		return errors.New("workspace: the original task writer directory changed")
	}
	var request taskWriteRequest
	control := bufio.NewReader(input)
	message, err := control.ReadBytes(taskWriteTerminator)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(message, &request, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if request.ID == uuid.Nil {
		return errors.New("workspace: the task write requires its receipt identity")
	}
	var plan taskWritePlan
	if err := json.Unmarshal(request.Plan, &plan, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	write, err := plan.decode()
	if err != nil {
		return err
	}
	scratch := filepath.Join(directory, request.ID.String())
	if err := admitTaskWrite(ctx, scratch); err != nil {
		return err
	}
	accepted, err := root.OpenRoot(request.ID.String())
	if err != nil {
		return err
	}
	defer accepted.Close()
	if _, err := accepted.Stat(taskWriteReceipt); err == nil {
		return nil
	}
	setup, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		if signal, err := control.ReadByte(); err == nil && signal == cancelTaskSetup {
			cancel()
		}
	}()
	payload, err := write.run(ctx, taskWriteHost{
		git: taskGit{Workspace: git.Workspace{Command: command.Leased(scratch)}}, scratch: scratch, encode: encode, setup: setup,
	})
	if errors.Is(err, operation.ErrOutcomePending) {
		return err
	}
	if err != nil {
		payload, err = refuse(err)
		if err != nil {
			return err
		}
	}
	return publishTaskFile(accepted, taskWriteReceipt, payload)
}

// The directory is what tells an admitted write from one that never began. Git
// can outlive a killed writer with a lease of it, which the next writer joins.
func admitTaskWrite(ctx context.Context, directory string) error {
	switch err := os.Mkdir(directory, filesystem.PrivateDirectoryMode); {
	case err == nil:
		parent, err := os.OpenRoot(filepath.Dir(directory))
		if err != nil {
			return err
		}
		defer parent.Close()
		return syncTaskDirectory(parent)
	case errors.Is(err, os.ErrExist):
		return joinLease(ctx, directory)
	default:
		return err
	}
}

type releaseWrite struct {
	Change  taskChange       `json:"change"`
	Removal *checkoutRemoval `json:"removal,omitzero"`
}

type checkoutRemoval struct {
	GitDirectory string `json:"gitDirectory"`
	Checkout     string `json:"checkout"`
	ExpectedHead string `json:"expectedHead"`
	WorkspaceID  string `json:"workspaceId"`
}

func (w releaseWrite) validate() error {
	r := w.Removal
	if !filepath.IsAbs(w.Change.Manifest) ||
		r != nil && (!isLinkedGitDirectory(r.GitDirectory) || !filepath.IsAbs(r.Checkout) || !validTaskSHA(r.ExpectedHead)) {
		return errors.New("workspace: a release requires absolute paths, a linked Git directory and the expected HEAD")
	}
	return nil
}

func (w releaseWrite) run(ctx context.Context, host taskWriteHost) ([]byte, error) {
	return w.Change.commit(host, func(progress *taskProgress) error { return w.remove(ctx, host.git, progress) })
}

func (w releaseWrite) remove(ctx context.Context, checkouts taskGit, progress *taskProgress) error {
	r := w.Removal
	if r == nil {
		return nil
	}
	if progress.at(w.Change.Started) {
		if _, err := os.Lstat(r.Checkout); errors.Is(err, os.ErrNotExist) {
			// Git deletes the registration after the files, so nothing else is left.
			if err := os.RemoveAll(r.GitDirectory); err != nil {
				return errors.Join(operation.ErrOutcomePending, err)
			}
			return nil
		}
		if err := r.restore(ctx, checkouts); err != nil {
			return errors.Join(workspace.ErrTaskWorktreeChanged, err)
		}
	}
	if err := r.requireClean(ctx, checkouts); err != nil {
		return err
	}
	if err := progress.advance(w.Change.Started); err != nil {
		return err
	}
	common := filepath.Dir(filepath.Dir(r.GitDirectory))
	removeErr := checkouts.RemoveWorktree(ctx, common, r.GitDirectory, r.Checkout, r.ExpectedHead)
	if _, err := os.Lstat(r.GitDirectory); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return errors.Join(workspace.ErrTaskWorktreeChanged, removeErr, r.restore(ctx, checkouts))
}

func (r checkoutRemoval) requireClean(ctx context.Context, checkouts taskGit) error {
	if _, err := os.Lstat(r.Checkout); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	id, err := directoryid.Of(r.Checkout)
	if err != nil || id != r.WorkspaceID {
		return workspace.ErrTaskWorktreeChanged
	}
	status, err := checkouts.output(ctx, r.Checkout, "status", "--porcelain=v1", "-z", "--ignored=matching", "--untracked-files=all")
	if err != nil {
		return errors.Join(workspace.ErrTaskWorktreeChanged, err)
	}
	if len(status) != 0 {
		return workspace.ErrTaskWorktreeBusy
	}
	return nil
}

// A stopped removal has deleted some files, and perhaps the link to their
// registration. The index still holds them, and a file that is there is kept.
func (r checkoutRemoval) restore(ctx context.Context, backend taskGit) error {
	if _, err := os.Lstat(r.Checkout); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	link, err := os.OpenFile(filepath.Join(r.Checkout, repository.MetadataDirectory), os.O_WRONLY|os.O_CREATE|os.O_EXCL, filesystem.PrivateFileMode)
	if err == nil {
		_, writeErr := fmt.Fprintf(link, "gitdir: %s\n", r.GitDirectory)
		err = errors.Join(writeErr, link.Close())
	}
	if err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	// It exits with a failure when a file differs, which the caller's own check reports.
	_, err = backend.Command.At(ctx, r.Checkout, "checkout-index", "--all", "--quiet")
	return err
}
