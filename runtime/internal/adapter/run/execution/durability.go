package execution

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) Append(ctx context.Context, batch scoperun.Batch) error {
	err := i.appendBatch(ctx, batch)
	if treeTakenOver(err) {
		i.lifetime.stopWriting(err)
	}
	return err
}

func (i *interactionSession) appendBatch(ctx context.Context, batch scoperun.Batch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root := batch.Root()
	head, found, err := i.executionTrees.LoadExecutionTree(ctx, i.start.SessionID, root.String())
	if err != nil {
		return err
	}
	before := &executionTree{segment: scoperun.Log{Root: root}}
	if found {
		before, err = i.treeAt(ctx, head, root)
		if err != nil {
			return err
		}
	}
	var existing runs.ExecutionEntries
	if batch.Head() <= before.segment.Head() {
		existing, err = i.executionTrees.ReadExecutionEntries(ctx, head, batch.After())
		if err != nil {
			return err
		}
		existing = existing[:batch.Head()-batch.After()]
	}
	retry, err := batch.Admit(before.segment.Epoch(), before.segment.Head(), existing)
	if err != nil || retry {
		return err
	}
	update, err := runs.NewExecutionTreeUpdate(i.start.SessionID, head, batch)
	if err != nil {
		return err
	}
	change, err := before.advance(update.Head(), batch.Entries())
	if err != nil {
		return err
	}
	i.latestChange.Store(&change)
	if err := i.commitTree(ctx, update, change); err != nil {
		return err
	}
	i.lifetime.wakeState()
	i.lifetime.wakeUnknown()
	return nil
}

func (i *interactionSession) Load(ctx context.Context, root scoperun.ProcessID) (scoperun.Log, bool, error) {
	if err := ctx.Err(); err != nil {
		return scoperun.Log{}, false, err
	}
	if !root.IsRoot() {
		return scoperun.Log{}, false, scoperun.ErrInvalidIdentity
	}
	head, found, err := i.executionTrees.LoadExecutionTree(ctx, i.start.SessionID, root.String())
	if err != nil || !found {
		return scoperun.Log{}, found, err
	}
	i.state.mu.Lock()
	expected := i.state.restoreHead
	i.state.mu.Unlock()
	if expected.CommitID != "" && expected != head {
		return scoperun.Log{}, false, scoperun.ErrEpochConflict
	}
	tree, err := i.treeAt(ctx, head, root)
	if err != nil {
		return scoperun.Log{}, false, err
	}
	segment, err := tree.segment.Clone()
	return segment, err == nil, err
}

func (i *interactionSession) Read(ctx context.Context, root scoperun.ProcessID, after scoperun.LSN) iter.Seq2[scoperun.Entry, error] {
	return func(yield func(scoperun.Entry, error) bool) {
		if !root.IsRoot() {
			yield(scoperun.Entry{}, scoperun.ErrInvalidIdentity)
			return
		}
		head, found, err := i.executionTrees.LoadExecutionTree(ctx, i.start.SessionID, root.String())
		if err != nil {
			yield(scoperun.Entry{}, err)
			return
		}
		if !found {
			return
		}
		encoded, err := i.executionTrees.ReadExecutionEntries(ctx, head, after)
		if err != nil {
			yield(scoperun.Entry{}, err)
			return
		}
		for _, stored := range encoded {
			entry, err := stored.Decode()
			if err == nil {
				err = ctx.Err()
			}
			if !yield(entry, err) || err != nil {
				return
			}
		}
	}
}

// A storage deadline must not abandon a receipt that can still commit.
func (i *interactionSession) commitTree(ctx context.Context, update runs.ExecutionTreeUpdate, change treeChange) error {
	ctx, cancel := i.lifetime.publicationContext(ctx)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	settled := settledTree{fact: runs.ExecutionTreeSettled{Update: update}}
	var err error
	settled.fact.Children, err = i.startedChildren(change)
	if err != nil {
		return err
	}
	settled.fact.InputAcceptances, err = i.admittedSteers(change)
	if err != nil {
		return err
	}
	i.state.mu.Lock()
	hasChildren := len(i.state.delegateChildren) > 0
	contextAdvances := (len(i.state.pendingInputs) > 0 || i.state.deployments.hasToolReceipts()) && i.state.boundary != interactionBoundaryAccepted
	i.state.mu.Unlock()
	if hasChildren {
		i.delegateSettlement.Lock()
		defer i.delegateSettlement.Unlock()
	}
	if i.state.observerAttached() {
		if err := i.observeSettlement(ctx, change, contextAdvances, &settled); err != nil {
			return err
		}
	}
	if err := orderExecutionFacts(settled.fact.Facts); err != nil {
		return err
	}
	if err := i.persistSettledTree(ctx, settled.fact); err != nil {
		return fmt.Errorf("execution: commit execution tree: %w", scopeCommitConflict(err))
	}
	i.bindStartedChildren(change)
	for _, child := range settled.terminalChildren {
		child.mu.Lock()
		child.segmentProjected = true
		child.mu.Unlock()
		i.modelFailures.forget(child.childProcessID)
	}
	i.retirePublishedToolMetadata(settled.fact.Facts)
	return nil
}

