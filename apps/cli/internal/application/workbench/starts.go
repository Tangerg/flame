package workbench

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// PendingStart is a prompt that was sent. Its command settles whether the Run
// exists.
type PendingStart struct {
	mutation.Command `json:"command"`
	Prompt           authoring.Prompt     `json:"prompt"`
	Target           protocol.StartTarget `json:"target"`
	// Cancellation stops the Run that nobody has seen yet.
	Cancellation *mutation.Command `json:"cancellation,omitzero"`
}

func (p PendingStart) Request() authoring.StartRun {
	return authoring.StartRun{Target: p.Target, Options: p.Prompt.Options, Input: p.Prompt.Message.Input(p.Prompt.Uploaded)}
}

func checkStart(key string, start PendingStart) error {
	problems := []error{start.Command.Validate(), checkQueued(key, start.Prompt)}
	if start.Prompt.NeedsUpload() {
		problems = append(problems, errors.New("start lacks its uploaded attachments"))
	}
	if start.Cancellation != nil {
		problems = append(problems, start.Cancellation.Validate())
	}
	target := start.Target
	if start.Prompt.Opening != nil {
		if target.Kind != protocol.StartNew || target.Opening == nil {
			problems = append(problems, errors.New("prompt that opens a session has another target"))
		}
	} else if target.Kind != protocol.StartExisting || target.SessionID != key || target.HistoryID == "" || target.Condition == "" {
		problems = append(problems, errors.New("start lacks the session that it was prepared for"))
	}
	return errors.Join(problems...)
}

// BeginDispatch takes the next prompt out of the line. It is the only one that
// can go out until it is sent, requeued or returned.
func (q *Queue) BeginDispatch(key string) (authoring.Prompt, bool) {
	var next authoring.Prompt
	err := q.store.update(func(c *change) error {
		// An unread instruction may still come before the first prompt,
		// whether this session is open or running in the background.
		if len(q.store.steers.rows[key]) != 0 {
			return ErrPromptNotFound
		}
		waiting := q.store.queues.rows[key]
		if _, sent := q.store.starts.rows[key]; sent || len(waiting) == 0 || q.store.claims[waiting[0].ID] != unclaimedPrompt {
			return ErrPromptNotFound
		}
		next = waiting[0]
		q.store.setClaim(c, next.ID, preparingPrompt)
		return nil
	})
	return next, err == nil
}

// ReleasePreparation is for work that was cut off before it could tell what
// became of its prompt.
func (q *Queue) ReleasePreparation(key string) {
	q.store.writer.Lock()
	defer q.store.writer.Unlock()
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	if waiting := q.store.queues.rows[key]; q.ahead(waiting) == 1 {
		delete(q.store.claims, waiting[0].ID)
	}
}

// StageStart records everything that sending the prompt needs, so another
// process can go on with it.
func (q *Queue) StageStart(key string, id authoring.PromptID, command mutation.Command, target protocol.StartTarget, attachments []protocol.InputBlock) (PendingStart, error) {
	err := q.store.update(func(c *change) error {
		waiting := q.store.queues.rows[key]
		if len(waiting) == 0 || waiting[0].ID != id || q.store.claims[id] != preparingPrompt {
			return ErrPromptNotFound
		}
		q.store.setClaim(c, id, unclaimedPrompt)
		prompt := waiting[0]
		if len(attachments) != 0 {
			if !prompt.NeedsUpload() {
				return errors.New("the prompt already has its attachments")
			}
			prompt.Uploaded = attachments
		}
		start := PendingStart{Command: command, Prompt: prompt, Target: target}
		return errors.Join(q.store.starts.stage(c, key, start), q.put(c, key, slices.Clone(waiting[1:])))
	})
	if err != nil {
		return PendingStart{}, fmt.Errorf("record the prompt before sending it: %w", err)
	}
	start, _ := q.PendingStart(key)
	return start, nil
}

