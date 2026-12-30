package execution

import (
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	scoperun "github.com/Tangerg/scope/agent/run"
)

// A stopped writer can't append an Exit. Report its evidence once. Only the
// Segment knows which product Runs were admitted and still need an ending.
func (i *interactionSession) publishProjectionFailure(cause error) {
	failure := runs.ExecutorFailed{Cause: cause}
	if _, stopped := errors.AsType[*scoperun.WriterError](cause); stopped || treeTakenOver(cause) {
		unknown, err := i.unknownCallsAfterWriterFailure()
		failure.Cause = errors.Join(cause, err)
		failure.UnknownCalls = unknown
		if i.lifetime.execution.Err() == nil {
			failure.ModelFailures = i.modelFailures.byMember()
		}
	}
	i.lifetime.send(runs.ExecutorEvent{MemberID: i.rootID.String(), Payload: failure})
}

func (i *interactionSession) unknownCallsAfterWriterFailure() (map[string]string, error) {
	ctx := i.lifetime.releasing
	if err := i.engine.Close(ctx); err != nil {
		return nil, err
	}
	inspection, err := i.inspectCommittedTree(ctx)
	if err != nil {
		return nil, err
	}
	return i.unknownToolCalls(inspection)
}
