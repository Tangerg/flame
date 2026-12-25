package execution

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"maps"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type toolCallCapture struct {
	Receipt   *toolReceiptEvidence
	MemberID  string
	ProcessID scoperun.ProcessID
	Start     runs.ToolCallStarted
}

type toolCallCaptureWire struct {
	Receipt           *toolReceiptEvidence `json:"receipt"`
	ProcessID         scoperun.ProcessID   `json:"processId"`
	CallID            string               `json:"callId"`
	ModelCallSequence uint64               `json:"modelCallSequence"`
	ToolCallIndex     uint32               `json:"toolCallIndex"`
	SourceCallID      string               `json:"sourceCallId"`
	SourceFingerprint framevalue.Digest    `json:"sourceFingerprint,omitzero"`
	Source            tool.Ref             `json:"source,omitzero"`
	ToolName          string               `json:"toolName"`
	Title             string               `json:"title,omitempty"`
	Arguments         tool.Arguments       `json:"arguments"`
	Effect            toolcontract.Effect  `json:"effect"`
}

func (t toolCallCapture) wire() toolCallCaptureWire {
	start := t.Start
	return toolCallCaptureWire{
		Receipt: t.Receipt, ProcessID: t.ProcessID,
		CallID: start.CallID, ModelCallSequence: start.ModelCallSequence, ToolCallIndex: start.ToolCallIndex,
		SourceCallID: start.SourceCallID, Source: start.Source, SourceFingerprint: start.SourceFingerprint, ToolName: start.ToolName, Title: start.Title,
		Arguments: start.Input.Arguments(), Effect: start.Effect,
	}
}

func (w toolCallCaptureWire) capture(member scoperun.ProcessID) toolCallCapture {
	return toolCallCapture{
		Receipt: w.Receipt, MemberID: member.String(), ProcessID: w.ProcessID,
		Start: runs.ToolCallStarted{
			CallID: w.CallID, ModelCallSequence: w.ModelCallSequence, ToolCallIndex: w.ToolCallIndex,
			SourceCallID: w.SourceCallID, Source: w.Source, SourceFingerprint: w.SourceFingerprint, ToolName: w.ToolName, Title: w.Title,
			Input: transcript.AdmittedInput(w.Arguments), Effect: w.Effect,
		},
	}
}

type toolCallMetadata struct {
	toolCallCapture
	presentation *runs.ToolPresentation
}

type toolReceiptEvidence struct {
	EffectID  scoperun.EffectID `json:"effectId"`
	Release   framevalue.Digest `json:"release"`
	Authority framevalue.Digest `json:"authority"`
}

func (r toolReceiptEvidence) validate(processID scoperun.ProcessID, source tool.Ref) error {
	if !r.EffectID.Valid() || r.EffectID.Process != processID {
		return errors.New("execution: Tool receipt Effect differs from its call")
	}
	server, _, found := source.MCP()
	_, installed := server.Origin().Installation()
	if !found || !installed {
		return errors.New("execution: invalid Tool receipt evidence")
	}
	if err := r.Release.Validate(); err != nil {
		return err
	}
	return r.Authority.Validate()
}

