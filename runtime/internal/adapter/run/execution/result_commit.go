package execution

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"maps"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type toolCallCapture struct {
	// Receipt is the Effect whose outcome the source of the Tool keeps.
	Receipt   *scoperun.EffectID
	MemberID  string
	ProcessID scoperun.ProcessID
	Start     runs.ToolCallStarted
}

// recoverableToolCallWire is a call that a later Runtime can ask the source of
// its Tool about.
type recoverableToolCallWire struct {
	Receipt           scoperun.EffectID   `json:"receipt"`
	CallID            string              `json:"callId"`
	ModelCallSequence uint64              `json:"modelCallSequence"`
	ToolCallIndex     uint32              `json:"toolCallIndex"`
	SourceCallID      string              `json:"sourceCallId"`
	Tool              tool.Identity       `json:"tool"`
	ToolName          string              `json:"toolName"`
	Title             string              `json:"title,omitempty"`
	Arguments         tool.Arguments      `json:"arguments"`
	Effect            toolcontract.Effect `json:"effect"`
}

func (t toolCallCapture) recoverable() (recoverableToolCallWire, bool) {
	if t.Receipt == nil {
		return recoverableToolCallWire{}, false
	}
	start := t.Start
	return recoverableToolCallWire{
		Receipt: *t.Receipt,
		CallID:  start.CallID, ModelCallSequence: start.ModelCallSequence, ToolCallIndex: start.ToolCallIndex,
		SourceCallID: start.SourceCallID, Tool: start.Tool, ToolName: start.ToolName, Title: start.Title,
		Arguments: start.Input.Arguments(), Effect: start.Effect,
	}, true
}

func (w recoverableToolCallWire) capture(member scoperun.ProcessID) toolCallCapture {
	return toolCallCapture{
		Receipt: &w.Receipt, MemberID: member.String(), ProcessID: w.Receipt.Process,
		Start: runs.ToolCallStarted{
			CallID: w.CallID, ModelCallSequence: w.ModelCallSequence, ToolCallIndex: w.ToolCallIndex,
			SourceCallID: w.SourceCallID, Tool: w.Tool, ToolName: w.ToolName, Title: w.Title,
			Input: transcript.AdmittedInput(w.Arguments), Effect: w.Effect,
		},
	}
}

type toolCallMetadata struct {
	toolCallCapture
	presentation *runs.ToolPresentation
}

func (t toolCallCapture) matchesReceipt(invocation interaction.ToolInvocation) bool {
	call := invocation.ToolCall()
	return *t.Receipt == invocation.Effect.ID() && t.ProcessID == invocation.Reference().Process &&
		t.Start.ModelCallSequence == invocation.ModelCallSequence() && t.Start.ToolCallIndex == invocation.ToolCallIndex() &&
		t.Start.SourceCallID == call.ID && t.Start.ToolName == call.Name
}

func (t toolCallCapture) validate() error {
	if err := runs.ValidateMember(t.MemberID); err != nil {
		return err
	}
	if err := t.Start.Tool.Validate(); err != nil {
		return fmt.Errorf("execution: captured tool: %w", err)
	}
	if !t.Start.Tool.Ref.CalledAs(t.Start.ToolName) {
		return errors.New("execution: captured tool name changed")
	}
	if !t.ProcessID.Valid() || t.Start.ModelCallSequence == 0 || t.Start.SourceCallID == "" {
		return errors.New("execution: invalid tool metadata attribution")
	}
	identity, err := logicalToolCallID(t.ProcessID, t.Start.ModelCallSequence, t.Start.ToolCallIndex)
	if err != nil || identity.String() != t.Start.CallID {
		return errors.New("execution: tool metadata logical identity changed")
	}
	if t.Receipt != nil {
		if _, installed := plugin.ToolRelease(t.Start.Tool); !installed || !t.Receipt.Valid() || t.Receipt.Process != t.ProcessID {
			return errors.New("execution: a tool receipt requires the effect of a call to a plugin")
		}
	}
	if !t.Start.Effect.Valid() {
		return errors.New("execution: invalid captured tool effect")
	}
	if _, rejected := t.Start.Input.Rejected(); rejected {
		return errors.New("execution: captured tool input was never admitted")
	}
	return nil
}

// captureToolCall holds how a call entered the product until its result is
// published. A Delegate call holds its own start.
func (i *interactionSession) captureToolCall(capture toolCallCapture) error {
	if err := capture.validate(); err != nil {
		return err
	}
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	if _, duplicate := i.state.toolMetadata[capture.Start.CallID]; duplicate {
		return errors.New("execution: tool call has already started")
	}
	if i.state.toolMetadata == nil {
		i.state.toolMetadata = make(map[string]toolCallMetadata)
	}
	i.state.toolMetadata[capture.Start.CallID] = toolCallMetadata{toolCallCapture: capture}
	return nil
}

func (i *interactionSession) presentToolCall(callID string, presentation runs.ToolPresentation) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	metadata := i.state.toolMetadata[callID]
	metadata.presentation = &presentation
	i.state.toolMetadata[callID] = metadata
}

// suspendToolCall forgets a call that asks for input: the answer starts it again.
func (i *interactionSession) suspendToolCall(callID string) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	delete(i.state.toolMetadata, callID)
}

