package execution

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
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

type toolResultFact struct {
	member    runs.ExecutorMember
	committed runs.ToolResultCommitted
}

func (f toolResultFact) event() runs.ExecutorEvent {
	return runs.ExecutorEvent{Member: f.member, Payload: f.committed}
}

func (i *interactionSession) pendingToolResult(ctx context.Context, process scoperun.ProcessID, sequence uint64, entry interaction.ResultEntry) (*toolResultFact, runs.InvocationID, error) {
	id, err := logicalToolCallID(process, sequence, entry.ToolCallIndex, entry.Call.ID, entry.Call.Name)
	if err != nil {
		return nil, id, err
	}
	receipt, err := resultReceipt(id, entry)
	if err != nil {
		return nil, id, err
	}
	// Overlapping cuts may include calls whose presentation has already been retired.
	committed, err := i.executionTrees.ExecutionResultCommitted(ctx, i.start.SessionID, receipt)
	if err != nil || committed {
		return nil, id, err
	}
	projection, err := i.toolResultProjection(process, sequence, entry, receipt)
	return projection, id, err
}

func (i *interactionSession) toolResultProjection(relation scoperun.ProcessID, sequence uint64, entry interaction.ResultEntry, receipt runs.ResultReceipt) (*toolResultFact, error) {
	member := i.executorMember(relation)
	i.state.mu.Lock()
	metadata, prepared := i.state.toolMetadata[receipt.CallID]
	i.state.mu.Unlock()
	start := runs.ToolCallStarted{
		CallID: receipt.CallID, SourceCallID: entry.Call.ID, ModelCallSequence: sequence,
		ToolCallIndex: entry.ToolCallIndex, ToolName: entry.Call.Name, Input: transcript.RejectedInput(entry.Call.Arguments),
	}
	var presentation runs.ToolPresentation
	if prepared {
		if metadata.MemberID != member.MemberID || metadata.ProcessID != relation {
			return nil, errors.New("execution: result metadata belongs to another member")
		}
		start = metadata.Start
		if metadata.presentation != nil {
			presentation = *metadata.presentation
		} else if metadata.Receipt != nil {
			return nil, errors.New("execution: captured Tool settled without its presentation")
		}
	} else if entry.Disposition != interaction.ResultRejected {
		return nil, fmt.Errorf("execution: known Tool result %q lost its product metadata", entry.Call.ID)
	} else {
		// Scope rejects invalid proposals before the executable observes them.
		// Only the captured offer can identify the tool behind that name.
		deployments, err := i.state.boundDeployments()
		if err != nil {
			return nil, err
		}
		group := tool.GroupRoot
		if member.Child() {
			group = tool.GroupDelegated
		}
		for ref, observed := range deployments.toolGroups[group].observed {
			definition := observed.Definition()
			if definition.Name == entry.Call.Name {
				start.Source, start.SourceFingerprint, start.Title = ref, observed.sourceFingerprint, definition.Title
				break
			}
		}
		if len(deployments.delegatesByParent) > 0 && entry.Call.Name == deployments.delegateSource.ModelName() {
			start.Source = deployments.delegateSource
			name, _ := start.Source.BuiltIn()
			start.Title = name.Title()
		}
	}
	if metadata.presentation == nil {
		result, present, err := runtimeToolResult(entry.Result.Output)
		if err != nil {
			return nil, err
		}
		if present {
			presentation.Result = &result
		}
	}
	// Scope settles some calls directly, including canceled delegates. Only
	// the committed output is public. A Tool failure's cause is diagnostic.
	switch entry.Disposition {
	case interaction.ResultRejected:
		detail, _ := entry.Result.Output.Text()
		presentation.Failure = &tool.Failure{Kind: tool.FailureRejected, Detail: detail}
	case interaction.ResultFailed:
		detail, _ := entry.Result.Output.Text()
		presentation.Failure = &tool.Failure{Kind: tool.FailureExecution, Detail: detail}
	}
	return &toolResultFact{member: member, committed: runs.ToolResultCommitted{
		Start:        start,
		Presentation: presentation,
		Publication:  runs.ResultPublication{Digest: receipt.Digest, ModelResult: entry.Result.Clone()},
	}}, nil
}

func (i *interactionSession) retirePublishedToolMetadata(identities []runs.InvocationID) {
	i.state.mu.Lock()
	var delegates []*managedDelegateCall
	for _, identity := range identities {
		id := identity.String()
		if metadata := i.state.toolMetadata[id]; metadata.Receipt != nil {
			metadata.presentation = nil
			i.state.toolMetadata[id] = metadata
		} else {
			delete(i.state.toolMetadata, id)
		}
		for _, managed := range i.state.delegateCalls {
			if managed.callID == identity {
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

func resultReceipt(identity runs.InvocationID, entry interaction.ResultEntry) (runs.ResultReceipt, error) {
	data, err := json.Marshal(struct {
		Reference   string                        `json:"reference,omitempty"`
		Index       uint32                        `json:"index"`
		Call        corechat.ToolCall             `json:"call"`
		Result      corechat.ToolResult           `json:"result"`
		Disposition interaction.ResultDisposition `json:"disposition"`
	}{entry.Reference.String(), entry.ToolCallIndex, entry.Call, entry.Result, entry.Disposition}, json.Deterministic(true))
	if err != nil {
		return runs.ResultReceipt{}, err
	}
	return runs.ResultReceipt{CallID: identity.String(), Digest: scoperun.ComputeDigest(data)}, nil
}
