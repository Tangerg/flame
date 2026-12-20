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
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	work "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/repository"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	"github.com/google/uuid"
)

const (
	taskWriteDirectory = "worktree-writes"
	taskWriteReceipt   = "receipt.json"
)

type taskWriter struct {
	directory  string
	executable string
	git        taskGit
	backend    string
}

func openTaskWriter(ctx context.Context, dataDirectory, executable, backend string, git taskGit) (*taskWriter, error) {
	directory := filepath.Join(dataDirectory, taskWriteDirectory)
	if err := os.MkdirAll(directory, filesystem.PrivateDirectoryMode); err != nil {
		return nil, err
	}
	// A replacement Runtime must join the predecessor's admitted writes before
	// its in-memory workspace gate can admit Sessions or new writes.
	lease, err := filesystem.AcquireDirectoryLease(ctx, directory)
	if err != nil {
		return nil, err
	}
	if err := lease.Release(); err != nil {
		return nil, err
	}
	return &taskWriter{directory: directory, executable: executable, git: git, backend: backend}, nil
}

type taskWriteKind string

const (
	writeCreate  taskWriteKind = "create"
	writeHandoff taskWriteKind = "handoff"
	writeRelease taskWriteKind = "release"
	writeFork    taskWriteKind = "fork"
	forkIndex                  = "index"
)

type taskWriteRequest struct {
	ID      uuid.UUID      `json:"id"`
	Command jsontext.Value `json:"command"`
}

type taskWritePlan struct {
	Kind    taskWriteKind  `json:"kind"`
	Action  jsontext.Value `json:"action"`
	Success []byte         `json:"success,omitzero"`
}

const (
	taskWriteTerminator = '\n'
	cancelTaskSetup     = 'c'
)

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

