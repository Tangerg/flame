package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

type WorktreeFork struct {
	Source                            session.Workspace
	ID, Head, Path, Patch, Repository string
}

type ForkApproval struct {
	ID, Digest string
}

// History is pinned by the Session review. This digest binds the Git write.
func (w *TaskWorktrees) ReviewFork(ctx context.Context, source session.Workspace, id string) (WorktreeFork, ForkApproval, error) {
	tree, err := w.backend.PreviewFork(ctx, source, id)
	if err != nil {
		return WorktreeFork{}, ForkApproval{}, err
	}
	digest := sha256.New()
	fmt.Fprintf(digest, "%q\n%q\n%q\n%q\n%q\n", tree.ID, tree.Source.ID(), tree.Repository, tree.Head, tree.Path)
	_, _ = io.WriteString(digest, tree.Patch)
	return tree, ForkApproval{ID: tree.ID, Digest: hex.EncodeToString(digest.Sum(nil))}, nil
}

func (w *TaskWorktrees) PrepareFork(ctx context.Context, source session.Workspace, approval ForkApproval) (WorktreeFork, func(), error) {
	release, err := w.claim(source.Path())
	if err != nil {
		return WorktreeFork{}, nil, err
	}
	preview, current, err := w.ReviewFork(ctx, source, approval.ID)
	if err != nil {
		release()
		return WorktreeFork{}, nil, err
	}
	if current != approval {
		release()
		return WorktreeFork{}, nil, ErrTaskWorktreeChanged
	}
	releaseTarget, err := w.claim(preview.Path)
	if err != nil {
		release()
		return WorktreeFork{}, nil, err
	}
	done := func() { releaseTarget(); release() }
	if err := w.backend.RequireVacantCheckout(preview.ID); err != nil {
		done()
		return WorktreeFork{}, nil, err
	}
	return preview, done, nil
}
