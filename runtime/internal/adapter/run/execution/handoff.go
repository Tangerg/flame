package execution

import (
	"errors"
	"fmt"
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

type interactionHandoff struct {
	rootID   scoperun.ProcessID
	progress handoffProgress
	inputs   []scoperun.WaitID
}

func (p handoffProgress) member(process scoperun.ProcessID) (scoperun.ProcessID, bool) {
	owner := interactionMember(process)
	entry, found := p[process]
	return owner, found && entry.Member == process.IsRoot() && p[owner].Member
}

func compareWaits(a, b scoperun.WaitID) int {
	if order := strings.Compare(a.Process.String(), b.Process.String()); order != 0 {
		return order
	}
	return strings.Compare(a.Key.String(), b.Key.String())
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
	handoff := interactionHandoff{rootID: root, progress: wire.Processes, inputs: wire.Inputs}
	for index, wait := range wire.Inputs {
		if !wait.Valid() || index > 0 && compareWaits(wire.Inputs[index-1], wait) >= 0 {
			return interactionHandoff{}, errors.New("handoff inputs are not canonical")
		}
		member, found := handoff.progress.member(wait.Process)
		if !found || handoff.progress[member].Status != scoperun.StatusPaused || handoff.progress[wait.Process].Status != scoperun.StatusPaused {
			return interactionHandoff{}, errors.New("handoff input target is outside the paused members")
		}
	}
	return handoff, nil
}
