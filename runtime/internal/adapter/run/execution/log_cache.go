package execution

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// A detached log cannot prove a shared prefix. Cache projections only within
// this immutable tree and bind each one to the program that can interpret it.
type executionTree struct {
	head        runs.ExecutionTreeHead
	log         scoperun.Log
	inspection  scoperun.TreeInspection
	mu          sync.Mutex
	projections map[*interaction.HistoryProjector]*interaction.HistoryProjection
}

func inspectExecutionTree(head runs.ExecutionTreeHead, history scoperun.Log) (*executionTree, error) {
	inspection, err := history.Inspect()
	if err != nil {
		return nil, err
	}
	return &executionTree{head: head, log: history, inspection: inspection}, nil
}

func (t *executionTree) extend(head runs.ExecutionTreeHead, batch scoperun.Batch) (*executionTree, error) {
	history := scoperun.Log{Root: t.log.Root, Entries: slices.Concat(t.log.Entries, batch.Entries())}
	return inspectExecutionTree(head, history)
}

func (t *executionTree) projection(program compiledInteraction) (*interaction.HistoryProjection, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if projected := t.projections[program.projector]; projected != nil {
		return projected, nil
	}
	projected, err := program.projector.Project(t.log)
	if err != nil {
		return nil, err
	}
	if t.projections == nil {
		t.projections = make(map[*interaction.HistoryProjector]*interaction.HistoryProjection)
	}
	t.projections[program.projector] = projected
	return projected, nil
}

// Scope and the store each own the records they retain. The slice is private
// to the caller, and the entries have already passed admission or replay.
func ownRecords(entries []scoperun.Entry) error {
	for index, entry := range entries {
		owned, err := entry.Clone()
		if err != nil {
			return err
		}
		entries[index] = owned
	}
	return nil
}

func readExecutionTree(ctx context.Context, store runs.ExecutionTreeStore, head runs.ExecutionTreeHead, root scoperun.ProcessID) (*executionTree, error) {
	encoded, err := store.ReadExecutionEntries(ctx, head, 0)
	if err != nil {
		return nil, err
	}
	entries, err := encoded.Decode()
	if err != nil {
		return nil, err
	}
	history := scoperun.Log{Root: root, Entries: entries}
	if strconv.FormatUint(uint64(history.Epoch()), 10) != head.Writer || uint64(history.Head()) != head.Sequence {
		return nil, errors.New("execution: execution log storage identity mismatch")
	}
	return inspectExecutionTree(head, history)
}

func (i *interactionSession) treeAt(ctx context.Context, head runs.ExecutionTreeHead, root scoperun.ProcessID) (*executionTree, error) {
	cached := i.treeCache.Load()
	if cached != nil && cached.head == head {
		return cached, nil
	}
	tree, err := readExecutionTree(ctx, i.executionTrees, head, root)
	if err != nil {
		return nil, err
	}
	i.treeCache.CompareAndSwap(cached, tree)
	return tree, nil
}

func (i *interactionSession) committedTree(ctx context.Context) (*executionTree, error) {
	root := i.rootID
	head, found, err := i.executionTrees.LoadExecutionTree(ctx, i.start.SessionID, root.String())
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("execution: committed execution tree is missing")
	}
	return i.treeAt(ctx, head, root)
}

func (i *interactionSession) inspectCommittedTree(ctx context.Context) (scoperun.TreeInspection, error) {
	tree, err := i.committedTree(ctx)
	if err != nil {
		return scoperun.TreeInspection{}, err
	}
	return tree.inspection, nil
}
