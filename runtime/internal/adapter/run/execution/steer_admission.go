package execution

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	scoperun "github.com/Tangerg/scope/agent/run"
)

func exactSignalAdmission(history scoperun.Log, process scoperun.ProcessID, signal scoperun.Signal) (bool, error) {
	for _, entry := range history.Entries {
		admission, ok := entry.Record.(scoperun.SignalAdmitted)
		if !ok || admission.Process != process || admission.Signal.ID != signal.ID {
			continue
		}
		if !sameSignal(admission.Signal, signal) {
			return false, fmt.Errorf("%w: Signal identity conflicts with committed input", runs.ErrExecutorStateLost)
		}
		return true, nil
	}
	return false, nil
}

func sameSignal(left, right scoperun.Signal) bool {
	return left.ID == right.ID && left.Wait == right.Wait && left.Payload.Equal(right.Payload)
}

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
		steer, found := pending[admission.Signal.ID].(runs.PreparedSteer)
		if !found {
			continue
		}
		acceptance, bound := steer.Acceptance()
		if !bound {
			continue
		}
		message, err := runs.MaterializeUserMessage(acceptance.SteerInput)
		if err != nil {
			return nil, err
		}
		signal, err := materializeSteerSignal(admission.Signal.ID, message)
		if err != nil {
			return nil, err
		}
		if !sameSignal(admission.Signal, signal) {
			return nil, errors.New("execution: steer differs from its admission")
		}
		accepted = append(accepted, acceptance)
	}
	slices.SortFunc(accepted, func(a, b runs.CommandAcceptance) int { return strings.Compare(a.Key, b.Key) })
	return accepted, nil
}
