package runs

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
)

type treePublisher struct {
	publications *runPublications
	rootSpec     segmentSpec
	owner        *runTreeOwner
}

type routedProjection struct {
	route *executorRoute
	next  *reducer
	reduction
}

func (t treePublisher) prepareFact(p routedProjection, cancellation CancellationID, prior []EventCommit) error {
	if err := p.validateRoute(p.route, t.rootSpec.SessionID); err != nil {
		return err
	}
	commit := p.commit
	if commit == nil {
		return nil
	}
	if commit.endsRoot() {
		commit.ObsoleteCheckpointRootID = p.route.member.MemberID
	}
	if commit.EndsRun() {
		if commit.Run.Canceled() {
			commit.cancellation = cancellation
		}
		t.bindTerminalCancellation(commit)
	}
	t.owner.bindChildCancellationReceipt(commit, prior)
	if commit.CommitID.IsZero() {
		return fmt.Errorf("%w: execution fact has no commit identity", errReducerInvariant)
	}
	if commit.SuspendsRun() {
		return fmt.Errorf("%w: only the tree barrier can suspend a Run", errReducerInvariant)
	}
	if err := commit.Validate(); err != nil {
		return fmt.Errorf("runs: validate execution fact: %w", err)
	}
	return nil
}

func (t treePublisher) publishFact(ctx context.Context, p routedProjection, ending boundaryDurability, cancellation CancellationID) error {
	if err := t.prepareFact(p, cancellation, nil); err != nil {
		return err
	}
	if commit := p.commit; commit != nil {
		durability := commit.durability()
		if ending == retryUntilCommitted {
			durability = retryUntilCommitted
		}
		if commit.endsRoot() {
			t.rootSpec.admission.BeginSettlement()
		}
		write := func() error { return t.publications.events.CommitEvent(ctx, *commit) }
		if err := commitRunBoundary(ctx, commit.SessionID, commit.RunID, write, durability); err != nil {
			return fmt.Errorf("runs: commit execution fact for Run %q: %w", commit.RunID, err)
		}
	}
	t.publishCommitted(p)
	return nil
}

func (t treePublisher) publishCommitted(p routedProjection) {
	p.route.reducer = p.next
	commit := p.commit
	if commit != nil {
		// Item closures precede the terminal Run in both standalone and tree
		// transactions. A parent Item can settle an earlier child cancellation.
		if len(commit.ModelInvocations) > 0 || len(commit.ToolInvocations) > 0 {
			t.publications.invalidations.Notify(invalidation.InSession(invalidation.Usage, commit.SessionID, commit.RunID))
		}
		if len(commit.Items) != 0 {
			t.publications.publishView(t.rootSpec.SessionID)
		}
		for _, write := range commit.Items {
			t.owner.recordChildCancellationItem(p.route.runID, write.Item())
			t.publications.previews.settled(commit.SessionID, write.Item().ID())
		}
		if commit.EndsRun() {
			p.route.boundary = boundaryTerminal
			t.owner.recordTerminalRun(*commit.Run, commit.cancellation)
			t.publications.previews.discard(commit.SessionID, commit.RunID)
		}
	}
	if p.preview != nil {
		t.publications.previews.publish(t.rootSpec.SessionID, p.route.runID, p.route.lineage.IsChild(), *p.preview)
	}
	if p.fileChange != nil {
		t.publications.fileChanges(*p.fileChange)
	}
	if commit != nil && commit.EndsRun() {
		t.publications.publishRunMoved(t.rootSpec.SessionID, p.route.runID)
		if commit.ChargesGoal() {
			t.publications.publishGoalMoved(t.rootSpec.SessionID)
		}
	}
}

func (t treePublisher) bindTerminalCancellation(commit *EventCommit) {
	if commit.cancellation.IsZero() {
		return
	}
	if commit.Run.Lineage().IsChild() {
		commit.winningCancellationKey = t.owner.matchingChildCancellationKey(commit.cancellation, commit.RunID)
		return
	}
	cancellation := t.owner.matchingRootCancellation(commit.cancellation)
	if cancellation == nil || cancellation.receipt == nil {
		return
	}
	commit.winningCancellationKey = cancellation.receipt.Key()
	commit.rootCancellation = &rootCancellationCommit{executor: t.rootSpec.executorRef(), receipt: cancellation.receipt}
}
