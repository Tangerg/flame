package runs

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	corechat "github.com/Tangerg/scope/core/chat"
)

type reduction struct {
	Event      ProjectionEvent
	Commit     *EventCommit
	FileChange *workspace.FileChangeNotice
}

type reductionBatch struct {
	events     []reduction
	parkCommit *EventCommit
}

type factReduction struct {
	executionContext     *ExecutorCheckpoint
	resultPublication    *ResultPublication
	toolResults          []corechat.ToolResult
	events               []reduction
	items                []transcript.Item
	parkCommit           *EventCommit
	conversationMessages []corechat.Message
	modelInvocations     []ModelInvocationCommit
	toolInvocations      []ToolInvocationCommit
	progress             *run.Run
}

func (r *reducer) newEventCommit() *EventCommit {
	return &EventCommit{
		RunID: r.cfg.Opened.ID(), SessionID: r.cfg.Opened.SessionID(), SegmentID: r.cfg.Opened.ActiveSegmentID(),
	}
}

func (r *reducer) completedItem(write ItemWrite) reduction {
	commit := r.newEventCommit()
	commit.Items = []ItemWrite{write}
	return reduction{Event: ItemCompleted{Item: write.Item()}, Commit: commit}
}

func (r *reducer) insertItem(item transcript.Item) reduction {
	return r.completedItem(ItemWrite{item: item})
}

func (r *reducer) settleItem(settlement transcript.Replacement, paths []string) reduction {
	reduced := r.completedItem(ItemWrite{settlement: &settlement})
	// Isolated tools mutate their scratch checkout. Only shared workspace changes
	// need a file invalidation after the commit.
	if len(paths) > 0 && !r.cfg.Isolated {
		reduced.FileChange = &workspace.FileChangeNotice{CWD: r.cfg.WorkspaceCWD, Paths: slices.Clone(paths)}
	}
	return reduced
}

func (r *reducer) projectFact(fact factReduction) (reductionBatch, error) {
	batch := reductionBatch{events: r.fenceFinalPlan(fact.events), parkCommit: fact.parkCommit}
	ordinary := len(fact.items) != 0 || fact.resultPublication != nil || fact.executionContext != nil
	observed := len(fact.conversationMessages) != 0 || len(fact.modelInvocations) != 0 || len(fact.toolInvocations) != 0 || fact.progress != nil
	if ordinary || observed {
		if len(batch.events) == 0 || (ordinary && batch.parkCommit != nil) {
			return reductionBatch{}, fmt.Errorf("%w: durable observation has no matching commit boundary", errReducerInvariant)
		}
		commit := batch.parkCommit
		if commit == nil {
			last := &batch.events[len(batch.events)-1]
			if last.Commit == nil {
				last.Commit = r.newEventCommit()
			}
			commit = last.Commit
		}
		commit.Items = append(commit.Items, newItemWrites(fact.items...)...)
		commit.ModelInvocations = append(commit.ModelInvocations, fact.modelInvocations...)
		commit.ToolInvocations = append(commit.ToolInvocations, fact.toolInvocations...)
		commit.ConversationMessages = appendClonedMessages(commit.ConversationMessages, fact.conversationMessages...)
		commit.Progress = fact.progress
		commit.ExecutionContext = fact.executionContext
		commit.ResultPublication = fact.resultPublication
		commit.ToolResults = fact.toolResults
	}
	if err := validateReductionBatch(batch); err != nil {
		return reductionBatch{}, err
	}
	return batch, nil
}

// A late subscriber must see the final Plan before segment.finished. Folding
// the same revision twice preserves its single value.
func (r *reducer) fenceFinalPlan(events []reduction) []reduction {
	if r.plan == nil {
		return events
	}
	for i, event := range events {
		if _, finishing := event.Event.(SegmentFinished); finishing {
			fence := r.plan.clone()
			r.plan = nil
			return slices.Insert(events, i, reduction{Event: fence})
		}
	}
	return events
}
