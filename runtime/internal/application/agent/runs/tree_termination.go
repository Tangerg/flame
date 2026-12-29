package runs

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

type terminationSource interface {
	ToolResultPublications
	OpenItems(context.Context, identity.SessionID) ([]transcript.Item, error)
	ConversationHead(context.Context, identity.SessionID) (chat.Message, int, error)
}

type terminationStore interface {
	terminationSource
	CommitParkedTermination(context.Context, TreeTermination, string) error
}

// TreeTermination ends an entire Run tree outside an executing Segment.
// The replacements follow the tree's postorder, with the root last.
type TreeTermination struct {
	runs          []run.Replacement
	items         []transcript.Replacement
	previousCount int
	messages      []chat.Message
}

func (t activeTree) terminate(
	ctx context.Context, source terminationSource, ending run.Ending, at time.Time,
	work unsettledItems, attempts []OwnedToolAttempt,
) (TreeTermination, error) {
	by := transcript.ResolutionOwnerCancel
	if _, lost := ending.(run.Lost); lost {
		by = transcript.ResolutionOwnerSuperseded
	}
	failures := make(map[identity.ItemID]tool.Failure)
	unanswered := make(map[string]tool.Failure)
	for _, attempt := range attempts {
		failure := unansweredToolCall(ending, attempt.Effect, "the runtime stopped before the call returned")
		failures[attempt.ItemID] = failure
		if attempt.RunID == t.root.ID() {
			unanswered[attempt.SourceCallID] = failure
		}
	}
	items, err := work.withdraw(by, at, failures)
	if err != nil {
		return TreeTermination{}, err
	}
	sessionID := t.root.SessionID()
	newest, count, err := source.ConversationHead(ctx, sessionID)
	if err != nil {
		return TreeTermination{}, fmt.Errorf("runs: read conversation for root %q: %w", t.root.ID(), err)
	}
	change := TreeTermination{items: items, previousCount: count, runs: make([]run.Replacement, 0, len(t.runsByID))}
	if count > 0 {
		change.messages, err = TerminalConversation(ctx, source, sessionID, t.root.ID(), newest, ending, unanswered)
		if err != nil {
			return TreeTermination{}, fmt.Errorf("runs: close conversation for root %q: %w", t.root.ID(), err)
		}
	}
	mark := count + len(change.messages)
	for _, id := range t.topology.Postorder() {
		member := t.runsByID[id]
		replacement, err := member.Replace().Terminate(run.Termination{
			Ending: ending, FinishedAt: at, MessageMark: member.Lineage().MessageMark(mark),
		})
		if err != nil {
			return TreeTermination{}, fmt.Errorf("runs: end run %q: %w", id, err)
		}
		change.runs = append(change.runs, replacement)
	}
	return change, nil
}

func (t TreeTermination) Root() run.Run {
	return t.runs[len(t.runs)-1].State()
}

func (t TreeTermination) RunReplacements() iter.Seq[run.Replacement] {
	return slices.Values(t.runs)
}

func (t TreeTermination) ItemReplacements() iter.Seq[transcript.Replacement] {
	return slices.Values(t.items)
}

func (t TreeTermination) ConversationClosure() (int, []chat.Message) {
	return t.previousCount, cloneCommitMessages(t.messages)
}

// PRAGMA data_version cannot observe a commit through the Runtime's own
// connection. Publish only once the entire tree is durable.
func (t TreeTermination) publish(events invalidation.Publish) {
	root := t.Root()
	id := root.SessionID()
	runIDs := make([]identity.RunID, len(t.runs))
	for i, replacement := range t.runs {
		runIDs[i] = replacement.State().ID()
	}
	slices.SortFunc(runIDs, identity.RunID.Compare)
	notices := []invalidation.Notice{
		invalidation.InSession(invalidation.Runs, id, runIDs...),
		invalidation.InSession(invalidation.Interrupts, id, root.ID()),
		invalidation.InSession(invalidation.Sessions, id),
	}
	if !root.GoalIncarnationID().IsZero() {
		notices = append(notices, invalidation.InSession(invalidation.Goals, id))
	}
	events.Notify(notices...)
}
