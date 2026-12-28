package checkpoint

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/keylock"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

// Snapshot and Restore acquire the tree lock then the Session lock; DropSession
// takes only the Session lock, so the order is deadlock-free.
type Store struct {
	root      string
	backend   git.Workspace
	treeLocks *keylock.Set
	repoLocks *keylock.Set
}

// Open waits for Git that a killed Runtime left at work on these repositories
// and their working trees.
func Open(ctx context.Context, dir string, backend git.Workspace) (*Store, error) {
	if err := os.MkdirAll(dir, filesystem.SharedDirectoryMode); err != nil {
		return nil, fmt.Errorf("checkpoint: create storage: %w", err)
	}
	lease, err := filesystem.At(dir).Lease(ctx)
	if err != nil {
		return nil, fmt.Errorf("checkpoint: join earlier commands: %w", err)
	}
	if err := lease.Release(); err != nil {
		return nil, fmt.Errorf("checkpoint: join earlier commands: %w", err)
	}
	backend.Command = backend.Command.Leased(dir)
	return &Store{root: dir, backend: backend, treeLocks: keylock.NewSet(), repoLocks: keylock.NewSet()}, nil
}

func (s *Store) acquireWorkspace(ctx context.Context, sessionID string, root session.Workspace) (string, func(), error) {
	tree, err := s.treeLocks.Acquire(ctx, root.Path())
	if err != nil {
		return "", nil, err
	}
	repo, err := s.repoLocks.Acquire(ctx, sessionID)
	if err != nil {
		tree()
		return "", nil, err
	}
	release := func() { repo(); tree() }
	if err := s.checkStorageBoundary(ctx, root); err != nil {
		release()
		return "", nil, err
	}
	gitDir := filepath.Join(s.sessionDir(sessionID), "workspace-"+root.ID())
	if err := removeStaleLocks(gitDir); err != nil {
		release()
		return "", nil, err
	}
	return gitDir, release, nil
}

// This Runtime serializes every command on the repository, so a lock file that
// is there before a command starts belongs to Git that was killed.
func removeStaleLocks(gitDir string) error {
	err := filepath.WalkDir(gitDir, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && path == objectDatabase(gitDir):
			return fs.SkipDir
		case !entry.IsDir() && strings.HasSuffix(entry.Name(), ".lock"):
			return os.Remove(path)
		default:
			return nil
		}
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("checkpoint: remove stale locks: %w", err)
	}
	return nil
}

func (s *Store) DropSession(ctx context.Context, sessionID string) error {
	release, err := s.repoLocks.Acquire(ctx, sessionID)
	if err != nil {
		return err
	}
	defer release()
	return os.RemoveAll(s.sessionDir(sessionID))
}

func (s *Store) sessionDir(sessionID string) string { return filepath.Join(s.root, sessionID) }
