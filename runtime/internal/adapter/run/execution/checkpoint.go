package execution

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence/transcriptjson"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
)

type installationDependencyWire struct {
	InstallationID string `json:"installationId"`
	Digest         string `json:"digest"`
}

type interactionCheckpointPayloadWire struct {
	RestrictedTools *[]builtin.Name                      `json:"restrictedTools,omitzero"`
	ModelProvider   jsontext.Value                       `json:"modelProvider"`
	ToolProposals   *[]contributionBindingWire           `json:"toolProposals"`
	ModelInputs     *[]contributionBindingWire           `json:"modelInputs"`
	ModelContexts   *[]contributionBindingWire           `json:"modelContexts"`
	ModelObservers  *[]contributionBindingWire           `json:"modelObservers"`
	ToolGroups      map[domaintool.Group]toolset.Capture `json:"toolGroups"`
	Options         *corechat.Options                    `json:"options"`
	ToolCalls       []toolCallCaptureWire                `json:"toolCalls,omitempty"`
	Handoff         *interactionHandoffWire              `json:"handoff"`
	Instructions    *[]corechat.Message                  `json:"instructions"`
	Contexts        []interactionModelContextWire        `json:"contexts,omitempty"`
	PendingInputs   []interactionPendingInputWire        `json:"pendingInputs,omitempty"`
}

type interactionModelContextWire struct {
	ProcessID       string `json:"processId"`
	ReportedTokens  int64  `json:"reportedTokens"`
	EstimatedTokens int    `json:"estimatedTokens"`
}

// Pending inputs carry no order: Scope's mailbox owns it.
type interactionPendingInputWire struct {
	Origin  transcript.UserInputOrigin   `json:"origin"`
	Command *interactionSteerCommandWire `json:"command,omitzero"`
	ItemID  identity.ItemID              `json:"itemId"`
	Content transcriptjson.Input         `json:"content"`
}

type interactionSteerCommandWire struct {
	RequestID   string             `json:"requestId"`
	Key         string             `json:"key"`
	Fingerprint string             `json:"fingerprint"`
	SessionID   identity.SessionID `json:"sessionId"`
	RunID       identity.RunID     `json:"runId"`
	SegmentID   identity.SegmentID `json:"segmentId"`
}

type interactionCheckpointState struct {
	restrictedTools  *domaintool.Restrictions
	modelProvider    *modeladapter.ProviderCapture
	bindings         []plugin.Activation
	resources        []plugin.Dependency
	toolProposals    []plugins.ContributionBinding
	modelInputs      []plugins.ContributionBinding
	modelContexts    []plugins.ContributionBinding
	modelObservers   []plugins.ContributionBinding
	toolGroups       map[domaintool.Group]toolset.Capture
	options          corechat.Options
	toolMetadata     map[string]toolCallMetadata
	tree             scoperun.Log
	handoff          interactionHandoff
	contextByProcess map[scoperun.ProcessID]ModelContextTokenCalibration
	instructions     []corechat.Message
	pendingInputs    map[scoperun.SignalID]runs.AppliedUserInput
}

func (i interactionCheckpointState) restoredStart(continuation runs.ExecutionContinuation) runs.RootExecutionStart {
	return runs.RootExecutionStart{
		SessionID:                continuation.Session.ID(),
		RunID:                    continuation.RootRunID,
		CWD:                      continuation.Session.Workspace().Path(),
		WorkspaceCWD:             continuation.Session.Workspace().Path(),
		Project:                  continuation.Session.Project(),
		Isolated:                 continuation.Session.Isolated(),
		RestrictedTools:          i.restrictedTools,
		GoalIncarnationID:        continuation.GoalIncarnationID,
		ModelSelection:           continuation.RootModelSelection(),
		InterruptTypes:           slices.Clone(continuation.Capabilities.InterruptTypes),
		ChildRunAdmissionEnabled: continuation.Capabilities.ChildRuns,
		WorkingContext:           cloneChatMessages(i.instructions),
		Options:                  new(i.options.Clone()),
	}
}

func (wire interactionCheckpointPayloadWire) encode() ([]byte, error) {
	if _, err := wire.restore(); err != nil {
		return nil, fmt.Errorf("execution: capture Interaction checkpoint: %w", err)
	}
	// Map iteration must not change the identity of the same captured checkpoint.
	payload, err := json.Marshal(wire, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("execution: encode Interaction checkpoint: %w", err)
	}
	return payload, nil
}

