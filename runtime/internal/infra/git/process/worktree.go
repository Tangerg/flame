package process

import (
	"context"
	"fmt"
	"strings"
)

type Worktree struct {
	WorktreeRefs
	Root string
	// Commit is empty before the first one.
	Commit string
}

// WorktreeAt reads the paths and HEAD together. A bare repository or a
// directory inside Git's metadata has no worktree.
func (e Executable) WorktreeAt(ctx context.Context, dir string) (*Worktree, error) {
	prefix, env := worktreeInvocation(dir)
	return WorktreeQuery{git: e, ctx: ctx, env: env, prefix: prefix}.worktree()
}

func (q WorktreeQuery) worktree() (*Worktree, error) {
	r, err := q.Run(nil, "rev-parse", "--is-inside-work-tree", "--show-toplevel", "--absolute-git-dir", "--path-format=absolute", "--git-common-dir", "--verify", "--quiet", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("git rev-parse: %w", err)
	}
	// Outside a checkout Git answers the first question and refuses the rest.
	if string(r.Stdout) == "false\n" {
		return nil, nil
	}
	const unbornExit = 1
	answers := 5
	switch r.ExitCode {
	case 0:
	case unbornExit:
		answers--
	default:
		return nil, r.ExitError("rev-parse")
	}
	facts, err := Lines(r.Stdout, answers)
	if err != nil {
		return nil, err
	}
	worktree := Worktree{Root: facts[1], WorktreeRefs: WorktreeRefs{GitDir: facts[2], CommonDir: facts[3]}}
	if r.ExitCode == 0 {
		worktree.Commit = facts[4]
	}
	return &worktree, nil
}

// Lines separates the answers of one rev-parse. A line break inside a path
// would pass its rest off as the next answer.
func Lines(output []byte, count int) ([]string, error) {
	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(lines) != count {
		return nil, fmt.Errorf("git: expected %d answers, got %d", count, len(lines))
	}
	return lines, nil
}
