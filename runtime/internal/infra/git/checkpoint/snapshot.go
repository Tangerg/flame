package checkpoint

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	frame "github.com/Tangerg/frame/sdk/go"
)

const maxCheckpointFileSize = 2 << 20

const (
	maxCheckpointPaths = 20_000
	maxCheckpointBytes = 512 << 20
)

func (s *Store) Snapshot(ctx context.Context, sessionID string, root session.Workspace, runID string) error {
	gitDir, release, err := s.acquireWorkspace(ctx, sessionID, root)
	if errors.Is(err, errNoWorktree) {
		return nil
	}
	if err != nil {
		return err
	}
	defer release()
	cwd := root.Path()
	if err := s.ensureRepo(ctx, gitDir, cwd); err != nil {
		return err
	}
	if err := s.archiveWorkspace(ctx, gitDir, cwd, "run "+runID); err != nil {
		return err
	}
	if err := s.materializeAlternates(ctx, gitDir); err != nil {
		return err
	}
	return s.git(ctx, gitDir, cwd, "tag", "-f", tagFor(runID))
}

func (s *Store) archiveWorkspace(ctx context.Context, gitDir, cwd, message string) error {
	if err := s.stageChanges(ctx, gitDir, cwd); err != nil {
		return err
	}
	shouldCommit, err := s.shouldCommit(ctx, gitDir, cwd)
	if err != nil || !shouldCommit {
		return err
	}
	return s.git(ctx, gitDir, cwd, "commit", "-q", "--allow-empty", "-m", message)
}

func (s *Store) shouldCommit(ctx context.Context, gitDir, cwd string) (bool, error) {
	hasHead, err := s.hasRevision(ctx, gitDir, "HEAD")
	if err != nil {
		return false, err
	}
	if !hasHead {
		return true, nil
	}
	// Git reports a difference with exit 1. Any other failure must stop the snapshot.
	result, err := s.run(ctx, gitDir, cwd, nil, "diff", "--cached", "--quiet", "HEAD")
	if err != nil {
		return false, err
	}
	if result.ExitCode == 1 {
		return true, nil
	}
	return false, result.ExitError("diff")
}

func (s *Store) stageChanges(ctx context.Context, gitDir, cwd string) error {
	output, err := s.snapshotCandidates(ctx, cwd)
	if err != nil {
		return err
	}
	stage, err := checkpointCandidates(ctx, cwd, output)
	if err != nil {
		return err
	}
	output, err = s.gitOutput(ctx, gitDir, cwd, "ls-files", "-z", "--cached")
	if err != nil {
		return err
	}
	previous, err := parsePaths(output)
	if err != nil {
		return err
	}
	selected := make(map[string]struct{}, len(stage))
	for _, path := range stage {
		selected[path] = struct{}{}
	}
	var untrack []string
	for _, path := range previous {
		if _, present := selected[path]; !present {
			untrack = append(untrack, path)
		}
	}
	if err := s.updateIndex(ctx, gitDir, cwd, "--force-remove", untrack); err != nil {
		return err
	}
	return s.updateIndex(ctx, gitDir, cwd, "--add", stage)
}

func (s *Store) snapshotCandidates(ctx context.Context, cwd string) ([]byte, error) {
	return s.backend.Output(ctx, cwd,
		"ls-files", "-z", "--cached", "--others", "--deduplicate", "--exclude-standard",
		"--exclude=node_modules/", "--exclude=.venv/", "--exclude=venv/", "--exclude=__pycache__/",
		"--exclude=dist/", "--exclude=build/", "--exclude=target/", "--exclude=.next/", "--exclude=.DS_Store",
		// Without the pathspec Git also emits ancestor/sibling index entries.
		"--", ".",
	)
}

func checkpointCandidates(ctx context.Context, cwd string, output []byte) ([]string, error) {
	if bytes.Count(output, []byte{0}) > maxCheckpointPaths {
		return nil, fmt.Errorf("%w: more than %d selected paths", errSnapshotTooLarge, maxCheckpointPaths)
	}
	paths, err := parsePaths(output)
	if err != nil {
		return nil, err
	}
	stage := paths[:0]
	var admittedBytes int64
	for _, p := range paths {
		if err := frame.ContextError(ctx); err != nil {
			return nil, err
		}
		size, admitted, err := candidateSize(cwd, p)
		if err != nil {
			return nil, err
		}
		if !admitted {
			continue
		}
		if size > maxCheckpointBytes-admittedBytes {
			return nil, fmt.Errorf("%w: selected file material exceeds %d bytes", errSnapshotTooLarge, maxCheckpointBytes)
		}
		admittedBytes += size
		stage = append(stage, p)
	}
	return stage, nil
}

func candidateSize(cwd, path string) (int64, bool, error) {
	info, err := os.Lstat(filepath.Join(cwd, path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("checkpoint: inspect %q: %w", path, err)
	}
	if !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		return 0, false, nil
	}
	if info.Size() > maxCheckpointFileSize {
		return 0, false, nil
	}
	return info.Size(), true, nil
}

func (s *Store) updateIndex(ctx context.Context, gitDir, cwd, action string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	input := strings.NewReader(strings.Join(paths, gitPathRecordSeparator) + gitPathRecordSeparator)
	result, err := s.run(ctx, gitDir, cwd, input, "update-index", action, "-z", "--stdin")
	if err != nil {
		return err
	}
	return result.ExitError("update-index")
}
