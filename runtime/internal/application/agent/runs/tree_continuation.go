package runs

import (
	"iter"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// The postorder selects the Runs that continue. A canceled subtree may
// still be present in history, but its members no longer own routes.
type continuationMembers struct {
	postorder []Continuation
	runs      map[identity.RunID]run.Run
}

func (m continuationMembers) Root() run.Run {
	return m.runs[m.postorder[len(m.postorder)-1].RunID]
}

// Members borrows the bindings for the duration of execution preparation.
func (m continuationMembers) Members() iter.Seq2[Continuation, run.Run] {
	return func(yield func(Continuation, run.Run) bool) {
		for _, member := range m.postorder {
			if !yield(member, m.runs[member.RunID]) {
				return
			}
		}
	}
}

type treeContinuation struct {
	continuationMembers
	recoveredTools []RecoveredTool
	answered       []OpenInterrupt
	items          map[identity.ItemID]transcript.Item
}

func runByID(values []run.Run, id identity.RunID) (run.Run, bool) {
	for _, value := range values {
		if value.ID() == id {
			return value, true
		}
	}
	return run.Run{}, false
}
