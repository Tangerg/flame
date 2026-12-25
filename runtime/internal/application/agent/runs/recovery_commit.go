package runs

import (
	"iter"
	"slices"

	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	corechat "github.com/Tangerg/scope/core/chat"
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

type LostTreeRecovery struct {
	runs    []rundomain.Replacement
	items   []transcript.Replacement
	closure recoveryConversationClosure
}

type recoveryConversationClosure struct {
	previousCount int
	messages      []corechat.Message
}

func (t LostTreeRecovery) sessionID() identity.SessionID { return t.Root().SessionID() }

// Replacements follow the validated postorder so dependent Runs retire before
// the root and cleanup uses the same root replacement that storage applies.
func (t LostTreeRecovery) Root() rundomain.Run {
	return t.runs[len(t.runs)-1].State()
}

func (t LostTreeRecovery) RunReplacements() iter.Seq[rundomain.Replacement] {
	return slices.Values(t.runs)
}

func (t LostTreeRecovery) ItemReplacements() iter.Seq[transcript.Replacement] {
	return slices.Values(t.items)
}

func (t LostTreeRecovery) ConversationClosure() (int, []corechat.Message) {
	return t.closure.previousCount, cloneCommitMessages(t.closure.messages)
}

func (r RecoveryCommit) LostTrees() iter.Seq[LostTreeRecovery] {
	return func(yield func(LostTreeRecovery) bool) {
		for _, tree := range r.trees {
			if lost, ok := tree.(LostTreeRecovery); ok && !yield(lost) {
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
