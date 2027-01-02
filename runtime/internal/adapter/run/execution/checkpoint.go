package execution

import (
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/builtin"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

type interactionCheckpointPayloadWire struct {
	ChatOrigin      modelref.ChatOrigin            `json:"chatOrigin,omitzero"`
	RestrictedTools *[]builtin.Name                `json:"restrictedTools,omitzero"`
	Composition     interactionComposition         `json:"composition"`
	ToolGroups      map[tool.Group]toolset.Capture `json:"toolGroups"`
	Options         *chat.Options                  `json:"options"`
	ToolCalls       []recoverableToolCallWire      `json:"toolCalls,omitempty"`
	Handoff         *interactionHandoffWire        `json:"handoff"`
	Instructions    string                         `json:"instructions"`
}

type interactionCheckpointState struct {
	chatOrigin       modelref.ChatOrigin
	restrictedTools  *tool.Restrictions
	plugins          []plugin.Dependency
	composition      interactionComposition
	toolGroups       map[tool.Group]toolset.Capture
	options          chat.Options
	recoverableCalls map[string]toolCallCapture
	history          scoperun.Log
	tree             *executionTree
	handoff          interactionHandoff
	instructions     string
}

func (i interactionCheckpointState) restoredStart(sess session.Session, root run.Run) runs.RootExecutionStart {
	capabilities := root.Capabilities()
	return runs.RootExecutionStart{
		ChatOrigin: i.chatOrigin,
		ExecutionScope: runs.ExecutionScope{
			SessionID: sess.ID(), Workspace: sess.Workspace(),
			Project: sess.Project(), GoalIncarnationID: root.GoalIncarnationID(),
		},
		RunID:                    root.ID(),
		RestrictedTools:          i.restrictedTools,
		ModelSelection:           root.ModelSelection(),
		InterruptTypes:           capabilities.InterruptTypes,
		ChildRunAdmissionEnabled: capabilities.ChildRuns,
		Instructions:             i.instructions,
		Options:                  new(i.options.Clone()),
	}
}

func (w interactionCheckpointPayloadWire) encode() ([]byte, error) {
	if _, err := w.restore(); err != nil {
		return nil, fmt.Errorf("execution: capture interaction checkpoint: %w", err)
	}
	// Map iteration must not change the identity of the same captured checkpoint.
	payload, err := json.Marshal(w, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("execution: encode interaction checkpoint: %w", err)
	}
	return payload, nil
}

func decodeInteractionCheckpointPayload(payload []byte) (interactionCheckpointState, error) {
	var wire interactionCheckpointPayloadWire
	if err := json.Unmarshal(payload, &wire, json.RejectUnknownMembers(true)); err != nil {
		return interactionCheckpointState{}, fmt.Errorf("execution: decode interaction checkpoint: %w", err)
	}
	state, err := wire.restore()
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("execution: restore interaction checkpoint: %w", err)
	}
	return state, nil
}

func (w interactionCheckpointPayloadWire) restore() (interactionCheckpointState, error) {
	if err := w.Composition.validate(); err != nil {
		return interactionCheckpointState{}, err
	}
	if w.Options == nil || w.Instructions == "" {
		return interactionCheckpointState{}, errors.New("frozen options and instructions are required")
	}
	if err := validateCapturedToolGroups(w.ToolGroups); err != nil {
		return interactionCheckpointState{}, err
	}
	if err := w.Options.Validate(); err != nil {
		return interactionCheckpointState{}, err
	}
	handoff, err := decodeInteractionHandoff(w.Handoff)
	if err != nil {
		return interactionCheckpointState{}, fmt.Errorf("interaction checkpoint handoff: %w", err)
	}
	recoverableCalls, err := decodeRecoverableToolCalls(w.ToolCalls, handoff.progress)
	if err != nil {
		return interactionCheckpointState{}, err
	}
	state := interactionCheckpointState{
		chatOrigin:  w.ChatOrigin,
		composition: w.Composition, toolGroups: w.ToolGroups, handoff: handoff,
		instructions: w.Instructions, options: w.Options.Clone(),
		recoverableCalls: recoverableCalls,
	}
	if w.RestrictedTools != nil {
		restrictions, err := tool.NewRestrictions(*w.RestrictedTools, false)
		if err != nil {
			return interactionCheckpointState{}, fmt.Errorf("captured tool restrictions: %w", err)
		}
		state.restrictedTools = &restrictions
	}
	return state, nil
}
