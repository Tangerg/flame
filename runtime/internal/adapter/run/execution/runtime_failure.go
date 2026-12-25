package execution

import (
	"context"
	"errors"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// writerFailed reports whether this session's writer stopped before its tree exited.
func writerFailed(cause error) bool {
	_, stopped := errors.AsType[*scoperun.WriterError](cause)
	return stopped || treeTakenOver(cause)
}

// publishRuntimeFailure ends every open member from what the log proves, because
// no further append can.
func (i *interactionSession) publishRuntimeFailure(cause error) error {
	ctx, cancel := i.lifetime.publicationContext(context.Background())
	defer cancel()
	if err := i.engine.Close(ctx); err != nil {
		return err
	}
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return err
	}
	unknown, err := i.unknownToolCalls(inspection)
	if err != nil {
		return err
	}
	for _, owner := range i.runtimeFailureOwners(inspection) {
		member, found := i.executorMemberByProcessID(owner)
		if !found || i.state.projectedDelegate(owner) {
			continue
		}
		failure, classified := i.modelFailures.lookup(owner)
		if !classified || i.lifetime.execution.Err() != nil {
			failure = run.Failure{Kind: run.FailureInternal, Detail: run.Diagnostic(cause)}
		}
		if err := i.commitFact(ctx, member, runs.NewSegmentEnded(run.Failed{Failure: failure}, 0).WithUnknownCalls(unknown)); err != nil {
			return err
		}
		i.modelFailures.forget(owner)
	}
	return nil
}

func (i *interactionSession) runtimeFailureOwners(inspection scoperun.TreeInspection) []scoperun.ProcessID {
	seen := make(map[scoperun.ProcessID]bool)
	var owners []scoperun.ProcessID
	for _, process := range inspection.Processes {
		if owner, found := i.memberOwner(process.ID); found && !seen[owner] {
			seen[owner] = true
			owners = append(owners, owner)
		}
	}
	slices.SortFunc(owners, func(a, b scoperun.ProcessID) int { return int(b.Depth()) - int(a.Depth()) })
	return owners
}