func (w releaseWrite) run(ctx context.Context, git taskGit) error {
	r := w.Removal
	if r == nil {
		return nil
	}
	if _, err := os.Lstat(r.Checkout); err == nil {
		id, err := repository.DirectoryID(r.Checkout)
		if err != nil || id != r.WorkspaceID {
			return work.ErrTaskWorktreeChanged
		}
		status, err := git.output(ctx, r.Checkout, "status", "--porcelain=v1", "-z", "--ignored=matching", "--untracked-files=all")
		if err != nil {
			return errors.Join(work.ErrTaskWorktreeChanged, err)
		}
		if len(status) != 0 {
			return work.ErrTaskWorktreeBusy
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	common := filepath.Dir(filepath.Dir(r.GitDirectory))
	removed, err := git.RemoveWorktree(ctx, common, r.GitDirectory, r.Checkout, r.ExpectedHead)
	if err == nil {
		return nil
	}
	if removed {
		return errors.Join(operation.ErrOutcomePending, err)
	}
	return errors.Join(work.ErrTaskWorktreeChanged, err)
}

func (w *taskWriter) prepare(kind taskWriteKind, action any) (operation.ExternalExecution, error) {
	plan, err := json.Marshal(action)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, id uuid.UUID, success []byte) error {
		command, err := json.Marshal(taskWritePlan{Kind: kind, Action: plan, Success: success})
		if err != nil {
			return err
		}
		return w.Write(ctx, id, command)
	}, nil
}

func (w *taskWriter) Write(ctx context.Context, id uuid.UUID, plan []byte) (err error) {
	message, err := json.Marshal(taskWriteRequest{ID: id, Command: plan})
	if err != nil {
		return err
	}
	command := exec.Command(w.executable, w.directory, w.git.Command.Path())
	lease, err := retainTaskWriterDirectory(command, w.directory)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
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

func (w *taskWriter) ReadReceipt(id uuid.UUID) ([]byte, error) {
	root, err := os.OpenRoot(w.directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	payload, err := root.ReadFile(filepath.Join(id.String(), taskWriteReceipt))
	if !errors.Is(err, os.ErrNotExist) {
		return payload, err
	}
	if _, err := root.Stat(id.String()); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return nil, operation.ErrInProgress
}

func (w *taskWriter) RetireReceipt(id uuid.UUID) error {
	root, err := os.OpenRoot(w.directory)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(id.String())
}

func RunTaskWriter(ctx context.Context, directory, gitExecutable string, input io.Reader, encodeCreation func(work.TaskWorktree) ([]byte, error), refuse func(error) ([]byte, error)) error {
	if !filepath.IsAbs(gitExecutable) {
		return work.ErrVCSUnavailable
	}
	command, err := process.Resolve(gitExecutable)
	if err != nil {
		return err
	}
	if command.Path() == "" {
		return work.ErrVCSUnavailable
	}
	backend := taskGit{Workspace: git.Workspace{Command: command}}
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
	if err := json.Unmarshal(request.Command, &plan, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	run, err := plan.execution(backend, filepath.Join(directory, request.ID.String()), control, encodeCreation)
	if err != nil {
		return err
	}
	if err := root.Mkdir(request.ID.String(), filesystem.PrivateDirectoryMode); err != nil {
		return err
	}
	if err := lease.Sync(); err != nil {
		return err
	}
	accepted, err := root.OpenRoot(request.ID.String())
	if err != nil {
		return err
	}
	defer accepted.Close()
	payload, err := run(ctx)
	if err != nil {
		if errors.Is(err, operation.ErrOutcomePending) {
			return err
		}
		payload, err = refuse(err)
		if err != nil {
			return err
		}
	}
	return publishTaskFile(accepted, taskWriteReceipt, payload)
}

type taskWriteExecution func(context.Context) ([]byte, error)

func (p taskWritePlan) execution(git taskGit, scratch string, control *bufio.Reader, encodeCreation func(work.TaskWorktree) ([]byte, error)) (taskWriteExecution, error) {
	if p.Kind == writeCreate {
		var write createWrite
		if err := json.Unmarshal(p.Action, &write, json.RejectUnknownMembers(true)); err != nil {
			return nil, err
		}
		if err := write.validate(); err != nil {
			return nil, err
		}
		if len(p.Success) != 0 {
			return nil, errors.New("workspace: the creation writer supplies its own response")
		}
		return func(ctx context.Context) ([]byte, error) {
			created, err := write.run(ctx, git, control)
			if err != nil {
				return nil, err
			}
			payload, err := encodeCreation(created)
			if err != nil {
				return nil, errors.Join(operation.ErrOutcomePending, err)
			}
			return payload, nil
		}, nil
	}
	if len(p.Success) == 0 {
		return nil, errors.New("workspace: the task write requires its response")
	}
	switch p.Kind {
	case writeHandoff:
		var write handoffWrite
		if err := json.Unmarshal(p.Action, &write, json.RejectUnknownMembers(true)); err != nil {
			return nil, err
		}
		if !filepath.IsAbs(write.Destination) || !filepath.IsAbs(write.CommonDir) || !validTaskSHA(write.Head.Commit) {
			return nil, errors.New("workspace: handoff requires an absolute destination, an absolute Git directory, and an approved HEAD")
		}
		return p.replyAfter(func(ctx context.Context) error {
			return write.Change.commit(work.HandingOff, func() error { return write.run(ctx, git) })
		}), nil
	case writeRelease:
		var write releaseWrite
		if err := json.Unmarshal(p.Action, &write, json.RejectUnknownMembers(true)); err != nil {
			return nil, err
		}
		if !filepath.IsAbs(write.Change.Manifest) {
			return nil, errors.New("workspace: release requires an absolute catalog path")
		}
		if r := write.Removal; r != nil &&
			(!isLinkedGitDirectory(r.GitDirectory) || !filepath.IsAbs(r.Checkout) || !validTaskSHA(r.ExpectedHead)) {
			return nil, errors.New("workspace: checkout removal requires a linked Git directory, an absolute checkout and an expected HEAD")
		}
		return p.replyAfter(func(ctx context.Context) error {
			return write.Change.commit(work.Releasing, func() error { return write.run(ctx, git) })
		}), nil
	case writeFork:
		var fork work.WorktreeFork
		if err := json.Unmarshal(p.Action, &fork, json.RejectUnknownMembers(true)); err != nil {
			return nil, err
		}
		return p.replyAfter(func(ctx context.Context) error {
			return writeForkCheckout(ctx, git, fork, filepath.Join(scratch, forkIndex))
		}), nil
	default:
		return nil, errors.New("workspace: unknown task write")
	}
}

func (p taskWritePlan) replyAfter(run func(context.Context) error) taskWriteExecution {
	return func(ctx context.Context) ([]byte, error) { return p.Success, run(ctx) }
}
