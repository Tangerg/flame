package execution

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"strings"

	runinput "github.com/Tangerg/flame/runtime/internal/adapter/run/input"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/jsonschema"
)

type interactionHandoffWire struct {
	Processes handoffProgress              `json:"processes"`
	Inputs    []interactionInputTargetWire `json:"inputs,omitempty"`
}

type handoffProgress map[scoperun.ProcessID]processProgress

type processProgress struct {
	Member          bool            `json:"member"`
	Status          scoperun.Status `json:"status"`
	PreparedEffects uint64          `json:"preparedEffects"`
}

type interactionInputTargetWire struct {
	ProcessID           scoperun.ProcessID `json:"processId"`
	WaitKey             scoperun.WaitKey   `json:"waitKey"`
	ApprovalInputSchema jsontext.Value     `json:"approvalInputSchema,omitempty"`
}

type interactionInputTarget struct {
	memberID            scoperun.ProcessID
	waitKey             scoperun.WaitKey
	processID           scoperun.ProcessID
	approvalInputSchema jsonschema.Schema
}

type interactionHandoff struct {
	rootID   scoperun.ProcessID
	progress handoffProgress
	inputs   map[string]interactionInputTarget
}

// Internal Interaction processes belong to their nearest product member.
// Scope embeds the full parent path in each process identity.
func (p handoffProgress) member(id scoperun.ProcessID) (scoperun.ProcessID, bool) {
	for id.Valid() {
		progress, found := p[id]
		if !found {
			break
		}
		if progress.Member {
			return id, true
		}
		id, _ = id.Parent()
	}
	return scoperun.ProcessID{}, false
}

func (i *interactionSession) encodeInteractionHandoff(inspection scoperun.TreeInspection) (*interactionHandoffWire, error) {
	progress := make(handoffProgress, len(inspection.Processes))
	for _, snapshot := range inspection.Processes {
		progress[snapshot.ID] = processProgress{
			Member: !i.state.deployments.interactionChild(snapshot.Program),
			Status: snapshot.Status, PreparedEffects: snapshot.Usage.PreparedEffects,
		}
	}
	wire := &interactionHandoffWire{Processes: progress}
	for _, input := range i.pendingInputs(inspection) {
		target, found := inspection.Process(input.ProcessID())
		if !found || target.Status != scoperun.StatusPaused {
			continue
		}
		member, owned := progress.member(target.ID)
		if !owned || progress[member].Status != scoperun.StatusPaused || i.state.projectedDelegate(member) {
			continue
		}
		value := interactionInputTargetWire{ProcessID: target.ID, WaitKey: input.WaitKey()}
		prompt, err := runinput.DecodePrompt(input.Prompt().JSON())
		if err != nil {
			return nil, err
		}
		if approval, ok := prompt.(runs.ApprovalPrompt); ok {
			contract, found := i.state.deployments.toolContracts[target.Program][approval.Tool]
			if !found {
				return nil, errors.New("execution: approval Tool contract is unavailable")
			}
			value.ApprovalInputSchema = jsontext.Value(contract.Definition().InputSchema.JSON())
		}
		wire.Inputs = append(wire.Inputs, value)
	}
	slices.SortFunc(wire.Inputs, compareInputTargets)
	return wire, nil
}

func compareInputTargets(a, b interactionInputTargetWire) int {
	if order := strings.Compare(a.ProcessID.String(), b.ProcessID.String()); order != 0 {
		return order
	}
	return strings.Compare(a.WaitKey.String(), b.WaitKey.String())
}

func (p handoffProgress) root() (scoperun.ProcessID, error) {
	var root scoperun.ProcessID
	for id, progress := range p {
		if !progress.Status.Valid() {
			return scoperun.ProcessID{}, fmt.Errorf("invalid handoff status %q", progress.Status)
		}
		if parent, child := id.Parent(); child {
			if _, found := p[parent]; !found {
				return scoperun.ProcessID{}, errors.New("handoff parent is absent")
			}
			continue
		}
		if root.Valid() || !progress.Member {
			return scoperun.ProcessID{}, errors.New("handoff requires one root member")
		}
		root = id
	}
	if !root.Valid() {
		return scoperun.ProcessID{}, errors.New("handoff root is absent")
	}
	return root, nil
}

func decodeInteractionHandoff(wire *interactionHandoffWire) (interactionHandoff, error) {
	if wire == nil {
		return interactionHandoff{}, errors.New("handoff progress is required")
	}
	root, err := wire.Processes.root()
	if err != nil {
		return interactionHandoff{}, err
	}
	handoff := interactionHandoff{rootID: root, progress: wire.Processes, inputs: make(map[string]interactionInputTarget, len(wire.Inputs))}
	for index, value := range wire.Inputs {
		if !value.WaitKey.Valid() || index > 0 && compareInputTargets(wire.Inputs[index-1], value) >= 0 {
			return interactionHandoff{}, errors.New("handoff inputs are not canonical")
		}
		process := value.ProcessID
		member, found := handoff.progress.member(process)
		if !found || handoff.progress[member].Status != scoperun.StatusPaused || handoff.progress[process].Status != scoperun.StatusPaused {
			return interactionHandoff{}, errors.New("handoff input target is outside the paused members")
		}
		var schema jsonschema.Schema
		if len(value.ApprovalInputSchema) > 0 {
			schema, err = jsonschema.Parse(value.ApprovalInputSchema)
			if err != nil {
				return interactionHandoff{}, err
			}
		}
		handoff.inputs[inputRequestID(process, value.WaitKey)] = interactionInputTarget{
			memberID: member, processID: process, waitKey: value.WaitKey, approvalInputSchema: schema,
		}
	}
	return handoff, nil
}
