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

func (t treePublisher) prepareFact(p routedProjection) error {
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

func (t treePublisher) publishFact(ctx context.Context, p routedProjection) error {
	if err := t.prepareFact(p); err != nil {
		return err
	}
	if commit := p.commit; commit != nil {
		if commit.endsRoot() {
			t.rootSpec.admission.BeginSettlement()
		}
		write := func() error { return t.publications.events.CommitEvent(ctx, *commit) }
		if err := commitRunBoundary(ctx, commit.SessionID, commit.RunID, write, commit.durability()); err != nil {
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
		if len(commit.ModelInvocations) > 0 || len(commit.ToolInvocations) > 0 {
			t.publications.invalidations.Notify(invalidation.InSession(invalidation.Usage, commit.SessionID, commit.RunID))
		}
		if len(commit.Items) != 0 {
			t.publications.publishView(t.rootSpec.SessionID)
		}
		for _, write := range commit.Items {
			t.publications.previews.settled(commit.SessionID, write.Item().ID())
		}
		if commit.EndsRun() {
			p.route.boundary = boundaryTerminal
			t.owner.recordTerminalRun(*commit.Run)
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
