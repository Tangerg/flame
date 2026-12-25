package workbench

import (
	"errors"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
)

var ErrDispatchCanceling = errors.New("queued prompt is awaiting cancellation")

var errEntryDispatching = errors.New("prompt queue: entry is being dispatched")

type Queue struct {
	store *Store
}

func (q *Queue) Head(sessionID string) (PendingRun, bool) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	if len(pending) == 0 {
		return PendingRun{}, false
	}
	return pending[0].clone(), true
}

type QueuePlace uint8

const (
	BehindWaiting QueuePlace = iota
	AheadOfWaiting
)

func (q *Queue) EnqueueCommand(commandID authoring.CommandID, sessionID string, message authoring.Message, options authoring.RunOptions, place QueuePlace) (authoring.QueueEntry, error) {
	return q.enqueue(authoring.RunDraft{
		RunStartParameters: authoring.RunStartParameters{CommandID: commandID, SessionID: sessionID, Options: options},
		Message:            message,
	}, transferDraft, place)
}

// A prompt written outside the session editor must leave its saved draft intact.
func (q *Queue) EnqueueIndependent(command authoring.RunDraft, place QueuePlace) error {
	_, err := q.enqueue(command, preserveDraft, place)
	return err
}

type draftDisposition uint8

const (
	transferDraft draftDisposition = iota
	preserveDraft
)

func (q *Queue) enqueue(command authoring.RunDraft, draft draftDisposition, place QueuePlace) (authoring.QueueEntry, error) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := PendingRun{
		EntryID: authoring.QueueEntryID(command.CommandID),
		Command: command.Clone(),
	}
	update := q.store.sessionUpdate(command.QueueKey())
	if draft == preserveDraft {
		_, deleting := q.store.sessionDeletions[command.QueueKey()]
		if deleting || update.rollback != nil || update.resume != nil || update.steer != nil {
			return authoring.QueueEntry{}, errors.New("resolve pending session commands before sending a separate prompt")
		}
	}
	at := len(update.runs)
	if place == AheadOfWaiting {
		at = firstWaitingPrompt(update.runs)
	}
	update.runs = slices.Insert(slices.Clone(update.runs), at, pending)
	if err := validatePendingRunSequence(command.QueueKey(), update.runs); err != nil {
		return authoring.QueueEntry{}, err
	}
	if draft == transferDraft {
		update.draft = Draft{}
	}
	if err := q.store.commitSessions([]sessionUpdate{update}); err != nil {
		return authoring.QueueEntry{}, err
	}
	return pending.entry(), nil
}

// EnqueueUnread puts a message that the agent did not read in front of the
// prompts that wait, together with the end of the steer that carried it.
func (q *Queue) EnqueueUnread(sessionID string, steer authoring.CommandID, message authoring.Message, options authoring.RunOptions) error {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	update := q.store.sessionUpdate(sessionID)
	if update.steer != nil && update.steer.CommandID() == steer {
		update.steer = nil
	}
	id := mutation.NewCommandID()
	unread := PendingRun{
		EntryID: authoring.QueueEntryID(id),
		Command: authoring.RunDraft{
			RunStartParameters: authoring.RunStartParameters{CommandID: id, SessionID: sessionID, Options: options},
			Message:            message.Clone(),
		},
	}
	update.runs = slices.Insert(slices.Clone(update.runs), firstWaitingPrompt(update.runs), unread)
	if err := validatePendingRunSequence(sessionID, update.runs); err != nil {
		return err
	}
	return q.store.commitSessions([]sessionUpdate{update})
}

// An unconfirmed first prompt may have no Session in the Runtime catalog yet.
func (q *Queue) PendingOpenings() []PendingRun {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	var openings []PendingRun
	for _, session := range q.store.sessions {
		if len(session.runs) != 0 && session.runs[0].Command.Opening != nil {
			openings = append(openings, session.runs[0].clone())
		}
	}
	return openings
}

func (q *Queue) WaitingCount(sessionID string) int {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	return len(pending) - firstWaitingPrompt(pending)
}

func (q *Queue) Snapshot(sessionID string) authoring.QueueSnapshot {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	snapshot := authoring.QueueSnapshot{Entries: make([]authoring.QueueEntry, len(pending))}
	for index, entry := range pending {
		snapshot.Entries[index] = entry.entry()
	}
	if len(pending) != 0 && pending[0].dispatching() {
		snapshot.Dispatching = new(pending[0].EntryID)
	}
	return snapshot
}