func (i *interactionSession) persistSettledTree(ctx context.Context, fact runs.ExecutionTreeSettled) error {
	if fact.AdvancesHeadOnly() {
		return i.saveExecutionTree(ctx, fact.Update)
	}
	return i.commitFact(ctx, runs.ExecutorMember{MemberID: fact.Update.Head().RootID}, fact)
}

type settledTree struct {
	fact             runs.ExecutionTreeSettled
	terminalChildren []*managedDelegateCall
}

func (i *interactionSession) observeSettlement(ctx context.Context, change treeChange, contextAdvances bool, settled *settledTree) error {
	if contextAdvances {
		checkpoint, err := i.executorCheckpoint(change.after.inspection)
		if err != nil {
			return err
		}
		settled.fact.Context = &checkpoint
	}
	facts, children, err := i.terminalFacts(change)
	if err != nil {
		return err
	}
	settled.fact.Facts, settled.terminalChildren = facts, children
	calls, aborted, err := i.settledCalls(ctx, change)
	if err != nil {
		return err
	}
	settled.fact.Children = append(settled.fact.Children, aborted...)
	for _, call := range calls {
		member, result, err := i.toolResult(call)
		if err != nil {
			return err
		}
		settled.fact.Facts = append(settled.fact.Facts, runs.ExecutorEvent{Member: member, Payload: result})
	}
	return nil
}

func scopeCommitConflict(err error) error {
	switch {
	case errors.Is(err, runs.ErrExecutionTreeCommitConflict):
		return errors.Join(scoperun.ErrPositionConflict, err)
	case errors.Is(err, runs.ErrExecutionTreeWriterConflict):
		return errors.Join(scoperun.ErrEpochConflict, err)
	default:
		return err
	}
}

func treeTakenOver(err error) bool {
	return errors.Is(err, scoperun.ErrPositionConflict) || errors.Is(err, scoperun.ErrEpochConflict)
}

// Scope follows the log of a writer that takes the tree over. This session
// answers only for what it wrote, so losing the tree ends the wait.
func (i *interactionSession) awaitExit(ctx context.Context, process *scoperun.Handle[scoperun.Payload]) (scoperun.Result[scoperun.Payload], error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(i.lifetime.writing, cancel)()
	result, err := process.Await(ctx)
	if lost := context.Cause(i.lifetime.writing); lost != nil {
		return scoperun.Result[scoperun.Payload]{}, lost
	}
	return result, err
}

func (i *interactionSession) saveExecutionTree(ctx context.Context, update runs.ExecutionTreeUpdate) error {
	err := i.executionTrees.SaveExecutionTree(ctx, update)
	if err != nil {
		readCtx, stop := i.lifetime.publicationContext(ctx)
		expected := update.Head()
		head, found, readErr := i.executionTrees.LoadExecutionTree(readCtx, expected.SessionID, expected.RootID)
		stop()
		if readErr == nil && found && head == expected {
			err = nil
		} else {
			err = errors.Join(err, readErr)
		}
	}
	return err
}

func orderExecutionFacts(facts []runs.ExecutorEvent) error {
	if len(facts) < 2 {
		return nil
	}
	depths := make(map[string]uint32, len(facts))
	for _, fact := range facts {
		id, err := scoperun.ParseProcessID(fact.Member.MemberID)
		if err != nil {
			return fmt.Errorf("execution: order member facts: %w", err)
		}
		depths[fact.Member.MemberID] = id.Depth()
	}
	// Own results precede the child's terminal, which precedes its parent's result.
	rank := func(fact runs.ExecutorEvent) int {
		if _, result := fact.Payload.(runs.ToolResultCommitted); result {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(facts, func(a, b runs.ExecutorEvent) int {
		if order := cmp.Compare(depths[b.Member.MemberID], depths[a.Member.MemberID]); order != 0 {
			return order
		}
		return rank(a) - rank(b)
	})
	return nil
}
