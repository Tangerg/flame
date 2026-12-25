package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	work "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/repository"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	"github.com/google/uuid"
)

const forkCheckoutCommitted = "checkout_registered"

func (b *TaskWorktrees) PreviewFork(ctx context.Context, path, id string) (work.WorktreeFork, error) {
	var err error
	if id == "" {
		id, err = newTaskID()
		if err != nil {
			return work.WorktreeFork{}, err
		}
	}
	if !isTaskID(id) {
		return work.WorktreeFork{}, work.ErrTaskWorktreeInput
	}
	source, common, err := b.resolveTaskSource(ctx, path)
	if err != nil {
		return work.WorktreeFork{}, err
	}
	if source != path {
		return work.WorktreeFork{}, work.ErrTaskWorktreeInput
	}
	sourceID, err := repository.DirectoryID(source)
	if err != nil {
		return work.WorktreeFork{}, err
	}
	head, err := b.git.value(ctx, source, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return work.WorktreeFork{}, err
	}
	patch, err := b.git.reviewablePatch(ctx, source, head)
	if err != nil {
		return work.WorktreeFork{}, err
	}
	return work.WorktreeFork{
		ID: id, SourceID: sourceID, Source: source, Repository: common, Head: head, Path: b.checkoutPath(id), Patch: string(patch),
	}, nil
}

func (b *TaskWorktrees) RequireVacantCheckout(id string) error {
	for _, path := range []string{b.checkoutPath(id), filepath.Join(b.root, taskRecordName(id))} {
		if _, err := os.Lstat(path); err == nil {
			return work.ErrTaskWorktreeChanged
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (b *TaskWorktrees) WriteFork(ctx context.Context, id uuid.UUID, fork work.WorktreeFork) (refusal []byte, err error) {
	plan, err := encodeTaskPlan(writeFork, forkWrite(fork))
	if err != nil {
		return nil, err
	}
	receipt, err := b.Write(ctx, id, plan)
	if err != nil || bytes.Equal(receipt, []byte(forkCheckoutCommitted)) {
		return nil, err
	}
	return receipt, nil
}

type forkWrite work.WorktreeFork

func (w forkWrite) validate() error {
	if !isTaskID(w.ID) || !validTaskSHA(w.Head) || filepath.Base(w.Path) != w.ID ||
		!filepath.IsAbs(w.Path) || !filepath.IsAbs(w.Repository) || !filepath.IsAbs(w.Source) {
		return work.ErrTaskWorktreeInput
	}
	return nil
}

func (w forkWrite) run(ctx context.Context, host taskWriteHost) ([]byte, error) {
	return []byte(forkCheckoutCommitted), w.checkout(ctx, host.git, host.scratch)
}

func (w forkWrite) checkout(ctx context.Context, git taskGit, scratch string) error {
	directory := filepath.Dir(w.Path)
	if err := os.MkdirAll(directory, filesystem.PrivateDirectoryMode); err != nil {
		return err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	if _, err := readTaskRecord(root, w.ID); err == nil {
		return nil
	} else if !errors.Is(err, work.ErrTaskWorktreeNotFound) {
		return err
	}
	// An inapplicable patch must fail before Git registers a checkout.
	tree, err := git.preparedTree(ctx, scratch, w.Repository, w.Head, w.Patch)
	if err != nil {
		return errors.Join(work.ErrTaskWorktreeChanged, err)
	}
	record, err := git.addCheckout(ctx, w.Path, taskRecord{TaskTransition: work.Transition(work.Ready), SourceID: w.SourceID, ID: w.ID, Source: w.Source, CommonDir: w.Repository, Base: w.Head}, tree)
	if err != nil {
		return err
	}
	if err := writeTaskRecord(root, record); err != nil {
		return fmt.Errorf("workspace: publish fork checkout: %w", errors.Join(operation.ErrOutcomePending, err))
	}
	return nil
}
