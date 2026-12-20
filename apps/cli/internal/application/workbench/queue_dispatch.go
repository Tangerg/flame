package workbench

import (
	"errors"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (q *Queue) PrepareDispatch(sessionID string, commandID authoring.CommandID, target protocol.StartTarget, replay authoring.ReplayGuard, input *PreparedAttachments) (PendingRun, error) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	current, err := q.current(sessionID, commandID)
	if err != nil {
		return PendingRun{}, err
	}
	if current.Dispatch != nil {
		_, err := q.store.startCommand(current)
		return current.clone(), err
	}
	key := attachmentRecordKey(sessionID, startAttachments, commandID)
	digest, changes, err := input.bind(q.store, current.Command.Message, key)
	if err != nil {
		return PendingRun{}, err
	}
	prepared, err := current.prepare(target, replay, digest)
	if err != nil {
		return PendingRun{}, err
	}
	if err := q.replaceHead(sessionID, prepared, changes...); err != nil {
		return PendingRun{}, err
	}
	return prepared.clone(), nil
}

func (q *Queue) StageCancellation(sessionID string, commandID authoring.CommandID, replay authoring.ReplayGuard) (PendingRun, error) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	current, err := q.current(sessionID, commandID)
	if err != nil {
		return PendingRun{}, err
	}
	if current.Cancellation() != nil {
		return current.clone(), nil
	}
	canceling, err := current.beginCancellation(replay)
	if err != nil {
		return PendingRun{}, err
	}
	if err := q.replaceHead(sessionID, canceling); err != nil {
		return PendingRun{}, err
	}
	return canceling.clone(), nil
}

func (q *Queue) DispatchCanceling(sessionID string) bool {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	return len(pending) != 0 && pending[0].Cancellation() != nil
}

func (q *Queue) SettleDispatch(sessionID string, commandID authoring.CommandID) (bool, error) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	if len(pending) != 0 && pending[0].Command.CommandID == commandID && pending[0].Cancellation() != nil {
		return false, ErrDispatchCanceling
	}
	return q.retire(sessionID, commandID)
}

func (q *Queue) Retire(sessionID string, commandID authoring.CommandID) (bool, error) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	return q.retire(sessionID, commandID)
}

func (q *Queue) retire(sessionID string, commandID authoring.CommandID) (bool, error) {
	update := q.store.sessionUpdate(sessionID)
	pending := update.runs
	index := pendingRunIndex(pending, commandID)
	if index < 0 {
		return false, nil
	}
	if index != 0 || pending[0].Dispatch == nil {
		return false, errors.New("only the dispatched queue head can be acknowledged")
	}
	update.runs = slices.Clone(pending[1:])
	if err := q.store.recordPromptSettlement(update, pending[0].Command.Message); err != nil {
		return false, err
	}
	return true, nil
}

func (q *Queue) RequeueDispatch(sessionID string, commandID authoring.CommandID) error {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	current, err := q.current(sessionID, commandID)
	if err != nil {
		return err
	}
	if current.Dispatch == nil || current.Dispatch.Cancellation != nil {
		return errors.New("only an active dispatch can be requeued")
	}
	if _, err := q.store.startCommand(current); err != nil {
		return err
	}
	current.Command.CommandID = mutation.NewCommandID()
	current.Dispatch = nil
	return q.replaceHead(sessionID, current)
}

func (q *Queue) current(sessionID string, commandID authoring.CommandID) (PendingRun, error) {
	pending := q.store.sessions[sessionID].runs
	if len(pending) == 0 || pending[0].Command.CommandID != commandID {
		return PendingRun{}, errors.New("pending run no longer owns the queue head")
	}
	return pending[0], nil
}

func (q *Queue) replaceHead(sessionID string, entry PendingRun, changes ...RecordChange) error {
	update := q.store.sessionUpdate(sessionID)
	update.runs = slices.Clone(update.runs)
	update.runs[0] = entry
	return q.store.commitSessions([]sessionUpdate{update}, changes...)
}
