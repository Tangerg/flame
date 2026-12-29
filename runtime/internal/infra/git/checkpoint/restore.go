package checkpoint

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	frame "github.com/Tangerg/frame/sdk/go"
)

// Restore also finishes a checkout that was stopped. Every path then holds its
// approved or its target content, and anything else is new work it must keep.
func (s *Store) Restore(ctx context.Context, sessionID string, root session.Workspace, runID string, approved Evidence) error {
	gitDir, release, err := s.acquireWorkspace(ctx, sessionID, root)
	if err != nil {
		return err
	}
	defer release()
	cwd := root.Path()
	if err := s.requireBoundary(ctx, gitDir, cwd, runID); err != nil {
		return err
	}
	if err := s.materializeAlternates(ctx, gitDir); err != nil {
		return err
	}
	observed, err := s.evidence(ctx, gitDir, cwd, runID)
	if err != nil {
		return err
	}
	if observed.Target != approved.Target {
		return ErrChanged
	}
	if observed.Before == approved.Target {
		return nil
	}
	if err := s.requireApprovedContent(ctx, gitDir, observed.Before, approved); err != nil {
		return err
	}
	// The pre-restore commit is what makes the restore reversible. If it fails,
	// checkout must not run: it would discard the working tree with no recovery
	// point.
	if err := s.archiveWorkspace(ctx, gitDir, cwd, "pre-restore"); err != nil {
		return err
	}
	captured, err := s.gitOutput(ctx, gitDir, cwd, "rev-parse", "--verify", "HEAD^{tree}")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(captured)) != observed.Before {
		return ErrChanged
	}
	if err := s.checkRestoreConflicts(ctx, gitDir, cwd, tagFor(runID)); err != nil {
		return err
	}
	// The archive above can take time. Git checks content at checkout,
	// but a different directory can have exactly the approved contents.
	if err := directoryid.Verify(root); err != nil {
		return err
	}
	// Checkout also checks for changes after the archive and preflight. Unlike
	// reset --hard (or --merge), --no-overwrite-ignore protects ignored blockers.
	if err := s.git(ctx, gitDir, cwd, "checkout", "-q", "--detach", "--no-overwrite-ignore", tagFor(runID)); err != nil {
		return fmt.Errorf("%w: %w", ErrRestoreIncomplete, err)
	}
	actual, err := s.evidence(ctx, gitDir, cwd, runID)
	if err != nil {
		return errors.Join(ErrRestoreIncomplete, err)
	}
	if actual.Before != approved.Target {
		return ErrRestoreIncomplete
	}
	return nil
}

func (s *Store) requireApprovedContent(ctx context.Context, gitDir, current string, approved Evidence) error {
	if current == approved.Before {
		return nil
	}
	replaced, err := s.changedPaths(ctx, gitDir, approved.Before, current)
	if err != nil {
		return err
	}
	remaining, err := s.changedPaths(ctx, gitDir, approved.Target, current)
	if err != nil {
		return err
	}
	for _, path := range replaced {
		if slices.Contains(remaining, path) {
			return ErrChanged
		}
	}
	return nil
}

// Paths that the second tree lacks are left out, since a checkout removes a
// file before it writes the next version.
func (s *Store) changedPaths(ctx context.Context, gitDir, from, to string) ([]string, error) {
	output, err := s.gitOutput(ctx, gitDir, "", "diff-tree", "-r", "-z", "--name-only", "--no-renames", "--diff-filter=d", from, to)
	if err != nil {
		return nil, err
	}
	return restorePaths(output)
}

func (s *Store) requireBoundary(ctx context.Context, gitDir, cwd, runID string) error {
	present, err := repoExists(gitDir)
	if err != nil {
		return err
	}
	if !present {
		return ErrUnavailable
	}
	if err := s.git(ctx, gitDir, cwd, "rev-parse", "-q", "--verify", "refs/tags/"+tagFor(runID)); err != nil {
		if gitExitCode(err) == 1 {
			return ErrUnavailable
		}
		return err
	}
	return nil
}

