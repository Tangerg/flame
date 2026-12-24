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

// UnbornExit is what Git answers with when HEAD names no commit yet.
const UnbornExit = 1

// OutsideWorktree is Git's first answer in a bare repository or in the
// metadata of any repository. It refuses the other questions there.
const OutsideWorktree = "false\n"

// WorktreeAt asks for everything that locates a checkout in one process.
// Without a checkout the Worktree is empty and the Result holds Git's refusal.
func (g Executable) WorktreeAt(ctx context.Context, dir string) (Worktree, Result, error) {
	prefix, env := worktreeInvocation(dir)
	return repositoryQuery{git: g, ctx: ctx, env: env, prefix: prefix}.worktree()
}

func (q repositoryQuery) worktree() (Worktree, Result, error) {
	r, err := q.run(nil, "rev-parse", "--is-inside-work-tree", "--show-toplevel", "--absolute-git-dir", "--path-format=absolute", "--git-common-dir", "--verify", "--quiet", "HEAD")
	if err != nil {
		return Worktree{}, r, err
	}
	answers := 5
	switch r.ExitCode {
	case 0:
	case UnbornExit:
		answers--
	default:
		return Worktree{}, r, nil
	}
	facts, err := Lines(r.Stdout, answers)
	if err != nil {
		return Worktree{}, r, err
	}
	worktree := Worktree{Root: facts[1], WorktreeRefs: WorktreeRefs{GitDir: facts[2], CommonDir: facts[3]}}
	if r.ExitCode == 0 {
		worktree.Commit = facts[4]
	}
	return worktree, r, nil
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
