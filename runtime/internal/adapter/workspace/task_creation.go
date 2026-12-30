package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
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

func (w *TaskWorktrees) PrepareCreate(ctx context.Context, source session.Workspace, base, setup string) ([]byte, error) {
	tree, err := w.taskRepository(ctx, source)
	if err != nil {
		return nil, err
	}
	if setup != "" && !sandbox.Available() {
		return nil, workspace.ErrSetupForbidden
	}
	commit, err := w.git.Output(ctx, tree.Root, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return nil, errors.Join(workspace.ErrTaskWorktreeInput, err)
	}
	id, err := newTaskID()
	if err != nil {
		return nil, err
	}
	return encodeTaskPlan(writeCreate, createWrite{
		SourceID: source.ID(), Source: source.Path(), Checkout: w.checkoutPath(id),
		Repository: tree.CommonDir, Base: strings.TrimSuffix(string(commit), "\n"),
		Setup: setup, ToolDirs: w.toolDirs,
	})
}

func (w createWrite) validate() error {
	if w.SourceID == "" || !filepath.IsAbs(w.Checkout) || !isTaskID(filepath.Base(w.Checkout)) ||
		!filepath.IsAbs(w.Source) || !filepath.IsAbs(w.Repository) || !validTaskSHA(w.Base) {
		return workspace.ErrTaskWorktreeInput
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

func (w createWrite) create(ctx, setup context.Context, git taskGit) (workspace.TaskWorktree, error) {
	directory := filepath.Dir(w.Checkout)
	if err := os.MkdirAll(directory, filesystem.PrivateDirectoryMode); err != nil {
		return workspace.TaskWorktree{}, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return workspace.TaskWorktree{}, err
	}
	defer root.Close()
	record, err := readTaskRecord(root, filepath.Base(w.Checkout))
	switch {
	case errors.Is(err, workspace.ErrTaskWorktreeNotFound):
		record, err = git.addCheckout(ctx, w.Checkout, taskRecord{SourceID: w.SourceID, ID: filepath.Base(w.Checkout), Source: w.Source, CommonDir: w.Repository, Base: w.Base}, w.Base)
		if err != nil {
			return workspace.TaskWorktree{}, err
		}
		if w.Setup != "" {
			record.TaskTransition, record.Setup = workspace.Transition(workspace.Preparing), &workspace.TaskWorktreeSetup{Command: w.Setup}
			if err := writeTaskRecord(root, record); err != nil {
				return workspace.TaskWorktree{}, errors.Join(operation.ErrOutcomePending, err)
			}
			record.Setup = w.runSetup(setup)
		}
	case err != nil:
		return workspace.TaskWorktree{}, err
	case record.State == workspace.Preparing:
		record.Setup.Failure = "setup was interrupted before its result was recorded"
	default:
		return record.view(record.State == workspace.Ready), nil
	}
	record.TaskTransition = workspace.Transition(workspace.Ready)
	if err := writeTaskRecord(root, record); err != nil {
		return workspace.TaskWorktree{}, errors.Join(operation.ErrOutcomePending, err)
	}
	return record.view(true), nil
}

func (w createWrite) runSetup(ctx context.Context) *workspace.TaskWorktreeSetup {
	limited, cancel := context.WithTimeout(ctx, taskSetupTimeout)
	defer cancel()
	output, err := sandbox.RunInPlace(limited, sandbox.Config{RestrictReads: true, ReadOnlyPaths: w.ToolDirs}, w.Checkout, toolshell.Input{Cmd: w.Setup})
	log := capture.NewWriter(taskSetupOutputLimit)
	_, _ = log.Write(output.Stdout)
	_, _ = log.Write(output.Stderr)
	setup := &workspace.TaskWorktreeSetup{Command: w.Setup}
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
