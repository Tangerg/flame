package checkpoint

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
)

func (s *Store) git(ctx context.Context, gitDir, workTree string, args ...string) error {
	_, err := s.gitOutput(ctx, gitDir, workTree, args...)
	return err
}

func (s *Store) gitOutput(ctx context.Context, gitDir, workTree string, args ...string) ([]byte, error) {
	result, err := s.run(ctx, gitDir, workTree, nil, args...)
	if err != nil {
		return nil, err
	}
	return result.Stdout, result.ExitError(args[0])
}

// A fixed identity and disabled signing keep commits independent of the user's
// global Git config. Paths are literal so globs cannot expand the admitted set.
func (s *Store) run(ctx context.Context, gitDir, workTree string, input io.Reader, args ...string) (process.Result, error) {
	environment := []string{
		"GIT_DIR=" + gitDir,
		"GIT_AUTHOR_NAME=flame", "GIT_AUTHOR_EMAIL=flame@localhost",
		"GIT_COMMITTER_NAME=flame", "GIT_COMMITTER_EMAIL=flame@localhost",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_SYSTEM=" + os.DevNull,
		"GIT_LITERAL_PATHSPECS=1",
		"LC_ALL=C", "LANG=C",
	}
	if workTree != "" {
		environment = append(environment, "GIT_WORK_TREE="+workTree)
	}
	result, err := s.backend.Command.Run(ctx, environment, input, args...)
	if err != nil {
		return process.Result{}, fmt.Errorf("checkpoint: git %s: %w", args[0], err)
	}
	return result, nil
}

func (s *Store) hasRevision(ctx context.Context, gitDir, revision string) (bool, error) {
	result, err := s.run(ctx, gitDir, "", nil, "rev-parse", "-q", "--verify", revision)
	if err != nil || result.ExitCode == 1 {
		return false, err
	}
	return result.ExitCode == 0, result.ExitError("rev-parse")
}

const gitPathRecordSeparator = "\x00"

func parsePaths(output []byte) ([]string, error) {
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
