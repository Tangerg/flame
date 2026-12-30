package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// executionTree is one committed position of the tree: the segment recovery
// starts from and what it says about every process. The store owns the entries
// before that segment.
type executionTree struct {
	head       runs.ExecutionTreeHead
	segment    scoperun.Log
	inspection scoperun.TreeInspection
}

func newExecutionTree(head runs.ExecutionTreeHead, history scoperun.Log) (*executionTree, error) {
	for index, entry := range slices.Backward(history.Entries) {
		if _, checkpoint := entry.Record.(scoperun.Checkpoint); checkpoint && index > 0 {
			history.Entries = slices.Clone(history.Entries[index:])
			break
		}
	}
	inspection, err := history.Inspect()
	if err != nil {
		return nil, err
	}
	return &executionTree{head: head, segment: history, inspection: inspection}, nil
}

func (t *executionTree) advance(head runs.ExecutionTreeHead, entries []scoperun.Entry) (treeChange, error) {
	after, err := newExecutionTree(head, scoperun.Log{Root: t.segment.Root, Entries: slices.Concat(t.segment.Entries, entries)})
	if err != nil {
		return treeChange{}, err
	}
	return treeChange{before: t, after: after, entries: entries}, nil
}

// A treeChange pairs a pending batch with the two positions it connects.
type treeChange struct {
	before, after *executionTree
	entries       []scoperun.Entry
}

func (c treeChange) records[R scoperun.Record]() []R {
	var records []R
	for _, entry := range c.entries {
		if record, ok := entry.Record.(R); ok {
			records = append(records, record)
		}
	}
	return records
}

type settledEffect struct {
	request scoperun.EffectRequest
	outcome scoperun.Settlement
}

func (c treeChange) settledEffects() ([]settledEffect, error) {
	var settled []settledEffect
	for _, record := range c.records[scoperun.EffectSettled]() {
		process, _ := c.before.inspection.Process(record.ID.Process)
		index := slices.IndexFunc(process.PendingEffects, func(pending scoperun.PendingEffect) bool {
			return pending.Request.ID() == record.ID
		})
		if index < 0 {
			return nil, fmt.Errorf("execution: settled effect %s was not pending", record.ID)
		}
		settled = append(settled, settledEffect{request: process.PendingEffects[index].Request, outcome: record.Outcome})
	}
	return settled, nil
}

// Projecting the answers of a delegate needs the original start. After a
// checkpoint the store still has that prefix, but not this pending batch.
func (c treeChange) history(ctx context.Context, store runs.ExecutionTreeStore) (scoperun.Log, error) {
	if c.after.segment.Complete() {
		return c.after.segment, nil
	}
	history, err := readExecutionHistory(ctx, store, c.before.head, c.before.segment.Root)
	if err != nil {
		return scoperun.Log{}, err
	}
	history.Entries = append(history.Entries, c.entries...)
	return history, nil
}

// readExecutionHistory reads the complete log a head names.
func readExecutionHistory(ctx context.Context, store runs.ExecutionTreeStore, head runs.ExecutionTreeHead, root scoperun.ProcessID) (scoperun.Log, error) {
	encoded, err := store.ReadExecutionEntries(ctx, head, 0)
	if err != nil {
		return scoperun.Log{}, err
	}
	entries, err := encoded.Decode()
	if err != nil {
		return scoperun.Log{}, err
	}
	history := scoperun.Log{Root: root, Entries: entries}
	if history.Epoch() != head.Epoch || history.Head() != head.Position {
		return scoperun.Log{}, errors.New("execution: log storage identity mismatch")
	}
	return history, nil
}

func readExecutionTree(ctx context.Context, store runs.ExecutionTreeStore, head runs.ExecutionTreeHead, root scoperun.ProcessID) (*executionTree, error) {
	history, err := readExecutionHistory(ctx, store, head, root)
	if err != nil {
		return nil, err
	}
	return newExecutionTree(head, history)
}

// treeAt returns the tree at a stored head. The latest change holds both sides
// of a commit in flight, so a reader finds its position whether or not that
// commit has reached the store.
func (i *interactionSession) treeAt(ctx context.Context, head runs.ExecutionTreeHead, root scoperun.ProcessID) (*executionTree, error) {
	latest := i.latestChange.Load()
	if latest != nil {
		for _, tree := range [...]*executionTree{latest.after, latest.before} {
			if tree != nil && tree.head == head {
				return tree, nil
			}
		}
	}
	tree, err := readExecutionTree(ctx, i.executionTrees, head, root)
	if err != nil {
		return nil, err
	}
	i.latestChange.CompareAndSwap(latest, &treeChange{after: tree})
	return tree, nil
}

func (i *interactionSession) committedTree(ctx context.Context) (*executionTree, error) {
	head, found, err := i.executionTrees.LoadExecutionTree(ctx, i.start.RunID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("execution: committed execution tree is missing")
	}
	return i.treeAt(ctx, head, i.rootID)
}

func (i *interactionSession) inspectCommittedTree(ctx context.Context) (scoperun.TreeInspection, error) {
	tree, err := i.committedTree(ctx)
	if err != nil {
		return scoperun.TreeInspection{}, err
	}
	return tree.inspection, nil
}
