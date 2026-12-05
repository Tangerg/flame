package execution

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"

	"github.com/Tangerg/flame/packages/go-sdk/background"
	"github.com/Tangerg/flame/packages/go-sdk/identity"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence/transcriptjson"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	scoperun "github.com/Tangerg/scope/agent/run"
	corechat "github.com/Tangerg/scope/core/chat"
)

type installationDependencyWire struct {
	InstallationID string `json:"installationId"`
	Digest         string `json:"digest"`
}

type interactionCheckpointPayloadWire struct {
	RestrictedTools     *[]background.ToolAccess             `json:"restrictedTools,omitzero"`
	ModelProvider       jsontext.Value                       `json:"modelProvider"`
	ToolProposals       *[]contributionBindingWire           `json:"toolProposals"`
	ModelInputs         *[]contributionBindingWire           `json:"modelInputs"`
	ModelContexts       *[]contributionBindingWire           `json:"modelContexts"`
	ModelObservers      *[]contributionBindingWire           `json:"modelObservers"`
	ToolGroups          map[domaintool.Group]toolset.Capture `json:"toolGroups"`
	Options             *corechat.Options                    `json:"options"`
	ToolCalls           []toolCallCaptureWire                `json:"toolCalls,omitempty"`
	Handoff             *interactionHandoffWire              `json:"handoff"`
	Instructions        *[]corechat.Message                  `json:"instructions"`
	Contexts            []interactionModelContextWire        `json:"contexts,omitempty"`
	PendingSteers       []interactionPendingSteerWire        `json:"pendingSteers,omitempty"`
	PendingResumeInputs []interactionResumeInputWire         `json:"pendingResumeInputs,omitempty"`
}

type interactionModelContextWire struct {
	ProcessID       string `json:"processId"`
	ReportedTokens  int64  `json:"reportedTokens"`
	EstimatedTokens int    `json:"estimatedTokens"`
}

type interactionPendingSteerWire struct {
	Command *interactionSteerCommandWire `json:"command,omitzero"`
	ItemID  identity.ItemID              `json:"itemId"`
	Content transcriptjson.Input         `json:"content"`
}

type interactionSteerCommandWire struct {
	Key         string             `json:"key"`
	Fingerprint string             `json:"fingerprint"`
	SessionID   identity.SessionID `json:"sessionId"`
	RunID       identity.RunID     `json:"runId"`
	SegmentID   identity.SegmentID `json:"segmentId"`
}

type interactionResumeInputWire struct {
	ItemID  identity.ItemID      `json:"itemId"`
	Content transcriptjson.Input `json:"content"`
}

