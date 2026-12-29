package execution

import (
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) admittedSteers(change treeChange) ([]runs.PreparedSteer, error) {
	var accepted []runs.PreparedSteer
	for _, admission := range change.records[scoperun.SignalAdmitted]() {
		if admission.Process != i.rootID {
			continue
		}
		i.state.mu.Lock()
		steer, found := i.state.pendingInputs[admission.Signal.ID()].(runs.PreparedSteer)
		i.state.mu.Unlock()
		if !found {
			continue
		}
		expected, err := steerSignal(steer)
		if err != nil {
			return nil, err
		}
		got := admission.Signal
		if got.ID() != expected.ID() || got.Wait() != expected.Wait() || !got.Payload().Equal(expected.Payload()) {
			return nil, errors.New("execution: steer differs from its admission")
		}
		accepted = append(accepted, steer)
	}
	return accepted, nil
}
