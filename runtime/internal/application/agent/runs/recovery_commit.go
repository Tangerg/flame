package runs

import (
	"iter"
	"slices"

	"github.com/Tangerg/flame/sdk/go/identity"
)

type RecoveryCommit struct {
	trees        []recoveryTreeOutcome
	toolAttempts []OwnedToolAttempt
}

type recoveryTreeOutcome interface {
	sessionID() identity.SessionID
}

type preservedRecoveryTree struct {
	session identity.SessionID
}

func (t preservedRecoveryTree) sessionID() identity.SessionID { return t.session }

func (t TreeTermination) sessionID() identity.SessionID { return t.Root().SessionID() }

func (r RecoveryCommit) LostTrees() iter.Seq[TreeTermination] {
	return func(yield func(TreeTermination) bool) {
		for _, tree := range r.trees {
			if lost, ok := tree.(TreeTermination); ok && !yield(lost) {
				return
			}
		}
	}
}

func (r RecoveryCommit) RecoveredSessionIDs() iter.Seq[identity.SessionID] {
	return func(yield func(identity.SessionID) bool) {
		for _, tree := range r.trees {
			if !yield(tree.sessionID()) {
				return
			}
		}
	}
}

// ToolAttempts are the attempts that no process will ever settle.
func (r RecoveryCommit) ToolAttempts() []OwnedToolAttempt {
	return slices.Clone(r.toolAttempts)
}