type interactionCheckpointState struct {
	restrictedTools     *domaintool.Restrictions
	modelProvider       *modeladapter.ProviderCapture
	bindings            []plugin.Activation
	resources           []plugin.Dependency
	toolProposals       []plugins.ContributionBinding
	modelInputs         []plugins.ContributionBinding
	modelContexts       []plugins.ContributionBinding
	modelObservers      []plugins.ContributionBinding
	toolGroups          map[domaintool.Group]toolset.Capture
	options             corechat.Options
	toolMetadata        map[string]toolCallMetadata
	tree                scoperun.Log
	handoff             interactionHandoff
	contextByProcess    map[scoperun.ProcessID]ModelContextTokenCalibration
	instructions        []corechat.Message
	pendingSteers       map[scoperun.SignalID]runs.PreparedSteer
	pendingResumeInputs []runs.CommittedUserInput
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

func encodeInteractionPendingSteers(
	pending map[scoperun.SignalID]runs.PreparedSteer,
) ([]interactionPendingSteerWire, error) {
	values := make([]interactionPendingSteerWire, 0, len(pending))
	for _, steer := range pending {
		content, err := transcriptjson.CaptureInput(steer.Input())
		if err != nil {
			return nil, fmt.Errorf("pending steer %q: %w", steer.ItemID(), err)
		}
		value := interactionPendingSteerWire{ItemID: steer.ItemID(), Content: content}
		if command, bound := steer.Command(); bound {
			value.Command = &interactionSteerCommandWire{
				Key: command.Key, Fingerprint: command.Fingerprint,
				SessionID: command.SessionID, RunID: command.RunID, SegmentID: command.SegmentID,
			}
		}
		values = append(values, value)
	}
	slices.SortFunc(values, func(left, right interactionPendingSteerWire) int {
		return left.ItemID.Compare(right.ItemID)
	})
	return values, nil
}

func encodeInteractionResumeInputs(inputs []runs.CommittedUserInput) ([]interactionResumeInputWire, error) {
	values := make([]interactionResumeInputWire, len(inputs))
	for index, input := range inputs {
		content, err := transcriptjson.CaptureInput(input.Content)
		if err != nil {
			return nil, fmt.Errorf("resume input %q: %w", input.ItemID, err)
		}
		values[index] = interactionResumeInputWire{ItemID: input.ItemID, Content: content}
	}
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
	pendingSteers, err := decodeInteractionPendingSteers(wire.PendingSteers)
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("execution: Interaction checkpoint pending steers: %w", err)
	}
	pendingResumeInputs, err := decodeInteractionResumeInputs(wire.PendingResumeInputs)
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("execution: Interaction checkpoint pending Resume inputs: %w", err)
	}
	metadata, err := decodeToolCalls(wire.ToolCalls, processes)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	state.toolGroups, state.handoff = wire.ToolGroups, handoff
	if wire.RestrictedTools != nil {
		restrictions, err := domaintool.NewRestrictions(*wire.RestrictedTools)
		if err != nil {
			return interactionCheckpointState{}, fmt.Errorf("execution: captured tool restrictions: %w", err)
		}
		state.restrictedTools = &restrictions
	}
	state.contextByProcess, state.instructions, state.options = contextByProcess, instructions, wire.Options.Clone()
	state.pendingSteers, state.pendingResumeInputs, state.toolMetadata = pendingSteers, pendingResumeInputs, metadata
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

func decodeInteractionPendingSteers(
	values []interactionPendingSteerWire,
) (map[scoperun.SignalID]runs.PreparedSteer, error) {
	pending := make(map[scoperun.SignalID]runs.PreparedSteer, len(values))
	var previous identity.ItemID
	for _, value := range values {
		if value.ItemID.Compare(previous) <= 0 {
			return nil, errors.New("pending steer Items are not in canonical order")
		}
		steer, err := value.decode()
		if err != nil {
			return nil, fmt.Errorf("pending steer %q: %w", value.ItemID, err)
		}
		signalID, err := steerSignalID(steer.ItemID())
		if err != nil {
			return nil, err
		}
		pending[signalID] = steer
		previous = value.ItemID
	}
	return pending, nil
}

func (w interactionPendingSteerWire) decode() (runs.PreparedSteer, error) {
	content := w.Content.Blocks()
	if w.Command == nil {
		return runs.PrepareLocalSteer(w.ItemID, content)
	}
	binding := runs.SteerCommandBinding{
		CommandIdentity: runs.CommandIdentity{Key: w.Command.Key, Fingerprint: w.Command.Fingerprint},
		SessionID:       w.Command.SessionID, RunID: w.Command.RunID, SegmentID: w.Command.SegmentID,
	}
	steer, err := binding.Prepare(content)
	if err != nil {
		return runs.PreparedSteer{}, err
	}
	if steer.ItemID() != w.ItemID {
		return runs.PreparedSteer{}, errors.New("pending steer command nominates another Item")
	}
	return steer, nil
}

func decodeInteractionResumeInputs(values []interactionResumeInputWire) ([]runs.CommittedUserInput, error) {
	inputs := make([]runs.CommittedUserInput, len(values))
	seen := make(map[identity.ItemID]struct{}, len(values))
	for index, value := range values {
		if err := value.ItemID.Validate(); err != nil {
			return nil, fmt.Errorf("resume input %d: %w", index, err)
		}
		if _, duplicate := seen[value.ItemID]; duplicate {
			return nil, fmt.Errorf("repeated Resume input %q", value.ItemID)
		}
		seen[value.ItemID] = struct{}{}
		content := value.Content.Blocks()
		if _, err := runs.MaterializeUserMessage(content); err != nil {
			return nil, fmt.Errorf("resume input %q: %w", value.ItemID, err)
		}
		inputs[index] = runs.CommittedUserInput{ItemID: value.ItemID, Content: content}
	}
	return inputs, nil
}
