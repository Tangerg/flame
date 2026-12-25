package execution

import (
	"cmp"
	"context"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func unknownOutcomes(effects []scoperun.PendingEffect) []scoperun.PendingEffect {
	return slices.DeleteFunc(slices.Clone(effects), func(pending scoperun.PendingEffect) bool {
		return pending.Outcome.Status() != scoperun.SettlementStatusUnknown
	})
}

// unresolvedEffects are the Effects a process cannot go on without, because
// nobody knows their outcome. A process that has ended waits for none.
func unresolvedEffects(process scoperun.ProcessInspection) []scoperun.PendingEffect {
	if process.Status.Terminal() || process.Status == scoperun.StatusDraining {
		return nil
	}
	return unknownOutcomes(process.PendingEffects)
}

// unresolvedLoss tells why the tree cannot go on, if it cannot.
func (i *interactionSession) unresolvedLoss(ctx context.Context) (run.Loss, bool, error) {
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return run.Loss{}, false, err
	}
	for _, process := range inspection.Processes {
		for _, pending := range unresolvedEffects(process) {
			loss, err := unknownOutcomeLoss(pending)
			return loss, err == nil, err
		}
	}
	return run.Loss{}, false, nil
}

func unknownOutcomeLoss(pending scoperun.PendingEffect) (run.Loss, error) {
	intent, err := interaction.DecodeDispatchIntent(pending.Request.Effect())
	if err != nil {
		return run.Loss{}, err
	}
	switch intent := intent.(type) {
	case interaction.ToolCallIntent:
		settlement, err := interaction.DecodeToolSettlement(intent.Call, pending.Outcome)
		return run.Loss{Reason: run.LossUnresolvedEffects, Detail: settlement.Diagnostic}, err
	case interaction.ModelCallIntent:
		settlement, err := interaction.DecodeModelSettlement(pending.Outcome)
		return run.Loss{Reason: run.LossUnresolvedModelCall, Detail: settlement.Diagnostic}, err
	default:
		interruption, _ := pending.Outcome.Interruption()
		detail := cmp.Or(interruption.Message(), "the context of a model call was not prepared")
		return run.Loss{Reason: run.LossUnresolvedModelCall, Detail: detail}, nil
	}
}

// unknownToolCalls gives the reason of every Tool call in the tree whose outcome
// nobody knows, by call ID. A parent can reap its child in the append that ends
// it, so a reaped Effect counts like a pending one.
func (i *interactionSession) unknownToolCalls(inspection scoperun.TreeInspection) (map[string]string, error) {
	reasons := make(map[string]string)
	for _, process := range inspection.Processes {
		for _, pending := range unknownOutcomes(slices.Concat(process.PendingEffects, process.ReapedEffects)) {
			invocation, found, err := i.toolInvocation(pending.Request)
			if err != nil {
				return nil, err
			}
			if !found {
				continue
			}
			id, err := toolInvocationID(invocation)
			if err != nil {
				return nil, err
			}
			settlement, err := interaction.DecodeToolSettlement(invocation.ToolCall(), pending.Outcome)
			if err != nil {
				return nil, err
			}
			reasons[id.String()] = settlement.Diagnostic
		}
	}
	return reasons, nil
}
