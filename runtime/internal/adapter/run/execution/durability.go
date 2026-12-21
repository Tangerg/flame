package execution

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) Append(ctx context.Context, batch scoperun.Batch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	head, found, err := i.executionTrees.LoadExecutionTree(ctx, i.start.SessionID, batch.Root().String())
	if err != nil {
		return err
	}
	base := &executionTree{log: scoperun.Log{Root: batch.Root()}}
	if found {
		base, err = i.treeAt(ctx, head, batch.Root())
		if err != nil {
			return err
		}
	}
	history := base.log
	var existing runs.ExecutionEntries
	if batch.After() < history.Head() && batch.Head() <= history.Head() {
		existing, err = i.executionTrees.ReadExecutionEntries(ctx, head, batch.After())
		if err != nil {
			return err
		}
		existing = existing[:batch.Head()-batch.After()]
	}
	_, retry, err := batch.Admit(history.Epoch(), history.Head(), existing)
	if err != nil || retry {
		return err
	}
	update, err := runs.NewExecutionTreeUpdate(i.start.SessionID, head, batch)
	if err != nil {
		return err
	}
	next, err := base.extend(update.Head(), batch)
	if err != nil {
		return err
	}
	records := make([]scoperun.Record, 0, batch.Head()-batch.After())
	for _, entry := range next.log.Entries[batch.After():] {
		records = append(records, entry.Record)
	}
	if err := i.commitTree(ctx, next, update, records); err != nil {
		return err
	}
	i.treeCache.Store(next)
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
	history := tree.log
	for index := len(history.Entries) - 1; index >= 0; index-- {
		if _, checkpoint := history.Entries[index].Record.(scoperun.Checkpoint); checkpoint {
			history.Entries = history.Entries[index:]
			break
		}
	}
	history.Entries = slices.Clone(history.Entries)
	if err := ownRecords(history.Entries); err != nil {
		return scoperun.Log{}, false, err
	}
	return history, true, nil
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
		if !found || uint64(after) >= head.Sequence {
			return
		}
		cached := i.treeCache.Load()
		shared := cached != nil && cached.head == head
		var entries []scoperun.Entry
		if shared {
			entries = cached.log.Entries[after:]
		} else {
			var encoded runs.ExecutionEntries
			encoded, err = i.executionTrees.ReadExecutionEntries(ctx, head, after)
			if err == nil {
				entries, err = encoded.Decode()
			}
			if err != nil {
				yield(scoperun.Entry{}, err)
				return
			}
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				yield(scoperun.Entry{}, err)
				return
			}
			if shared {
				entry, err = entry.Clone()
				if err != nil {
					yield(scoperun.Entry{}, err)
					return
				}
			}
			if !yield(entry, nil) {
				return
			}
		}
	}
}

// A storage deadline must not abandon a receipt that can still commit.
func (i *interactionSession) commitTree(ctx context.Context, tree *executionTree, update runs.ExecutionTreeUpdate, records []scoperun.Record) error {
	ctx, cancel := i.lifetime.publicationContext(ctx)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	rounds, err := i.changedToolResults(tree, records)
	if err != nil {
		return err
	}
	children, err := i.childPublications(records)
	if err != nil {
		return err
	}
	i.state.mu.Lock()
	hasChildren := len(i.state.delegateChildren) > 0
	contextAdvances := (len(i.state.pendingInputs) > 0 || i.state.deployments.hasToolReceipts()) && i.state.boundary != interactionBoundaryAccepted
	i.state.mu.Unlock()
	acceptances, err := i.admittedSteers(tree.log.Root, records)
	if err != nil {
		return err
	}
	if hasChildren {
		i.delegateSettlement.Lock()
		defer i.delegateSettlement.Unlock()
	}
	settled := settledTree{fact: runs.ExecutionTreeSettled{Update: update, Children: children, InputAcceptances: acceptances}}
	if i.state.observerAttached() {
		if err := i.observeSettlement(ctx, tree, records, rounds, contextAdvances, &settled); err != nil {
			return err
		}
	}
	if err := orderExecutionFacts(settled.fact.Facts); err != nil {
		return err
	}
	if err := i.persistSettledTree(ctx, settled.fact); err != nil {
		return fmt.Errorf("execution: commit execution tree: %w", scopeCommitConflict(err))
	}
	i.publishChildBindings(settled.fact.Children)
	for _, child := range settled.terminalChildren {
		child.mu.Lock()
		child.segmentProjected = true
		child.mu.Unlock()
		i.modelFailures.forget(child.childProcessID)
	}
	i.retirePublishedToolMetadata(settled.retired)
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
	retired          []runs.InvocationID
}

func (i *interactionSession) observeSettlement(ctx context.Context, tree *executionTree, records []scoperun.Record, rounds []interaction.RoundResults, contextAdvances bool, settled *settledTree) error {
	if contextAdvances {
		checkpoint, err := i.executorCheckpoint(tree.inspection)
		if err != nil {
			return err
		}
		settled.fact.Context = &checkpoint
	}
	if containsProcessExit(records) {
		facts, children, err := i.terminalFacts(tree, records)
		if err != nil {
			return err
		}
		settled.fact.Facts, settled.terminalChildren = facts, children
	}
	retired, err := i.projectSettledToolResults(ctx, tree.log, rounds, &settled.fact)
	if err != nil {
		return err
	}
	settled.retired = retired
	return nil
}