// toolResult projects a settled call to the fact that publishes it. A call that
// never ran or that Scope settled itself has no presentation: its committed
// output is all there is to show.
func (i *interactionSession) toolResult(call settledCall) (string, runs.ToolResultCommitted, error) {
	entry := call.entry
	member, id := i.state.member(call.process)
	if id.IsZero() {
		return "", runs.ToolResultCommitted{}, fmt.Errorf("execution: tool result has no owner for %s", call.process)
	}
	start, presentation, err := i.settledStart(call, member)
	if err != nil {
		return "", runs.ToolResultCommitted{}, err
	}
	if presentation == nil {
		result, err := toolset.Present(start.Tool.Ref, entry.Result.Output)
		if err != nil {
			return "", runs.ToolResultCommitted{}, err
		}
		presentation = &runs.ToolPresentation{Result: &result}
	}
	published := *presentation
	if failure := call.failure(); failure != nil {
		published.Failure = failure
	}
	encoded, err := json.Marshal(entry, json.Deterministic(true))
	if err != nil {
		return "", runs.ToolResultCommitted{}, fmt.Errorf("execution: encode tool result: %w", err)
	}
	return member.String(), runs.ToolResultCommitted{
		Start:        start,
		Presentation: published,
		Publication:  runs.ResultPublication{Digest: scoperun.ComputeDigest(encoded), ModelResult: entry.Result.Clone()},
	}, nil
}

// settledStart finds how a settled call entered the product: as it started or,
// for a proposal nothing started, as the captured offer names it.
func (i *interactionSession) settledStart(call settledCall, member scoperun.ProcessID) (runs.ToolCallStarted, *runs.ToolPresentation, error) {
	if call.delegate != nil {
		return call.delegate.start, nil, nil
	}
	identity, err := call.identity()
	if err != nil {
		return runs.ToolCallStarted{}, nil, err
	}
	i.state.mu.Lock()
	metadata, started := i.state.toolMetadata[identity.String()]
	i.state.mu.Unlock()
	if started {
		if metadata.MemberID != member.String() || metadata.ProcessID != call.process {
			return runs.ToolCallStarted{}, nil, errors.New("execution: result metadata belongs to another member")
		}
		return metadata.Start, metadata.presentation, nil
	}
	proposed := call.entry.Call
	if call.entry.Disposition == interaction.ResultSucceeded {
		return runs.ToolCallStarted{}, nil, fmt.Errorf("execution: successful tool call %q never started", proposed.ID)
	}
	start := runs.ToolCallStarted{
		CallID: identity.String(), SourceCallID: proposed.ID, ModelCallSequence: call.sequence,
		ToolCallIndex: call.entry.ToolCallIndex, ToolName: proposed.Name, Input: transcript.RejectedInput(proposed.Arguments),
	}
	layer, found := i.state.deployments.layers[call.program]
	if !found {
		return runs.ToolCallStarted{}, nil, fmt.Errorf("execution: tool proposal has no interaction layer for %s", call.process)
	}
	if _, managed := layer.delegateTarget(proposed.Name); managed {
		start.Tool, start.Title, start.Effect = delegateTool, builtin.DelegateTask.Title(), toolcontract.EffectSafe
		return start, nil, nil
	}
	if observed := layer.observed[proposed.Name]; observed != nil {
		start.Tool, start.Title, start.Effect = observed.offer.Identity, observed.Definition().Title, observed.contract.Effect()
	}
	return start, nil, nil
}

// retireToolCalls drops what a committed step made useless. A receipt stays past
// its result, because a recovery that replays the call has to find it.
func (s *interactionState) retireToolCalls(change treeChange, published []runs.ExecutorEvent) {
	for _, fact := range published {
		result, settled := fact.Payload.(runs.ToolResultCommitted)
		if !settled {
			continue
		}
		id := result.Start.CallID
		if metadata := s.toolMetadata[id]; metadata.Receipt != nil {
			metadata.presentation = nil
			s.toolMetadata[id] = metadata
		} else {
			delete(s.toolMetadata, id)
		}
	}
	for _, exit := range change.records[scoperun.Exited]() {
		if calls, called := s.callLifetimes[exit.Process]; called {
			calls.end()
			delete(s.callLifetimes, exit.Process)
		}
		s.bindings.forgetCalls(exit.Process)
		maps.DeleteFunc(s.toolMetadata, func(_ string, metadata toolCallMetadata) bool { return metadata.ProcessID == exit.Process })
	}
}

func (i *interactionSession) retireToolReceiptPrefix(memberID string) bool {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	retired := false
	for id, metadata := range i.state.toolMetadata {
		if metadata.MemberID == memberID && metadata.Receipt != nil {
			delete(i.state.toolMetadata, id)
			retired = true
		}
	}
	return retired
}

func decodeRecoverableToolCalls(values []recoverableToolCallWire, processes handoffProgress) (map[string]toolCallCapture, error) {
	recoverable := make(map[string]toolCallCapture, len(values))
	previous := ""
	for _, encoded := range values {
		member, found := processes.member(encoded.Receipt.Process)
		if !found || encoded.CallID <= previous {
			return nil, errors.New("execution: noncanonical or foreign tool call")
		}
		capture := encoded.capture(member)
		if err := capture.validate(); err != nil {
			return nil, err
		}
		previous = capture.Start.CallID
		recoverable[previous] = capture
	}
	return recoverable, nil
}
