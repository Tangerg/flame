package execution

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	scoperun "github.com/Tangerg/scope/agent/run"
)

type interactionHandoffWire struct {
	Processes handoffProgress   `json:"processes"`
	Inputs    []scoperun.WaitID `json:"inputs,omitempty"`
}

type handoffProgress map[scoperun.ProcessID]processProgress

type processProgress struct {
	Member          bool            `json:"member"`
	Status          scoperun.Status `json:"status"`
	PreparedEffects uint64          `json:"preparedEffects"`
}

type interactionInputTarget struct {
	memberID scoperun.ProcessID
	wait     scoperun.WaitID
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
		wait := input.WaitID()
		if progress[wait.Process].Status != scoperun.StatusPaused {
			continue
		}
		member, owned := progress.member(wait.Process)
		if !owned || progress[member].Status != scoperun.StatusPaused || i.state.projectedDelegate(member) {
			continue
		}
		wire.Inputs = append(wire.Inputs, wait)
	}
	slices.SortFunc(wire.Inputs, compareWaits)
	return wire, nil
}

func compareWaits(a, b scoperun.WaitID) int { return strings.Compare(a.String(), b.String()) }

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
	for index, wait := range wire.Inputs {
		if !wait.Valid() || index > 0 && compareWaits(wire.Inputs[index-1], wait) >= 0 {
			return interactionHandoff{}, errors.New("handoff inputs are not canonical")
		}
		member, found := handoff.progress.member(wait.Process)
		if !found || handoff.progress[member].Status != scoperun.StatusPaused || handoff.progress[wait.Process].Status != scoperun.StatusPaused {
			return interactionHandoff{}, errors.New("handoff input target is outside the paused members")
		}
		handoff.inputs[inputRequestID(wait)] = interactionInputTarget{memberID: member, wait: wait}
	}
	return handoff, nil
}
