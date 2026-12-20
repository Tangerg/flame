package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	work "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/repository"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
)

const maxHandoffPatchBytes = 512 << 10

func (t *taskCheckout) PreviewHandoff(ctx context.Context) (work.WorktreeHandoff, error) {
	review, err := t.reviewHandoff(ctx)
	if err != nil {
		return work.WorktreeHandoff{}, err
	}
	return review.preview(), nil
}

type reviewedHandoff struct {
	worktree work.TaskWorktree
	write    handoffWrite
}

func (r reviewedHandoff) preview() work.WorktreeHandoff {
	w := r.write
	digest := sha256.New()
	fmt.Fprintf(digest, "%q\n%q\n%q\n%q\n", r.worktree.ID, w.Destination, w.Head.Reference, w.Head.Commit)
	_, _ = digest.Write([]byte(w.Patch))
	return work.WorktreeHandoff{
		Worktree: r.worktree, Branch: w.Head.branch(), Head: w.Head.Commit, Digest: hex.EncodeToString(digest.Sum(nil)), Patch: w.Patch,
	}
}

func (t *taskCheckout) reviewHandoff(ctx context.Context) (reviewedHandoff, error) {
	registration, err := t.checkoutRegistration(ctx)
	if err != nil {
		return reviewedHandoff{}, err
	}
	if registration == nil {
		return reviewedHandoff{}, work.ErrTaskNotReady
	}
	source := t.record.Source
	sourceID, err := repository.DirectoryID(source)
	if err != nil || sourceID != t.record.SourceID {
		return reviewedHandoff{}, work.ErrTaskWorktreeChanged
	}
	head, err := t.git.handoffHead(ctx, source)
	if err != nil {
		return reviewedHandoff{}, err
	}
	if head.Commit != t.record.Base {
		return reviewedHandoff{}, work.ErrTaskWorktreeChanged
	}
	current, err := t.git.commonDirectory(ctx, source)
	if err != nil {
		return reviewedHandoff{}, err
	}
	if current != t.record.CommonDir {
		return reviewedHandoff{}, work.ErrTaskWorktreeChanged
	}
	status, err := t.git.output(ctx, source, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return reviewedHandoff{}, err
	}
	if len(status) > 0 {
		return reviewedHandoff{}, fmt.Errorf("%w: destination has local changes", work.ErrTaskWorktreeChanged)
	}
	patch, err := t.git.reviewablePatch(ctx, t.path, t.record.Base)
	if err != nil {
		return reviewedHandoff{}, err
	}
	return reviewedHandoff{
		worktree: t.view(registration),
		write:    handoffWrite{SourceID: sourceID, Destination: source, CommonDir: current, Head: head, Patch: string(patch)},
	}, nil
}

func (g taskGit) reviewablePatch(ctx context.Context, checkout, base string) ([]byte, error) {
	patch, err := g.WorktreePatch(ctx, checkout, base, maxHandoffPatchBytes)
	if err != nil {
		return nil, vcsError(err)
	}
	if !utf8.Valid(patch) {
		return nil, work.ErrWorktreePatchEncoding
	}
	return patch, nil
}

type handoffHead struct {
	Commit    string `json:"commit"`
	Reference string `json:"reference,omitzero"`
}

func (h handoffHead) branch() *string {
	if h.Reference == "" {
		return nil
	}
	return new(strings.TrimPrefix(h.Reference, process.BranchRefPrefix))
}

// Switching branches can keep the current commit, so both come from one Git worktree entry.
func (g taskGit) handoffHead(ctx context.Context, checkout string) (handoffHead, error) {
	worktree, err := g.Checkout(ctx, checkout)
	if err != nil {
		return handoffHead{}, err
	}
	if worktree == nil || worktree.Root != checkout {
		return handoffHead{}, work.ErrTaskWorktreeChanged
	}
	return handoffHead{Commit: worktree.Head, Reference: worktree.Reference}, nil
}

func (t *taskCheckout) PrepareHandoff(ctx context.Context, digest string) (work.TaskWorktree, operation.ExternalExecution, error) {
	review, err := t.reviewHandoff(ctx)
	if err != nil {
		return work.TaskWorktree{}, nil, err
	}
	if review.preview().Digest != digest {
		return work.TaskWorktree{}, nil, work.ErrTaskWorktreeChanged
	}
	change, result := t.change(work.Ready)
	review.write.Change = change
	execute, err := t.writer.prepare(writeHandoff, review.write)
	return result, execute, err
}

type handoffWrite struct {
	Change      taskChange
	SourceID    string
	Destination string      `json:"destination"`
	CommonDir   string      `json:"commonDir"`
	Head        handoffHead `json:"head"`
	Patch       string      `json:"patch"`
}

func (w handoffWrite) run(ctx context.Context, git taskGit) error {
	id, err := repository.DirectoryID(w.Destination)
	if err != nil || id != w.SourceID {
		return work.ErrTaskWorktreeChanged
	}
	common, err := git.commonDirectory(ctx, w.Destination)
	if err != nil {
		return err
	}
	if common != w.CommonDir {
		return work.ErrTaskWorktreeChanged
	}
	directory, err := git.checkoutDirectory(ctx, w.Destination)
	if err != nil {
		return err
	}
	if directory == "" {
		return work.ErrTaskWorktreeChanged
	}
	refs := process.WorktreeRefs{GitDir: directory, CommonDir: common}
	applied := false
	err = refs.WithHead(ctx, git.Command, w.Destination, w.Head.Commit, func(write process.WorktreeWrite) error {
		head, err := git.handoffHead(ctx, w.Destination)
		if err != nil {
			return err
		}
		if head != w.Head {
			return work.ErrTaskWorktreeChanged
		}
		status, err := git.output(ctx, w.Destination, "status", "--porcelain=v1", "-z", "--untracked-files=all")
		if err != nil {
			return err
		}
		if len(status) > 0 {
			return work.ErrTaskWorktreeChanged
		}
		if w.Patch == "" {
			return nil
		}
		result, err := write.StagePatch(directory, w.Destination, w.Patch)
		if err != nil {
			return errors.Join(operation.ErrOutcomePending, err)
		}
		if result.ExitCode != 0 {
			return fmt.Errorf("%w: git apply exited %d: %s", work.ErrTaskConflict, result.ExitCode, strings.TrimSpace(result.Stderr))
		}
		applied = true
		return nil
	})
	switch {
	case err == nil, errors.Is(err, operation.ErrOutcomePending), errors.Is(err, work.ErrTaskConflict):
		return err
	case applied:
		return errors.Join(operation.ErrOutcomePending, err)
	default:
		return errors.Join(work.ErrTaskWorktreeChanged, err)
	}
}