func encodeInteractionModelContexts(
	contexts map[scoperun.ProcessID]ModelContextTokenCalibration,
	processes []interactionProgressWire,
) ([]interactionModelContextWire, error) {
	retained := make(map[string]struct{}, len(processes))
	for _, process := range processes {
		retained[process.ProcessID] = struct{}{}
	}
	values := make([]interactionModelContextWire, 0, len(contexts))
	for processID, calibration := range contexts {
		if _, found := retained[processID.String()]; !found {
			continue
		}
		if !processID.Valid() {
			return nil, errors.New("model context calibration has an invalid Process identity")
		}
		if err := calibration.Validate(); err != nil {
			return nil, err
		}
		if calibration == (ModelContextTokenCalibration{}) {
			continue
		}
		values = append(values, interactionModelContextWire{
			ProcessID:       processID.String(),
			ReportedTokens:  calibration.ReportedTokens(),
			EstimatedTokens: calibration.EstimatedTokens(),
		})
	}
	slices.SortFunc(values, func(left, right interactionModelContextWire) int {
		return strings.Compare(left.ProcessID, right.ProcessID)
	})
	return values, nil
}

func encodeInteractionPendingInputs(
	pending map[scoperun.SignalID]runs.AppliedUserInput,
) ([]interactionPendingInputWire, error) {
	values := make([]interactionPendingInputWire, 0, len(pending))
	for _, input := range pending {
		content, err := transcriptjson.CaptureInput(input.Input())
		if err != nil {
			return nil, fmt.Errorf("pending input %q: %w", input.ItemID(), err)
		}
		value := interactionPendingInputWire{Origin: transcript.UserInputResume, ItemID: input.ItemID(), Content: content}
		if steer, ok := input.(runs.PreparedSteer); ok {
			value.Origin = transcript.UserInputSteer
			command := steer.Command()
			value.Command = &interactionSteerCommandWire{
				Key: command.Key, Fingerprint: command.Fingerprint, RequestID: command.RequestID,
				SessionID: command.SessionID, RunID: command.RunID, SegmentID: command.SegmentID,
			}
		}
		values = append(values, value)
	}
	slices.SortFunc(values, func(left, right interactionPendingInputWire) int {
		return left.ItemID.Compare(right.ItemID)
	})
	return values, nil
}

func decodeInteractionCheckpointPayload(payload []byte) (interactionCheckpointState, error) {
	var wire interactionCheckpointPayloadWire
	if err := json.Unmarshal(payload, &wire, json.RejectUnknownMembers(true)); err != nil {
		return interactionCheckpointState{}, fmt.Errorf("execution: decode Interaction checkpoint: %w", err)
	}
	return wire.restore()
}

func (wire interactionCheckpointPayloadWire) restore() (interactionCheckpointState, error) {
	state, err := decodeCheckpointContributions(wire)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	if wire.Options == nil || wire.Instructions == nil {
		return interactionCheckpointState{}, errors.New("execution: frozen options and instructions are required")
	}
	if err := validateCapturedToolGroups(wire.ToolGroups); err != nil {
		return interactionCheckpointState{}, err
	}
	if err := wire.Options.Validate(); err != nil {
		return interactionCheckpointState{}, err
	}
	handoff, processes, err := decodeInteractionHandoff(wire.Handoff)
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("execution: Interaction checkpoint handoff: %w", err)
	}
	instructions, err := decodeInteractionCheckpointInstructions(*wire.Instructions)
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("execution: Interaction checkpoint instructions: %w", err)
	}
	contextByProcess, err := decodeInteractionModelContexts(wire.Contexts, processes)
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("execution: Interaction checkpoint model contexts: %w", err)
	}
	pendingInputs, err := decodeInteractionPendingInputs(wire.PendingInputs)
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("execution: Interaction checkpoint pending inputs: %w", err)
	}
	metadata, err := decodeToolCalls(wire.ToolCalls, processes)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	state.toolGroups, state.handoff = wire.ToolGroups, handoff
	if wire.RestrictedTools != nil {
		restrictions, err := domaintool.NewRestrictions(*wire.RestrictedTools, false)
		if err != nil {
			return interactionCheckpointState{}, fmt.Errorf("execution: captured tool restrictions: %w", err)
		}
		state.restrictedTools = &restrictions
	}
	state.contextByProcess, state.instructions, state.options = contextByProcess, instructions, wire.Options.Clone()
	state.pendingInputs, state.toolMetadata = pendingInputs, metadata
	return state, nil
}

