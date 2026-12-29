package runs

import (
	"iter"
	"slices"
)

type RecoveryCommit struct {
	trees        []TreeTermination
	toolAttempts []OwnedToolAttempt
}

func (r RecoveryCommit) LostTrees() iter.Seq[TreeTermination] {
	return slices.Values(r.trees)
}

// ToolAttempts are the attempts that no process will ever settle.
func (r RecoveryCommit) ToolAttempts() iter.Seq[OwnedToolAttempt] {
	return slices.Values(r.toolAttempts)
}
