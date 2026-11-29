package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	work "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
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
		return reviewedHandoff{}, work.ErrTaskWorktreeNotFound
	}
	source := t.record.Source
	head, err := readHandoffHead(ctx, source)
	if err != nil {
		return reviewedHandoff{}, err
	}
	if head.Commit != t.record.Base {
		return reviewedHandoff{}, work.ErrTaskWorktreeChanged
	}
	current, err := taskCommonDir(ctx, source)
	if err != nil {
		return reviewedHandoff{}, err
	}
	if current != t.record.CommonDir {
		return reviewedHandoff{}, work.ErrTaskWorktreeChanged
	}
	status, err := taskGitBytes(ctx, source, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return reviewedHandoff{}, err
	}
	if len(status) > 0 {
		return reviewedHandoff{}, fmt.Errorf("%w: destination has local changes", work.ErrTaskWorktreeChanged)
	}
	patch, err := reviewableWorktreePatch(ctx, t.path, t.record.Base)
	if err != nil {
		return reviewedHandoff{}, err
	}
	return reviewedHandoff{
		worktree: t.view(registration),
		write:    handoffWrite{Destination: source, CommonDir: current, Head: head, Patch: string(patch)},
	}, nil
}

func reviewableWorktreePatch(ctx context.Context, checkout, base string) ([]byte, error) {
	patch, err := git.WorktreePatch(ctx, checkout, base, maxHandoffPatchBytes)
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
func readHandoffHead(ctx context.Context, checkout string) (handoffHead, error) {
	raw, err := taskGitBytes(ctx, checkout, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return handoffHead{}, errors.Join(work.ErrTaskWorktreeChanged, err)
	}
	for entry := range bytes.SplitSeq(raw, []byte{0, 0}) {
		path, fields, _ := bytes.Cut(entry, []byte{0})
		if string(path) != "worktree "+checkout {
			continue
		}
		var head handoffHead
		for field := range bytes.SplitSeq(fields, []byte{0}) {
			name, value, _ := strings.Cut(string(field), " ")
			switch name {
			case "HEAD":
				head.Commit = value
			case "branch":
				head.Reference = value
			}
		}
		return head, nil
	}
	return handoffHead{}, fmt.Errorf("%w: the destination is missing from Git's worktree list", work.ErrTaskWorktreeChanged)
}

func (t *taskCheckout) PrepareHandoff(ctx context.Context, digest string) (work.WorktreeHandoff, operation.ExternalExecution, error) {
	review, err := t.reviewHandoff(ctx)
	if err != nil {
		return work.WorktreeHandoff{}, nil, err
	}
	preview := review.preview()
	if preview.Digest != digest {
		return work.WorktreeHandoff{}, nil, work.ErrTaskWorktreeChanged
	}
	execute, err := t.writer.prepare(writeHandoff, review.write)
	return preview, execute, err
}

type handoffWrite struct {
	Destination string      `json:"destination"`
	CommonDir   string      `json:"commonDir"`
	Head        handoffHead `json:"head"`
	Patch       string      `json:"patch"`
}

func (w handoffWrite) run(ctx context.Context) error {
	common, err := taskCommonDir(ctx, w.Destination)
	if err != nil {
		return errors.Join(work.ErrTaskWorktreeChanged, err)
	}
	if common != w.CommonDir {
		return work.ErrTaskWorktreeChanged
	}
	directory, err := checkoutGitDirectory(ctx, w.Destination)
	if err != nil {
		return errors.Join(work.ErrTaskWorktreeChanged, err)
	}
	if directory == "" {
		return work.ErrTaskWorktreeChanged
	}
	refs := process.WorktreeRefs{GitDir: directory, CommonDir: common}
	applied := false
	err = refs.WithHead(ctx, w.Destination, w.Head.Commit, func(write process.WorktreeWrite) error {
		head, err := readHandoffHead(ctx, w.Destination)
		if err != nil {
			return err
		}
		if head != w.Head {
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
			return fmt.Errorf("git apply exited %d: %s", result.ExitCode, strings.TrimSpace(result.Stderr))
		}
		applied = true
		return nil
	})
	switch {
	case err == nil, errors.Is(err, operation.ErrOutcomePending):
		return err
	case applied:
		return errors.Join(operation.ErrOutcomePending, err)
	default:
		return errors.Join(work.ErrTaskWorktreeChanged, err)
	}
}