func (s *Store) checkRestoreConflicts(ctx context.Context, gitDir, cwd, target string) error {
	output, err := s.gitOutput(ctx, gitDir, cwd, "ls-tree", "-r", "-z", "--name-only", target)
	if err != nil {
		return err
	}
	targets, err := restorePaths(output)
	if err != nil {
		return err
	}
	output, err = s.gitOutput(ctx, gitDir, cwd, "ls-files", "-z", "--cached")
	if err != nil {
		return err
	}
	paths, err := restorePaths(output)
	if err != nil {
		return err
	}
	archived := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		archived[path] = struct{}{}
	}
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, target := range targets {
		if err := checkTargetOwnership(ctx, root, target, archived); err != nil {
			return err
		}
	}
	return nil
}

func checkTargetOwnership(ctx context.Context, root *os.Root, target string, archived map[string]struct{}) error {
	var path string
	for component := range strings.SplitSeq(target, "/") {
		if err := frame.ContextError(ctx); err != nil {
			return err
		}
		if path != "" {
			path += "/"
		}
		path += component
		info, err := root.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("checkpoint: inspect restore path %q: %w", path, err)
		}
		if !info.IsDir() {
			return requireArchived(path, info.Mode(), archived)
		}
	}
	// Git's untracked listing omits special nodes such as FIFOs. Inspect the
	// actual obstructing subtree without following symlinks before permitting
	// checkout to replace a directory with a target file.
	return fs.WalkDir(root.FS(), target, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("checkpoint: inspect restore subtree %q: %w", path, err)
		}
		if err := frame.ContextError(ctx); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		return requireArchived(path, entry.Type(), archived)
	})
}

func requireArchived(path string, mode fs.FileMode, archived map[string]struct{}) error {
	_, captured := archived[path]
	if !captured || (!mode.IsRegular() && mode&os.ModeSymlink == 0) {
		return fmt.Errorf("%w: %q", ErrConflict, path)
	}
	return nil
}

func restorePaths(output []byte) ([]string, error) {
	if len(output) == 0 {
		return nil, nil
	}
	if output[len(output)-1] != 0 {
		return nil, errors.New("checkpoint: git returned an incomplete path record")
	}
	paths := strings.Split(string(output[:len(output)-1]), gitPathRecordSeparator)
	for _, path := range paths {
		if !filepath.IsLocal(path) {
			return nil, fmt.Errorf("checkpoint: git returned non-local path %q", path)
		}
	}
	return paths, nil
}

type Evidence struct{ Before, Target string }

var ErrChanged = errors.New("checkpoint: workspace changed since review")

// The private index captures precisely the paths this writer can replace.
// A normal status comparison alone misses checkpoint exclusions.
func (s *Store) evidence(ctx context.Context, gitDir, cwd, runID string) (Evidence, error) {
	if err := s.stageChanges(ctx, gitDir, cwd); err != nil {
		return Evidence{}, err
	}
	current, err := s.gitOutput(ctx, gitDir, cwd, "write-tree")
	if err != nil {
		return Evidence{}, err
	}
	target, err := s.gitOutput(ctx, gitDir, cwd, "rev-parse", "--verify", "refs/tags/"+tagFor(runID)+"^{tree}")
	if err != nil {
		return Evidence{}, err
	}
	return Evidence{Before: strings.TrimSpace(string(current)), Target: strings.TrimSpace(string(target))}, nil
}
func (s *Store) Review(ctx context.Context, sessionID string, root session.Workspace, runID string) (Evidence, error) {
	gitDir, release, err := s.acquireWorkspace(ctx, sessionID, root)
	if err != nil {
		return Evidence{}, err
	}
	defer release()
	cwd := root.Path()
	if err := s.requireBoundary(ctx, gitDir, cwd, runID); err != nil {
		return Evidence{}, err
	}
	return s.evidence(ctx, gitDir, cwd, runID)
}
