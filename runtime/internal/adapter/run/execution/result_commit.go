package execution

import (
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

type toolCallCapture struct {
	Receipt   *toolReceiptEvidence
	MemberID  string
	ProcessID scoperun.ProcessID
	Start     runs.ToolCallStarted
}

type toolCallCaptureWire struct {
	Receipt           *toolReceiptEvidence `json:"receipt,omitzero"`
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
	SafetyClass       tool.SafetyClass     `json:"safetyClass"`
}

func (t toolCallCapture) wire() toolCallCaptureWire {
	start := t.Start
	return toolCallCaptureWire{
		Receipt: t.Receipt, ProcessID: t.ProcessID,
		CallID: start.CallID, ModelCallSequence: start.ModelCallSequence, ToolCallIndex: start.ToolCallIndex,
		SourceCallID: start.SourceCallID, Source: start.Source, SourceFingerprint: start.SourceFingerprint, ToolName: start.ToolName, Title: start.Title,
		Arguments: start.Input.Arguments(), SafetyClass: start.SafetyClass,
	}
}

func (w toolCallCaptureWire) capture(member scoperun.ProcessID) toolCallCapture {
	return toolCallCapture{
		Receipt: w.Receipt, MemberID: member.String(), ProcessID: w.ProcessID,
		Start: runs.ToolCallStarted{
			CallID: w.CallID, ModelCallSequence: w.ModelCallSequence, ToolCallIndex: w.ToolCallIndex,
			SourceCallID: w.SourceCallID, Source: w.Source, SourceFingerprint: w.SourceFingerprint, ToolName: w.ToolName, Title: w.Title,
			Input: transcript.AdmittedInput(w.Arguments), SafetyClass: w.SafetyClass,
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
	if _, rejected := t.Start.Input.Rejected(); rejected {
		return errors.New("execution: captured Tool input was never admitted")
	}
	return nil
}

func (i *interactionSession) rememberToolMetadata(metadata toolCallMetadata) error {
	if err := metadata.validate(); err != nil {
		return err
	}
	i.state.mu.Lock()
	defer i.state.mu.Unlock()
	if i.state.toolMetadata == nil {
		i.state.toolMetadata = make(map[string]toolCallMetadata)
	}
	if previous, duplicate := i.state.toolMetadata[metadata.Start.CallID]; duplicate {
		if previous.Receipt == nil || previous.presentation != nil || metadata.presentation == nil ||
			previous.Start != metadata.Start || previous.MemberID != metadata.MemberID || previous.ProcessID != metadata.ProcessID {
			return errors.New("execution: pending call metadata already exists")
		}
		metadata.toolCallCapture = previous.toolCallCapture
	}
	i.state.toolMetadata[metadata.Start.CallID] = metadata
	return nil
}

// toolResult projects a settled call to the fact that publishes it. Scope
// settles some calls directly, including canceled delegates: then only the
// committed output is public, and a Tool failure's cause stays diagnostic.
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
	switch detail, _ := entry.Result.Output.Text(); entry.Disposition {
	case interaction.ResultRejected:
		published.Failure = &tool.Failure{Kind: tool.FailureRejected, Detail: detail}
	case interaction.ResultFailed:
		published.Failure = &tool.Failure{Kind: tool.FailureExecution, Detail: detail}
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

// settledStart finds how a settled call entered the product: as its Tool
// prepared it or, for a proposal Scope rejected before any Tool observed it, as
// the captured offer names it.
func (i *interactionSession) settledStart(call settledCall, member runs.ExecutorMember) (runs.ToolCallStarted, *runs.ToolPresentation, error) {
	identity, err := call.identity()
	if err != nil {
		return runs.ToolCallStarted{}, nil, err
	}
	i.state.mu.Lock()
	metadata, prepared := i.state.toolMetadata[identity.String()]
	i.state.mu.Unlock()
	if prepared {
		if metadata.MemberID != member.MemberID || metadata.ProcessID != call.process {
			return runs.ToolCallStarted{}, nil, errors.New("execution: result metadata belongs to another member")
		}
		if metadata.presentation == nil && metadata.Receipt != nil {
			return runs.ToolCallStarted{}, nil, errors.New("execution: captured Tool settled without its presentation")
		}
		return metadata.Start, metadata.presentation, nil
	}
	proposed := call.entry.Call
	if call.entry.Disposition != interaction.ResultRejected {
		return runs.ToolCallStarted{}, nil, fmt.Errorf("execution: known Tool result %q lost its product metadata", proposed.ID)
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
			break
		}
	}
	if len(deployments.delegatesByParent) > 0 && proposed.Name == deployments.delegateSource.ModelName() {
		name, _ := deployments.delegateSource.BuiltIn()
		start.Source, start.Title = deployments.delegateSource, name.Title()
	}
	return start, nil, nil
}

func (i *interactionSession) retirePublishedToolMetadata(facts []runs.ExecutorEvent) {
	i.state.mu.Lock()
	var delegates []*managedDelegateCall
	for _, fact := range facts {
		result, published := fact.Payload.(runs.ToolResultCommitted)
		if !published {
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

func decodeToolCalls(values []toolCallCaptureWire, processes handoffProgress) (map[string]toolCallMetadata, error) {
	metadata := make(map[string]toolCallMetadata, len(values))
	previous := ""
	for _, encoded := range values {
		member, found := processes.member(encoded.ProcessID)
		if !found || encoded.CallID <= previous {
			return nil, errors.New("execution: noncanonical or foreign Tool metadata")
		}
		value := encoded.capture(member)
		if err := value.validate(); err != nil {
			return nil, err
		}
		previous = value.Start.CallID
		metadata[previous] = toolCallMetadata{toolCallCapture: value}
	}
	return metadata, nil
}
