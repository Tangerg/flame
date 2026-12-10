package execution

import (
	"context"
	"errors"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) publishRuntimeFailure(cause error, stopped *scoperun.RuntimeError) error {
	ctx, cancel := i.lifetime.publicationContext(context.Background())
	defer cancel()
	if err := i.engine.Close(ctx); err != nil {
		return err
	}
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return err
	}
	unknown, err := i.pendingExecutionEffects(inspection)
	if err != nil {
		return err
	}
	why := unresolvedCause{
		cause:          run.UnresolvedAtRuntimeFailure,
		reason:         run.Diagnostic(cause),
		fallbackDetail: run.Diagnostic(stopped.Unwrap()),
	}
	for _, owner := range i.runtimeFailureOwners(inspection) {
		member, found := i.executorMemberByProcessID(owner)
		if !found || i.state.projectedDelegate(owner) {
			continue
		}
		end, err := i.runtimeFailureEnd(owner, unknown, why)
		if err != nil {
			return err
		}
		if err := i.commitFact(ctx, member, end); err != nil {
			return err
		}
		i.modelFailures.forget(owner)
	}
	return nil
}

// pendingExecutionEffects observes every Effect the tree has not resolved: those
// its processes still hold and those reaped descendants exited with Unknown.
func (i *interactionSession) pendingExecutionEffects(inspection scoperun.TreeInspection) ([]unresolvedExecutionEffect, error) {
	return i.observeHeldEffects(inspection, func(scoperun.PendingEffect) bool { return true })
}

// unknownExecutionEffects excludes Effects still in flight, which a terminal
// process cannot hold and a running sibling may still settle.
func (i *interactionSession) unknownExecutionEffects(inspection scoperun.TreeInspection) ([]unresolvedExecutionEffect, error) {
	return i.observeHeldEffects(inspection, func(pending scoperun.PendingEffect) bool {
		return pending.Outcome.Status() == scoperun.SettlementStatusUnknown
	})
}

func (i *interactionSession) observeHeldEffects(inspection scoperun.TreeInspection, include func(scoperun.PendingEffect) bool) ([]unresolvedExecutionEffect, error) {
	var held []unresolvedExecutionEffect
	for _, process := range inspection.Processes {
		for _, pending := range slices.Concat(process.PendingEffects, process.ReapedUnknown) {
			if !include(pending) {
				continue
			}
			settled := scoperun.EffectSettled{ID: pending.Request.ID(), Outcome: pending.Outcome, Failure: pending.Failure}
			effect, err := i.observeUnresolvedEffect(pending.Request.ProgramRef(), pending.Request.Effect(), settled)
			if err != nil {
				return nil, err
			}
			held = append(held, effect)
		}
	}
	return held, nil
}

func (i *interactionSession) observeUnresolvedEffect(program scoperun.ProgramRef, effect scoperun.Effect, settled scoperun.EffectSettled) (unresolvedExecutionEffect, error) {
	observation := unresolvedExecutionEffect{id: settled.ID}
	if settled.Failure != nil {
		i.effectFailures.record(settled.ID, errors.New(settled.Failure.Message()))
	}
	if _, known := i.state.deployments.interactions[program]; !known {
		return observation, nil
	}
	_, model, err := interaction.ModelCallFromEffect(effect)
	observation.modelCall = model
	if err != nil || !model || settled.Failure != nil || !settled.Outcome.Valid() {
		return observation, err
	}
	settlement, err := interaction.ModelSettlementFromRecord(settled)
	if err != nil {
		return observation, err
	}
	if settlement.Failure != "" {
		i.effectFailures.record(settled.ID, errors.New(settlement.Failure))
	}
	return observation, nil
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

func (i *interactionSession) runtimeFailureEnd(owner scoperun.ProcessID, unknown []unresolvedExecutionEffect, why unresolvedCause) (runs.SegmentEnded, error) {
	effects, loss, err := i.unresolvedEvidence(owner, unknown, why)
	if err != nil {
		return runs.SegmentEnded{}, err
	}
	var ending run.Ending = run.Failed{Failure: run.Failure{Kind: run.FailureInternal, Detail: why.reason}}
	if loss != "" {
		ending = run.Lost{Loss: run.Loss{Reason: loss, Detail: why.reason}}
	}
	if classified, found := i.modelFailures.lookup(owner); found && i.lifetime.execution.Err() == nil {
		ending = run.Failed{Failure: classified}
	}
	return runs.NewSegmentEnded(ending, 0).WithUnresolvedEffects(effects), nil
}

type unresolvedCause struct {
	cause                  run.UnresolvedCause
	reason, fallbackDetail string
}

type unresolvedExecutionEffect struct {
	id        scoperun.EffectID
	modelCall bool
}

func (i *interactionSession) unresolvedEvidence(owner scoperun.ProcessID, unknown []unresolvedExecutionEffect, why unresolvedCause) ([]run.UnresolvedEffect, run.LossReason, error) {
	var effects []run.UnresolvedEffect
	var loss run.LossReason
	for _, pending := range unknown {
		id := pending.id
		if !owner.Contains(id.Process) {
			continue
		}
		source, owned := i.memberOwner(id.Process)
		// A delegated Run retains its own model evidence while its parent sees subtree uncertainty.
		if !pending.modelCall || !owned || source != owner {
			loss = run.LossUnresolvedEffects
		} else if loss == "" {
			loss = run.LossUnresolvedModelCall
		}
		if !owned || source != owner {
			continue
		}
		observation := i.effectFailures.observation(id)
		if observation.Detail == "" {
			observation.Detail = why.fallbackDetail
		}
		effect, err := run.NewUnresolvedEffect(run.UnresolvedEffectConfig{
			ProcessID: id.Process.String(), EffectID: id.String(), Cause: why.cause,
			Reason: why.reason, Detail: observation.Detail, Output: observation.Output,
		})
		if err != nil {
			return nil, "", err
		}
		effects = append(effects, effect)
	}
	return effects, loss, nil
}
