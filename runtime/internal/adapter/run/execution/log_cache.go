package execution

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// The log prefix and its inspection stay together for the lifetime of a
// reader. Only one successor may reuse the Fold and the spare slice capacity.
type executionTree struct {
	head         runs.ExecutionTreeHead
	log          scoperun.Log
	inspection   scoperun.TreeInspection
	continuation atomic.Pointer[scoperun.Fold]
}

func foldExecutionTree(head runs.ExecutionTreeHead, history scoperun.Log, fold *scoperun.Fold) (*executionTree, error) {
	if err := fold.Advance(history, nil); err != nil {
		return nil, err
	}
	inspection, err := fold.Inspect()
	if err != nil {
		return nil, err
	}
	tree := &executionTree{head: head, log: history, inspection: inspection}
	tree.continuation.Store(fold)
	return tree, nil
}

func (t *executionTree) extend(head runs.ExecutionTreeHead, batch scoperun.Batch) (*executionTree, error) {
	entries := batch.Entries()
	history := t.log
	fold := t.continuation.Swap(nil)
	if fold == nil {
		// Another append took the Fold, possibly for a commit that failed.
		// Rebuild from the immutable prefix without writing into its tail.
		history.Entries = slices.Clip(history.Entries)
		fold = new(scoperun.Fold)
	}
	history.Entries = append(history.Entries, entries...)
	return foldExecutionTree(head, history, fold)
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
	return foldExecutionTree(head, history, new(scoperun.Fold))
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
