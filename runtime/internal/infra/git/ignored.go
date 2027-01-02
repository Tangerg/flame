package git

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
)

const (
	workingDirectoryPrefix = "./"
	noIgnoredPaths         = 1
)

func (w Workspace) IgnoredChildren(ctx context.Context, dir string, names []string) (map[string]bool, error) {
	repository, err := w.IsRepo(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !repository {
		return nil, ErrNotRepo
	}
	var input strings.Builder
	for _, name := range names {
		input.WriteString(workingDirectoryPrefix)
		input.WriteString(name)
		input.WriteByte(0)
	}

	// check-ignore treats names such as "cache*" as patterns when matching
	// the index and rejects literal pathspecs. Consult the same private index
	// explicitly so only the named child or its tracked descendants count.
	ignored := make(map[string]bool)
	result, err := w.Command.ObserveWorktree(ctx, dir, func(query process.WorktreeQuery) (process.Result, error) {
		result, err := query.Run(strings.NewReader(input.String()), "check-ignore", "--no-index", "--stdin", "-z")
		if err != nil || result.ExitCode != 0 {
			return result, err
		}
		var candidates []string
		for value := range bytes.SplitSeq(result.Stdout, []byte{0}) {
			if len(value) == 0 {
				continue
			}
			name, ok := strings.CutPrefix(string(value), workingDirectoryPrefix)
			if !ok {
				return process.Result{}, fmt.Errorf("git check-ignore: unqualified path %q", value)
			}
			ignored[name] = true
			candidates = append(candidates, name)
		}
		// ls-files takes pathspecs in argv. Keep batches below the OS argument
		// budget even when a page contains thousands of long names.
		const batchSize = 256
		for batch := range slices.Chunk(candidates, batchSize) {
			args := append([]string{"--literal-pathspecs", "ls-files", "--cached", "-z", "--"}, batch...)
			tracked, err := query.Run(nil, args...)
			output, err := readCommandOutput([]string{"ls-files"}, tracked, err, 0)
			if err != nil {
				return process.Result{}, err
			}
			for entry := range bytes.SplitSeq(output, []byte{0}) {
				for name := string(entry); name != "" && name != "."; name = path.Dir(name) {
					delete(ignored, name)
				}
			}
		}
		return process.Result{}, nil
	})
	if _, err := readCommandOutput([]string{"check-ignore"}, result, err, noIgnoredPaths); err != nil {
		return nil, err
	}
	return ignored, nil
}
