package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

const steerMetadataKey = "flame.execution.steer"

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

type preparedModelReference struct {
	Process  scoperun.ProcessID `json:"process"`
	Effect   scoperun.EffectID  `json:"effect"`
	Sequence uint64             `json:"sequence"`
}

func effectInvocationParent(effect scoperun.EffectID) string {
	return "effect:" + scoperun.ComputeDigest([]byte(effect.String())).String()
}

func (r preparedModelReference) valid() bool {
	return r.Process.Valid() && r.Effect.Valid() && r.Effect.Process == r.Process && r.Sequence > 0
}

func withoutExecutionMetadata(messages []corechat.Message) []corechat.Message {
	messages = cloneChatMessages(messages)
	for index := range messages {
		delete(messages[index].Metadata, steerMetadataKey)
		if len(messages[index].Metadata) == 0 {
			messages[index].Metadata = nil
		}
	}
	return messages
}

func dispatchedModelCall(ctx context.Context) (modelCallSource, *corechat.Request, error) {
	request, exists := ctx.Value(dispatchRequestKey{}).(scoperun.EffectRequest)
	if !exists || !request.Valid() {
		return modelCallSource{}, nil, errors.New("execution: model call requires its committed dispatcher request")
	}
	intent, model, err := interaction.ModelCallFromEffect(request.Effect())
	if err != nil {
		return modelCallSource{}, nil, err
	}
	if !model {
		return modelCallSource{}, nil, errors.New("execution: dispatcher Effect is not a model call")
	}
	return modelCallSource{
		process: request.ID().Process, effect: request.ID(), program: request.ProgramRef(), sequence: intent.Sequence,
	}, intent.Request, nil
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
				invocation = candidate
			}
		}
	}
	if !invocation.Valid() {
		return invocation, toolCallSource{}, errors.New("execution: Tool call has no committed invocation")
	}
	source, err := toolProposalSource(history, invocation.Reference(), invocation.ToolCall())
	return invocation, source, err
}

func toolProposalSource(history scoperun.Log, reference scoperun.EffectID, call corechat.ToolCall) (toolCallSource, error) {
	scan := proposalScan{reference: reference, settlements: make(map[scoperun.EffectID]scoperun.EffectSettled)}
	for _, entry := range slices.Backward(history.Entries) {
		switch record := entry.Record.(type) {
		case scoperun.EffectSettled:
			scan.observeSettlement(record)
		case scoperun.Stepped:
			source, found, err := scan.proposal(record, call)
			if err != nil || found {
				return source, err
			}
		}
	}
	return toolCallSource{}, fmt.Errorf("execution: missing original Tool effect %s", reference)
}

// The scan walks history backwards: settlements are seen before the Step that
// declared them, and only the model call preceding the Tool effect proposed it.
type proposalScan struct {
	reference      scoperun.EffectID
	foundReference bool
	settlements    map[scoperun.EffectID]scoperun.EffectSettled
}

func (s *proposalScan) observeSettlement(record scoperun.EffectSettled) {
	if s.foundReference && record.ID.Process == s.reference.Process {
		s.settlements[record.ID] = record
	}
}

func (s *proposalScan) proposal(record scoperun.Stepped, call corechat.ToolCall) (toolCallSource, bool, error) {
	for _, declared := range slices.Backward(record.Intents()) {
		if declared.ID == s.reference {
			s.foundReference = true
			continue
		}
		if !s.foundReference || declared.ID.Process != s.reference.Process {
			continue
		}
		intent, model, err := interaction.ModelCallFromEffect(declared.Effect)
		if err != nil {
			return toolCallSource{}, false, err
		}
		if !model {
			continue
		}
		settled, err := interaction.ModelSettlementFromRecord(s.settlements[declared.ID])
		if err != nil {
			return toolCallSource{}, false, err
		}
		source, err := proposalCallSource(s.reference.Process, intent.Sequence, settled.Response, call)
		return source, true, err
	}
	return toolCallSource{}, false, nil
}

func proposalCallSource(process scoperun.ProcessID, sequence uint64, response *corechat.Response, call corechat.ToolCall) (toolCallSource, error) {
	if response == nil || response.Output == nil || response.Output.Message == nil {
		return toolCallSource{}, errors.New("execution: Tool intent has no committed model proposal")
	}
	var index uint32
	for _, part := range response.Output.Message.Parts {
		if part.ToolCall == nil {
			continue
		}
		if *part.ToolCall == call {
			return toolCallSource{process: process, sequence: sequence, index: index}, nil
		}
		index++
	}
	return toolCallSource{}, errors.New("execution: Tool intent differs from its model proposal")
}