func scopeCommitConflict(err error) error {
	switch {
	case errors.Is(err, runs.ErrExecutionTreeCommitConflict):
		return errors.Join(scoperun.ErrCommitConflict, err)
	case errors.Is(err, runs.ErrExecutionTreeWriterConflict):
		return errors.Join(scoperun.ErrEpochConflict, err)
	default:
		return err
	}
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

func containsProcessExit(records []scoperun.Record) bool {
	for _, record := range records {
		if _, exited := record.(scoperun.Exited); exited {
			return true
		}
	}
	return false
}

func (i *interactionSession) projectSettledToolResults(ctx context.Context, tree scoperun.Log, rounds []interaction.RoundResults, fact *runs.ExecutionTreeSettled) ([]runs.InvocationID, error) {
	if len(rounds) == 0 {
		return nil, nil
	}
	// Scope also records results inside canceled subtrees. Their product
	// members have closed, but the surviving caller still needs its result.
	closed := i.retiredSubtrees()
	var retired []runs.InvocationID
	for _, round := range rounds {
		if closed.contains(round.ProcessID()) {
			continue
		}
		projections, roundRetired, err := i.projectSettledRound(ctx, tree, round, fact)
		if err != nil {
			return nil, err
		}
		retired = append(retired, roundRetired...)
		if len(projections) > 0 && round.Complete() {
			last := &projections[len(projections)-1]
			for _, entry := range round.Entries() {
				last.committed.RoundResults = append(last.committed.RoundResults, entry.Result.Clone())
			}
		}
		for _, projection := range projections {
			fact.Facts = append(fact.Facts, projection.event())
		}
	}
	return retired, nil
}

func (i *interactionSession) projectSettledRound(ctx context.Context, tree scoperun.Log, round interaction.RoundResults, fact *runs.ExecutionTreeSettled) ([]toolResultFact, []runs.InvocationID, error) {
	var projections []toolResultFact
	var retired []runs.InvocationID
	for _, entry := range round.Entries() {
		projection, id, err := i.pendingToolResult(ctx, round.ProcessID(), round.ModelCallSequence(), entry)
		if err != nil {
			return nil, nil, err
		}
		retired = append(retired, id)
		if projection == nil {
			continue
		}
		failedChild, failed, err := i.failedChildPublication(tree, round.ProcessID(), round.ModelCallSequence(), entry.Call)
		if err != nil {
			return nil, nil, err
		}
		if failed {
			fact.Children = append(fact.Children, failedChild)
		}
		projections = append(projections, *projection)
	}
	return projections, retired, nil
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

func (i *interactionSession) toolResultsChanged(tree *executionTree, records []scoperun.Record) (bool, error) {
	for _, record := range records {
		switch record := record.(type) {
		case scoperun.Exited:
			return true, nil
		case scoperun.EffectSettled:
			if record.Outcome.Status() != scoperun.SettlementStatusSucceeded {
				continue
			}
			start, found := capturedStart(tree.log, record.ID.Process)
			if !found {
				continue
			}
			program, owned := i.state.deployments.interactions[start.Program]
			if !owned {
				continue
			}
			projected, err := tree.projection(program)
			if err != nil {
				return false, err
			}
			if _, tool := projected.ToolAttribution(record.ID); tool {
				return true, nil
			}
		}
	}
	return false, nil
}

func processStarts(history scoperun.Log) iter.Seq[scoperun.ProcessStart] {
	return func(yield func(scoperun.ProcessStart) bool) {
		for index, entry := range history.Entries {
			if start, ok := entry.Start(); ok {
				if !yield(start) {
					return
				}
			} else if checkpoint, ok := entry.Record.(scoperun.Checkpoint); index == 0 && ok {
				for _, process := range checkpoint.Processes {
					start := process.Started
					if !yield(scoperun.ProcessStart{Process: start.Process, Program: start.Program, At: start.At}) {
						return
					}
				}
			}
		}
	}
}

func capturedStart(history scoperun.Log, process scoperun.ProcessID) (scoperun.ProcessStart, bool) {
	for start := range processStarts(history) {
		if start.Process == process {
			return start, true
		}
	}
	return scoperun.ProcessStart{}, false
}

func (i *interactionSession) changedToolResults(tree *executionTree, records []scoperun.Record) ([]interaction.RoundResults, error) {
	changed, err := i.toolResultsChanged(tree, records)
	if err != nil || !changed {
		return nil, err
	}
	return i.settledToolResults(tree)
}

func (i *interactionSession) settledToolResults(tree *executionTree) ([]interaction.RoundResults, error) {
	started := make(map[scoperun.ProgramRef]struct{})
	for start := range processStarts(tree.log) {
		started[start.Program] = struct{}{}
	}
	var results []interaction.RoundResults
	for reference := range started {
		program, found := i.state.deployments.interactions[reference]
		if !found {
			continue
		}
		projected, err := tree.projection(program)
		if err != nil {
			return nil, err
		}
		results = append(results, projected.SettledResults()...)
	}
	return results, nil
}