func (t toolCallCapture) validate() error {
	if err := runs.ValidateMember(t.MemberID); err != nil {
		return err
	}
	if t.Start.Source != (tool.Ref{}) && !t.Start.Source.MatchesPublishedName(t.Start.ToolName) {
		return errors.New("execution: captured tool name changed")
	}
	if !t.ProcessID.Valid() || t.Start.ModelCallSequence == 0 || t.Start.SourceCallID == "" || t.Start.ToolName == "" {
		return errors.New("execution: invalid Tool metadata attribution")
	}
	identity, err := logicalToolCallID(t.ProcessID, t.Start.ModelCallSequence, t.Start.ToolCallIndex, t.Start.SourceCallID, t.Start.ToolName)
	if err != nil || identity.String() != t.Start.CallID {
		return errors.New("execution: Tool metadata logical identity changed")
	}
	if t.Receipt != nil {
		if err := t.Receipt.validate(t.ProcessID, t.Start.Source); err != nil {
			return err
		}
	}
	if !t.Start.Effect.Valid() {
		return errors.New("execution: invalid captured Tool effect")
	}
	if _, rejected := t.Start.Input.Rejected(); rejected {
		return errors.New("execution: captured Tool input was never admitted")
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
		return errors.New("execution: Tool call has already started")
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
func (i *interactionSession) toolResult(call settledCall) (runs.ExecutorMember, runs.ToolResultCommitted, error) {
	entry, member := call.entry, i.executorMember(call.process)
	start, presentation, err := i.settledStart(call, member)
	if err != nil {
		return runs.ExecutorMember{}, runs.ToolResultCommitted{}, err
	}
	if presentation == nil {
		presentation = new(runs.ToolPresentation)
		result, present, err := runtimeToolResult(entry.Result.Output)
		if err != nil {
			return runs.ExecutorMember{}, runs.ToolResultCommitted{}, err
		}
		if present {
			presentation.Result = &result
		}
	}
	published := *presentation
	if failure := call.failure(); failure != nil {
		published.Failure = failure
	}
	encoded, err := json.Marshal(entry, json.Deterministic(true))
	if err != nil {
		return runs.ExecutorMember{}, runs.ToolResultCommitted{}, fmt.Errorf("execution: encode Tool result: %w", err)
	}
	return member, runs.ToolResultCommitted{
		Start:        start,
		Presentation: published,
		Publication:  runs.ResultPublication{Digest: scoperun.ComputeDigest(encoded), ModelResult: entry.Result.Clone()},
	}, nil
}

// settledStart finds how a settled call entered the product: as it started or,
// for a proposal nothing started, as the captured offer names it.
func (i *interactionSession) settledStart(call settledCall, member runs.ExecutorMember) (runs.ToolCallStarted, *runs.ToolPresentation, error) {
	if call.delegate != nil {
		return call.delegate.toolStart(), nil, nil
	}
	identity, err := call.identity()
	if err != nil {
		return runs.ToolCallStarted{}, nil, err
	}
	i.state.mu.Lock()
	metadata, started := i.state.toolMetadata[identity.String()]
	i.state.mu.Unlock()
	if started {
		if metadata.MemberID != member.MemberID || metadata.ProcessID != call.process {
			return runs.ToolCallStarted{}, nil, errors.New("execution: result metadata belongs to another member")
		}
		return metadata.Start, metadata.presentation, nil
	}
	proposed := call.entry.Call
	if call.entry.Disposition == interaction.ResultSucceeded {
		return runs.ToolCallStarted{}, nil, fmt.Errorf("execution: successful Tool call %q never started", proposed.ID)
	}
	start := runs.ToolCallStarted{
		CallID: identity.String(), SourceCallID: proposed.ID, ModelCallSequence: call.sequence,
		ToolCallIndex: call.entry.ToolCallIndex, ToolName: proposed.Name, Input: transcript.RejectedInput(proposed.Arguments),
	}
	deployments, err := i.state.boundDeployments()
	if err != nil {
		return runs.ToolCallStarted{}, nil, err
	}
	group := tool.GroupRoot
	if member.Child() {
		group = tool.GroupDelegated
	}
	for ref, observed := range deployments.toolGroups[group].observed {
		if definition := observed.Definition(); definition.Name == proposed.Name {
			start.Source, start.SourceFingerprint, start.Title = ref, observed.sourceFingerprint, definition.Title
			start.Effect = observed.contract.Effect()
			break
		}
	}
	if len(deployments.delegatesByParent) > 0 && proposed.Name == deployments.delegateSource.ModelName() {
		name, _ := deployments.delegateSource.BuiltIn()
		start.Source, start.Title, start.Effect = deployments.delegateSource, name.Title(), toolcontract.EffectSafe
	}
	return start, nil, nil
}

// retireToolCalls drops what a committed step made useless. A receipt stays past
// its result, because a recovery that replays the call has to find it.
func (i *interactionSession) retireToolCalls(change treeChange, published []runs.ExecutorEvent) {
	i.state.mu.Lock()
	var delegates []*managedDelegateCall
	for _, fact := range published {
		result, settled := fact.Payload.(runs.ToolResultCommitted)
		if !settled {
			continue
		}
		id := result.Start.CallID
		if metadata := i.state.toolMetadata[id]; metadata.Receipt != nil {
			metadata.presentation = nil
			i.state.toolMetadata[id] = metadata
		} else {
			delete(i.state.toolMetadata, id)
		}
		for _, managed := range i.state.delegateCalls {
			if managed.callID.String() == id {
				delegates = append(delegates, managed)
				break
			}
		}
	}
	for _, exit := range change.records[scoperun.Exited]() {
		maps.DeleteFunc(i.state.toolMetadata, func(_ string, metadata toolCallMetadata) bool { return metadata.ProcessID == exit.Process })
	}
	i.state.mu.Unlock()
	for _, managed := range delegates {
		managed.mu.Lock()
		managed.parentToolFinished = true
		managed.mu.Unlock()
	}
}

func (i *interactionSession) retireToolReceiptPrefix(memberID string) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	for id, metadata := range i.state.toolMetadata {
		if metadata.MemberID == memberID && metadata.Receipt != nil {
			delete(i.state.toolMetadata, id)
		}
	}
}

func decodeRecoverableToolCalls(values []toolCallCaptureWire, processes handoffProgress) (map[string]toolCallCapture, error) {
	recoverable := make(map[string]toolCallCapture, len(values))
	previous := ""
	for _, encoded := range values {
		member, found := processes.member(encoded.ProcessID)
		if !found || encoded.CallID <= previous || encoded.Receipt == nil {
			return nil, errors.New("execution: noncanonical, foreign or unrecoverable Tool call")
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
