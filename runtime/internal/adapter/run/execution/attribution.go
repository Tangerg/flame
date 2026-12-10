package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// The model Scope calls is not told which committed Effect it serves, so the
// dispatcher passes the request to the model adapter that attributes the call.
type dispatchRequestKey struct{}

func bindDispatchRequest(next scoperun.Dispatcher) scoperun.Dispatcher {
	return scoperun.DispatcherFunc(func(ctx context.Context, request scoperun.EffectRequest, emit scoperun.DeltaEmitter) (scoperun.Settlement, error) {
		return next.Dispatch(context.WithValue(ctx, dispatchRequestKey{}, request), request, emit)
	})
}

type modelCallSource struct {
	process  scoperun.ProcessID
	effect   scoperun.EffectID
	program  scoperun.ProgramRef
	sequence uint64
}

func (s modelCallSource) valid() bool {
	return s.process.Valid() && s.effect.Valid() && s.effect.Process == s.process && s.program.Valid() && s.sequence > 0
}

func effectInvocationParent(effect scoperun.EffectID) string {
	return "effect:" + scoperun.ComputeDigest([]byte(effect.String())).String()
}

func dispatchedModelCall(ctx context.Context) (modelCallSource, interaction.ModelCallIntent, error) {
	request, exists := ctx.Value(dispatchRequestKey{}).(scoperun.EffectRequest)
	if !exists || !request.Valid() {
		return modelCallSource{}, interaction.ModelCallIntent{}, errors.New("execution: model call requires its committed dispatcher request")
	}
	intent, model, err := interaction.ModelCallFromEffect(request.Effect())
	if err != nil {
		return modelCallSource{}, interaction.ModelCallIntent{}, err
	}
	if !model {
		return modelCallSource{}, interaction.ModelCallIntent{}, errors.New("execution: dispatcher Effect is not a model call")
	}
	return modelCallSource{
		process: request.ID().Process, effect: request.ID(), program: request.ProgramRef(), sequence: intent.Sequence,
	}, intent, nil
}

type toolCallSource struct {
	process  scoperun.ProcessID
	sequence uint64
	index    uint32
}

func (i *interactionSession) toolSource(ctx context.Context, bound toolcontract.Invocation) (interaction.ToolInvocation, toolCallSource, error) {
	history, err := i.committedTree(ctx, i.rootID)
	if err != nil {
		return interaction.ToolInvocation{}, toolCallSource{}, err
	}
	inspection, err := i.logCache.inspect(history)
	if err != nil {
		return interaction.ToolInvocation{}, toolCallSource{}, err
	}
	var invocation interaction.ToolInvocation
	var request scoperun.EffectRequest
	for _, process := range inspection.Processes {
		if _, interactionProcess := i.state.deployments.interactions[process.Program]; !interactionProcess {
			continue
		}
		for _, pending := range process.PendingEffects {
			_, tool, err := interaction.ToolCallFromEffect(pending.Request.Effect())
			if err != nil {
				return invocation, toolCallSource{}, err
			}
			if !tool {
				continue
			}
			candidate, err := interaction.ToolInvocationFromRequest(pending.Request)
			if err != nil {
				return invocation, toolCallSource{}, err
			}
			if candidate.IdempotencyKey() == bound.IdempotencyKey() {
				if invocation.Valid() {
					return invocation, toolCallSource{}, errors.New("execution: Tool idempotency key has multiple pending owners")
				}
				invocation, request = candidate, pending.Request
			}
		}
	}
	if !invocation.Valid() {
		return invocation, toolCallSource{}, errors.New("execution: Tool call has no committed invocation")
	}
	source, _, err := i.toolAttribution(history, request)
	return invocation, source, err
}

// toolAttribution reads the model proposal a committed Tool Effect executes
// from its Program's history projection.
func (i *interactionSession) toolAttribution(history scoperun.Log, request scoperun.EffectRequest) (toolCallSource, corechat.ToolCall, error) {
	program, found := i.state.deployments.interactions[request.ProgramRef()]
	if !found {
		return toolCallSource{}, corechat.ToolCall{}, fmt.Errorf("execution: Tool effect %s has no compiled Program", request.ID())
	}
	attribution, found, err := program.history.ToolAttribution(history, request.ID())
	if err != nil {
		return toolCallSource{}, corechat.ToolCall{}, err
	}
	if !found {
		return toolCallSource{}, corechat.ToolCall{}, fmt.Errorf("execution: missing original Tool effect %s", request.ID())
	}
	source := toolCallSource{
		process: attribution.Reference().Process, sequence: attribution.ModelCallSequence(), index: attribution.ToolCallIndex(),
	}
	return source, attribution.ToolCall(), nil
}