func decodeCheckpointContributions(wire interactionCheckpointPayloadWire) (interactionCheckpointState, error) {
	provider, err := decodeModelProvider(wire.ModelProvider)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	proposals, err := decodeFrozenBindings("Tool proposal", wire.ToolProposals, pluginsdk.ToolProposalContract)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	observers, err := decodeFrozenBindings("model observer", wire.ModelObservers, pluginsdk.ModelObserverContract)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	inputs, err := decodeFrozenBindings("model input", wire.ModelInputs, pluginsdk.ModelInputContract)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	contexts, err := decodeFrozenBindings("model context", wire.ModelContexts, pluginsdk.ModelContextContract)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	return interactionCheckpointState{modelProvider: provider, toolProposals: proposals, modelObservers: observers, modelInputs: inputs, modelContexts: contexts}, nil
}

// An absent set is not an empty one: the checkpoint cannot prove which
// contributions it observed.
func decodeFrozenBindings(name string, frozen *[]contributionBindingWire, contract func() (*plugincontract.Capability, error)) ([]plugins.ContributionBinding, error) {
	if frozen == nil {
		return nil, fmt.Errorf("execution: checkpoint %s bindings are required", name)
	}
	capability, err := contract()
	if err != nil {
		return nil, err
	}
	return decodeContributionBindings(*frozen, capability.Identity())
}

func decodeInteractionCheckpointInstructions(messages []corechat.Message) ([]corechat.Message, error) {
	instructions := cloneChatMessages(messages)
	canonical, err := interactionInstructionContext(instructions)
	if err != nil || len(canonical) != len(instructions) {
		if err == nil {
			err = errors.New("instruction context contains a non-system message")
		}
		return nil, err
	}
	return instructions, nil
}

func decodeInteractionModelContexts(
	values []interactionModelContextWire,
	processes map[scoperun.ProcessID]struct{},
) (map[scoperun.ProcessID]ModelContextTokenCalibration, error) {
	contexts := make(map[scoperun.ProcessID]ModelContextTokenCalibration, len(values))
	previous := ""
	for index, value := range values {
		if index > 0 && value.ProcessID <= previous {
			return nil, errors.New("model context calibrations are not in canonical order")
		}
		processID, err := scoperun.ParseProcessID(value.ProcessID)
		if err != nil {
			return nil, fmt.Errorf("model context Process identity: %w", err)
		}
		if _, found := processes[processID]; !found {
			return nil, errors.New("model context names a foreign Process")
		}
		calibration, err := newModelContextTokenCalibration(
			value.ReportedTokens,
			value.EstimatedTokens,
		)
		if err != nil {
			return nil, err
		}
		contexts[processID] = calibration
		previous = value.ProcessID
	}
	return contexts, nil
}

func decodeInteractionPendingInputs(
	values []interactionPendingInputWire,
) (map[scoperun.SignalID]runs.AppliedUserInput, error) {
	pending := make(map[scoperun.SignalID]runs.AppliedUserInput, len(values))
	var previous identity.ItemID
	for _, value := range values {
		if value.ItemID.Compare(previous) <= 0 {
			return nil, errors.New("pending input Items are not in canonical order")
		}
		input, err := value.decode()
		if err != nil {
			return nil, fmt.Errorf("pending input %q: %w", value.ItemID, err)
		}
		signalID, err := steerSignalID(input.ItemID())
		if err != nil {
			return nil, err
		}
		pending[signalID] = input
		previous = value.ItemID
	}
	return pending, nil
}

func (w interactionPendingInputWire) decode() (runs.AppliedUserInput, error) {
	content := w.Content.Blocks()
	switch {
	case w.Origin == transcript.UserInputResume && w.Command == nil:
		return runs.NewResumeInput(w.ItemID, content)
	case w.Origin != transcript.UserInputSteer:
		return nil, fmt.Errorf("unsupported pending input origin %q", w.Origin)
	case w.Command == nil:
		return nil, errors.New("pending steer is missing its command")
	}
	binding := runs.SteerCommandBinding{
		CommandIdentity: runs.CommandIdentity{Key: w.Command.Key, Fingerprint: w.Command.Fingerprint, RequestID: w.Command.RequestID},
		SessionID:       w.Command.SessionID, RunID: w.Command.RunID, SegmentID: w.Command.SegmentID,
	}
	steer, err := binding.Prepare(content)
	if err != nil {
		return nil, err
	}
	if steer.ItemID() != w.ItemID {
		return nil, errors.New("pending steer command nominates another Item")
	}
	return steer, nil
}
