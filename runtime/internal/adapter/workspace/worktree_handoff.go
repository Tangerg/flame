package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
)

const maxHandoffPatchBytes = 512 << 10

func (t *taskCheckout) PreviewHandoff(ctx context.Context) (workspace.WorktreeHandoff, error) {
	review, err := t.reviewHandoff(ctx)
	if err != nil {
		return workspace.WorktreeHandoff{}, err
	}
	files, err := review.patch.Files()
	if err != nil {
		return workspace.WorktreeHandoff{}, vcsError(err)
	}
	return workspace.WorktreeHandoff{
		Worktree: t.record.view(true), Branch: review.head.branch(), Head: review.head.Commit,
		Digest: review.digest, Files: files,
	}, nil
}

type reviewedHandoff struct {
	head   handoffHead
	patch  git.Patch
	digest string
}

func (t *taskCheckout) reviewHandoff(ctx context.Context) (reviewedHandoff, error) {
	registration, err := t.checkoutRegistration(ctx)
	if err != nil {
		return reviewedHandoff{}, err
	}
	if registration == nil {
		return reviewedHandoff{}, workspace.ErrTaskNotReady
	}
	source := t.record.Source
	sourceID, err := directoryid.Of(source)
	if err != nil || sourceID != t.record.SourceID {
		return reviewedHandoff{}, workspace.ErrTaskWorktreeChanged
	}
	head, err := t.git.handoffHead(ctx, source, t.record.CommonDir)
	if err != nil {
		return reviewedHandoff{}, err
	}
	if head.Commit != t.record.Base {
		return reviewedHandoff{}, workspace.ErrTaskWorktreeChanged
	}
	status, err := t.git.output(ctx, source, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return reviewedHandoff{}, err
	}
	if len(status) > 0 {
		return reviewedHandoff{}, fmt.Errorf("%w: destination has local changes", workspace.ErrTaskWorktreeChanged)
	}
	patch, err := t.git.WorktreePatch(ctx, t.path, t.record.Base, maxHandoffPatchBytes)
	if err != nil {
		return reviewedHandoff{}, vcsError(err)
	}
	digest := sha256.New()
	fmt.Fprintf(digest, "%q\n%q\n%q\n%q\n", t.record.ID, source, head.Reference, head.Commit)
	_, _ = digest.Write(patch.Bytes)
	return reviewedHandoff{head: head, patch: patch, digest: hex.EncodeToString(digest.Sum(nil))}, nil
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
func (g taskGit) handoffHead(ctx context.Context, checkout, common string) (handoffHead, error) {
	worktree, err := g.Checkout(ctx, checkout)
	if err != nil {
		return handoffHead{}, err
	}
	if worktree == nil || worktree.Root != checkout || worktree.Refs.CommonDir != common {
		return handoffHead{}, workspace.ErrTaskWorktreeChanged
	}
	return handoffHead{Commit: worktree.Head, Reference: worktree.Reference}, nil
}

func (t *taskCheckout) PrepareHandoff(ctx context.Context, digest string) ([]byte, error) {
	review, err := t.reviewHandoff(ctx)
	if err != nil {
		return nil, err
	}
	if review.digest != digest {
		return nil, workspace.ErrTaskWorktreeChanged
	}
	return encodeTaskPlan(writeHandoff, handoffWrite{
		Change:   t.change(workspace.HandingOff, workspace.Ready),
		SourceID: t.record.SourceID, Destination: t.record.Source, CommonDir: t.record.CommonDir,
		Head: review.head, Patch: string(review.patch.Bytes),
	})
}

type handoffWrite struct {
	Change      taskChange  `json:"change"`
	SourceID    string      `json:"sourceId"`
	Destination string      `json:"destination"`
	CommonDir   string      `json:"commonDir"`
	Head        handoffHead `json:"head"`
	Patch       string      `json:"patch"`
}

func (w handoffWrite) validate() error {
	if !filepath.IsAbs(w.Change.Manifest) || !filepath.IsAbs(w.Destination) || !filepath.IsAbs(w.CommonDir) || !validTaskSHA(w.Head.Commit) {
		return errors.New("workspace: a handoff requires absolute paths and an approved HEAD")
	}
	return nil
}

func (w handoffWrite) run(ctx context.Context, host taskWriteHost) ([]byte, error) {
	return w.Change.commit(host, func(progress *taskProgress) error { return w.apply(ctx, host.git, host.scratch, progress) })
}

func (w handoffWrite) apply(ctx context.Context, checkouts taskGit, scratch string, progress *taskProgress) error {
	id, err := directoryid.Of(w.Destination)
	if err != nil || id != w.SourceID {
		return workspace.ErrTaskWorktreeChanged
	}
	common, err := checkouts.commonDirectory(ctx, w.Destination)
	if err != nil {
		return err
	}
	if common != w.CommonDir {
		return workspace.ErrTaskWorktreeChanged
	}
	directory, err := checkouts.checkoutDirectory(ctx, w.Destination)
	if err != nil {
		return err
	}
	if directory == "" {
		return workspace.ErrTaskWorktreeChanged
	}
	if progress.at(w.Change.Started) {
		handed, err := w.handed(ctx, checkouts, scratch)
		if err != nil {
			return errors.Join(workspace.ErrTaskWorktreeChanged, err)
		}
		if handed {
			return nil
		}
	}
	refs := process.WorktreeRefs{GitDir: directory, CommonDir: common}
	staged := false
	err = refs.WithHead(ctx, checkouts.Command, w.Destination, w.Head.Commit, func(write process.WorktreeWrite) error {
		head, err := checkouts.handoffHead(ctx, w.Destination, common)
		if err != nil {
			return err
		}
		if head != w.Head {
			return workspace.ErrTaskWorktreeChanged
		}
		status, err := checkouts.output(ctx, w.Destination, "status", "--porcelain=v1", "-z", "--untracked-files=all")
		if err != nil {
			return err
		}
		if len(status) > 0 {
			return workspace.ErrTaskWorktreeChanged
		}
		if w.Patch == "" {
			return nil
		}
		if err := write.RefreshIndex(directory, w.Destination); err != nil {
			return err
		}
		if err := progress.advance(w.Change.Started); err != nil {
			return err
		}
		result, err := write.StagePatch(directory, w.Destination, w.Patch)
		if err != nil {
			return errors.Join(operation.ErrOutcomePending, err)
		}
		if result.ExitCode != 0 {
			return fmt.Errorf("%w: git apply exited %d: %s", workspace.ErrTaskConflict, result.ExitCode, strings.TrimSpace(result.Stderr))
		}
		staged = true
		return nil
	})
	switch {
	case err == nil, errors.Is(err, operation.ErrOutcomePending), errors.Is(err, workspace.ErrTaskConflict):
		return err
	case staged:
		return errors.Join(operation.ErrOutcomePending, err)
	default:
		return errors.Join(workspace.ErrTaskWorktreeChanged, err)
	}
}

// Git applies a patch to the files and to the index one after the other. Only
// both of them holding the result prove that a stopped handoff was complete.
func (w handoffWrite) handed(ctx context.Context, checkouts taskGit, scratch string) (bool, error) {
	tree, err := checkouts.preparedTree(ctx, scratch, w.CommonDir, w.Head.Commit, w.Patch)
	if err != nil {
		return false, err
	}
	for _, args := range [][]string{{"diff", "--quiet", "--cached", tree, "--"}, {"diff", "--quiet", "--"}} {
		result, err := checkouts.Command.At(ctx, w.Destination, args...)
		if err != nil {
			return false, err
		}
		if result.ExitCode != 0 {
			return false, nil
		}
	}
	return true, nil
}

func (g taskGit) preparedTree(ctx context.Context, scratch, repository, head, patch string) (string, error) {
	directory, err := os.MkdirTemp(scratch, "index-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(directory)
	return g.Command.PrepareCheckoutTree(ctx, repository, head, patch, filepath.Join(directory, "index"))
}
