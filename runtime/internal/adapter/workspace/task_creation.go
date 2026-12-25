package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	work "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/repository"
	"github.com/Tangerg/flame/sdk/go/capture"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/sandbox"

	toolshell "github.com/Tangerg/scope/tools/shell"
)

const (
	taskSetupTimeout     = 90 * time.Second
	taskSetupOutputLimit = 4096
)

type createWrite struct {
	Checkout   string   `json:"checkout"`
	SourceID   string   `json:"sourceId"`
	Source     string   `json:"source"`
	Repository string   `json:"repository"`
	Base       string   `json:"base"`
	Setup      string   `json:"setup,omitzero"`
	ToolDirs   []string `json:"toolDirs,omitzero"`
}

func (b *TaskWorktrees) PrepareCreate(ctx context.Context, path, base, setup string) ([]byte, error) {
	source, common, err := b.resolveTaskSource(ctx, path)
	if err != nil {
		return nil, err
	}
	if source != path {
		return nil, work.ErrTaskWorktreeInput
	}
	sourceID, err := repository.DirectoryID(source)
	if err != nil {
		return nil, err
	}
	if setup != "" && !sandbox.Available() {
		return nil, work.ErrSetupForbidden
	}
	commit, err := b.git.value(ctx, source, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return nil, errors.Join(work.ErrTaskWorktreeInput, err)
	}
	id, err := newTaskID()
	if err != nil {
		return nil, err
	}
	return encodeTaskPlan(writeCreate, createWrite{
		SourceID: sourceID, Checkout: b.checkoutPath(id), Source: source, Repository: common, Base: commit,
		Setup: setup, ToolDirs: b.toolDirs,
	})
}

func (w createWrite) validate() error {
	if w.SourceID == "" || !filepath.IsAbs(w.Checkout) || !isTaskID(filepath.Base(w.Checkout)) ||
		!filepath.IsAbs(w.Source) || !filepath.IsAbs(w.Repository) || !validTaskSHA(w.Base) {
		return work.ErrTaskWorktreeInput
	}
	return nil
}

func (w createWrite) run(ctx context.Context, host taskWriteHost) ([]byte, error) {
	task, err := w.create(ctx, host.setup, host.git)
	if err != nil {
		return nil, err
	}
	return host.receipt(task)
}

func (w createWrite) create(ctx, setup context.Context, git taskGit) (work.TaskWorktree, error) {
	directory := filepath.Dir(w.Checkout)
	if err := os.MkdirAll(directory, filesystem.PrivateDirectoryMode); err != nil {
		return work.TaskWorktree{}, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return work.TaskWorktree{}, err
	}
	defer root.Close()
	record, err := readTaskRecord(root, filepath.Base(w.Checkout))
	switch {
	case errors.Is(err, work.ErrTaskWorktreeNotFound):
		record, err = git.addCheckout(ctx, w.Checkout, taskRecord{SourceID: w.SourceID, ID: filepath.Base(w.Checkout), Source: w.Source, CommonDir: w.Repository, Base: w.Base}, w.Base)
		if err != nil {
			return work.TaskWorktree{}, err
		}
		if w.Setup != "" {
			record.TaskTransition, record.Setup = work.Transition(work.Preparing), &work.TaskWorktreeSetup{Command: w.Setup}
			if err := writeTaskRecord(root, record); err != nil {
				return work.TaskWorktree{}, errors.Join(operation.ErrOutcomePending, err)
			}
			record.Setup = w.runSetup(setup)
		}
	case err != nil:
		return work.TaskWorktree{}, err
	case record.State == work.Preparing:
		record.Setup.Failure = "setup was interrupted before its result was recorded"
	default:
		return record.view(record.State == work.Ready), nil
	}
	record.TaskTransition = work.Transition(work.Ready)
	if err := writeTaskRecord(root, record); err != nil {
		return work.TaskWorktree{}, errors.Join(operation.ErrOutcomePending, err)
	}
	return record.view(true), nil
}

func (w createWrite) runSetup(ctx context.Context) *work.TaskWorktreeSetup {
	limited, cancel := context.WithTimeout(ctx, taskSetupTimeout)
	defer cancel()
	output, err := sandbox.RunInPlace(limited, sandbox.Config{RestrictReads: true, ReadOnlyPaths: w.ToolDirs}, w.Checkout, toolshell.Input{Cmd: w.Setup})
	log := capture.NewWriter(taskSetupOutputLimit)
	_, _ = log.Write(output.Stdout)
	_, _ = log.Write(output.Stderr)
	setup := &work.TaskWorktreeSetup{Command: w.Setup}
	if err != nil {
		setup.Failure = "setup execution failed"
		_, _ = log.Write([]byte(err.Error()))
	} else if output.CancellationObserved {
		setup.Failure = "setup execution was canceled"
	} else {
		setup.ExitCode = new(output.ExitCode)
	}
	setup.Output = log.Diagnostic()
	if log.Truncated() {
		setup.Output += "\n... [setup output truncated] ..."
	}
	return setup
}
