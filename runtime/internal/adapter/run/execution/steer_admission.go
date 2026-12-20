package execution

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func (i *interactionSession) admittedSteers(root scoperun.ProcessID, records []scoperun.Record) ([]runs.CommandAcceptance, error) {
	i.state.mu.Lock()
	pending := maps.Clone(i.state.pendingInputs)
	i.state.mu.Unlock()
	var accepted []runs.CommandAcceptance
	for _, record := range records {
		admission, ok := record.(scoperun.SignalAdmitted)
		if !ok || admission.Process != root {
			continue
		}
		steer, found := pending[admission.Signal.ID()].(runs.PreparedSteer)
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
		accepted = append(accepted, steer.Acceptance())
	}
	slices.SortFunc(accepted, func(a, b runs.CommandAcceptance) int { return strings.Compare(a.Key, b.Key) })
	return accepted, nil
}