func (q *Queue) PendingStart(key string) (PendingStart, bool) {
	q.store.mu.Lock()
	defer q.store.mu.Unlock()
	start, sent := q.store.starts.rows[key]
	return start, sent
}

// StageCancellation keeps the first command when the user stops twice.
func (q *Queue) StageCancellation(key string, command mutation.Command) (PendingStart, error) {
	err := q.store.update(func(c *change) error {
		start, sent := q.store.starts.rows[key]
		if !sent {
			return ErrPromptNotFound
		}
		if start.Cancellation != nil {
			return nil
		}
		start.Cancellation = &command
		return q.store.starts.put(c, key, start)
	})
	if err != nil {
		return PendingStart{}, err
	}
	start, _ := q.PendingStart(key)
	return start, nil
}

// Settle ends a prompt whose Run exists. A canceled one stays until its Run
// has been stopped.
func (q *Queue) Settle(key string, id authoring.PromptID) (bool, error) {
	settled := false
	err := q.store.update(func(c *change) (err error) {
		if start := q.store.starts.rows[key]; start.Prompt.ID == id && start.Cancellation != nil {
			return ErrAwaitingCancellation
		}
		settled, err = q.retire(c, key, id)
		return err
	})
	return settled && err == nil, err
}

// Retire ends a prompt that has left the line, whatever became of it. The
// history keeps what the user wrote.
func (q *Queue) Retire(key string, id authoring.PromptID) (bool, error) {
	retired := false
	err := q.store.update(func(c *change) (err error) {
		retired, err = q.retire(c, key, id)
		return err
	})
	return retired && err == nil, err
}

func (q *Queue) retire(c *change, key string, id authoring.PromptID) (bool, error) {
	waiting := q.store.queues.rows[key]
	if start, sent := q.store.starts.rows[key]; sent && start.Prompt.ID == id {
		q.store.starts.remove(c, key)
		return true, q.store.remember(c, start.Prompt.Message)
	}
	if q.ahead(waiting) == 0 || waiting[0].ID != id {
		return false, nil
	}
	q.store.setClaim(c, id, unclaimedPrompt)
	return true, errors.Join(q.store.remember(c, waiting[0].Message), q.put(c, key, slices.Clone(waiting[1:])))
}

// Requeue lets a prompt that did not become a Run wait again, ahead of all
// others.
func (q *Queue) Requeue(key string, id authoring.PromptID) error {
	return q.store.update(func(c *change) error {
		start, sent := q.store.starts.rows[key]
		switch {
		case !sent || start.Prompt.ID != id:
			if q.store.claims[id] == preparingPrompt {
				q.store.setClaim(c, id, unclaimedPrompt)
			}
			return nil
		case start.Cancellation != nil:
			return ErrAwaitingCancellation
		}
		q.store.starts.remove(c, key)
		return q.put(c, key, slices.Insert(slices.Clone(q.store.queues.rows[key]), 0, start.Prompt))
	})
}

// ReturnToDraft gives a prompt that did not become a Run back to its writer.
// The caller owns the visible draft, which can be ahead of the saved one.
func (q *Queue) ReturnToDraft(key string, id authoring.PromptID) (authoring.Message, error) {
	var returned authoring.Message
	err := q.store.update(func(c *change) error {
		waiting := q.store.queues.rows[key]
		if start, sent := q.store.starts.rows[key]; sent && start.Prompt.ID == id {
			returned = start.Prompt.Message
			q.store.starts.remove(c, key)
		} else if len(waiting) != 0 && waiting[0].ID == id {
			returned = waiting[0].Message
			q.store.setClaim(c, id, unclaimedPrompt)
			if err := q.put(c, key, slices.Clone(waiting[1:])); err != nil {
				return err
			}
		} else {
			return ErrPromptNotFound
		}
		return q.store.saveDraft(c, key, Draft{Message: returned})
	})
	return returned, err
}