func (q *Queue) BeginDispatch(sessionID string) (PendingRun, bool) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	if len(pending) == 0 || pending[0].Dispatch != nil || pending[0].claim != unclaimedPrompt {
		return PendingRun{}, false
	}
	pending[0].claim = preparingPrompt
	return pending[0].clone(), true
}

func (q *Queue) Dispatching(sessionID string) (authoring.QueueEntry, bool) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	if len(pending) == 0 || !pending[0].dispatching() {
		return authoring.QueueEntry{}, false
	}
	return pending[0].entry(), true
}

func (q *Queue) ReleasePreparation(sessionID string) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	if len(pending) != 0 && pending[0].claim == preparingPrompt {
		pending[0].claim = unclaimedPrompt
	}
}

func (q *Queue) Hold(sessionID string, id authoring.QueueEntryID) error {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	index, err := waitingIndex(pending, id)
	if err != nil {
		return err
	}
	if pending[index].claim == editingPrompt {
		return errors.New("prompt queue: entry is already held")
	}
	pending[index].claim = editingPrompt
	return nil
}

func (q *Queue) Release(sessionID string, id authoring.QueueEntryID) error {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	pending := q.store.sessions[sessionID].runs
	index, err := waitingIndex(pending, id)
	if err != nil {
		return err
	}
	pending[index].claim = unclaimedPrompt
	return nil
}

func (q *Queue) Update(sessionID string, id authoring.QueueEntryID, message authoring.Message) error {
	return q.edit(sessionID, id, func(next []PendingRun, index int) ([]PendingRun, error) {
		next[index].Command.Message = message.Clone()
		next[index].Command.CommandID = mutation.NewCommandID()
		next[index].claim = unclaimedPrompt
		return next, nil
	})
}

func (q *Queue) Remove(sessionID string, id authoring.QueueEntryID) (authoring.QueueEntry, error) {
	var removed authoring.QueueEntry
	if err := q.edit(sessionID, id, func(next []PendingRun, index int) ([]PendingRun, error) {
		removed = next[index].entry()
		return slices.Delete(next, index, index+1), nil
	}); err != nil {
		return authoring.QueueEntry{}, err
	}
	return removed, nil
}

func (q *Queue) Move(sessionID string, id authoring.QueueEntryID, offset int) error {
	return q.edit(sessionID, id, func(next []PendingRun, index int) ([]PendingRun, error) {
		target := index + offset
		if offset == 0 || target < firstWaitingPrompt(next) || target >= len(next) {
			return nil, authoring.ErrMoveUnavailable
		}
		return movePrompt(next, index, target), nil
	})
}

func (q *Queue) Promote(sessionID string, id authoring.QueueEntryID) error {
	return q.edit(sessionID, id, func(next []PendingRun, index int) ([]PendingRun, error) {
		return movePrompt(next, index, firstWaitingPrompt(next)), nil
	})
}

func (q *Queue) edit(sessionID string, id authoring.QueueEntryID, change func([]PendingRun, int) ([]PendingRun, error)) error {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	update := q.store.sessionUpdate(sessionID)
	index, err := waitingIndex(update.runs, id)
	if err != nil {
		return err
	}
	next, err := change(slices.Clone(update.runs), index)
	if err != nil {
		return err
	}
	if err := validatePendingRunSequence(sessionID, next); err != nil {
		return err
	}
	update.runs = next
	return q.store.commitSessions([]sessionUpdate{update})
}

func waitingIndex(pending []PendingRun, id authoring.QueueEntryID) (int, error) {
	index := slices.IndexFunc(pending, func(entry PendingRun) bool { return entry.EntryID == id })
	if index < 0 {
		return -1, authoring.ErrEntryNotFound
	}
	if pending[index].dispatching() {
		return -1, errEntryDispatching
	}
	return index, nil
}

func firstWaitingPrompt(pending []PendingRun) int {
	if len(pending) != 0 && pending[0].dispatching() {
		return 1
	}
	return 0
}

func movePrompt(pending []PendingRun, from, to int) []PendingRun {
	entry := pending[from]
	pending = slices.Delete(pending, from, from+1)
	return slices.Insert(pending, to, entry)
}
