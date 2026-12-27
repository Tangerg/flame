package workbench

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var (
	ErrPromptNotFound  = errors.New("the prompt is no longer in the queue")
	ErrPromptBeingSent = errors.New("the prompt is being sent")
	ErrMoveUnavailable = errors.New("the prompt cannot move there")
	// ErrAwaitingCancellation reports a prompt whose Run must not go on.
	ErrAwaitingCancellation = errors.New("the prompt is awaiting its cancellation")
)

// Queue holds the prompts of a session until their Starts are settled. A prompt that
// opens a new session waits alone in a queue that is named after it.
type Queue struct{ store *Store }

func (s *Store) Queue() *Queue { return &Queue{store: s} }

type QueuePlace uint8

const (
	BehindWaiting QueuePlace = iota
	AheadOfWaiting
)

type promptClaim uint8

const (
	unclaimedPrompt promptClaim = iota
	editingPrompt
	preparingPrompt
)

// QueueView is a queue at one moment.
type QueueView struct {
	// Sending has left the line and still needs its Start receipt.
	Sending *authoring.Prompt
	Waiting []WaitingPrompt
}

type WaitingPrompt struct {
	authoring.Prompt
	// Held keeps the prompt back while the user edits it.
	Held bool
}

// Next is the prompt that may go out.
func (v QueueView) Next() (authoring.PromptID, bool) {
	if len(v.Waiting) == 0 || v.Waiting[0].Held {
		return "", false
	}
	return v.Waiting[0].ID, true
}

func checkQueue(key string, waiting []authoring.Prompt) error {
	if len(waiting) == 0 {
		return errors.New("queue is empty")
	}
	seen := make(map[authoring.PromptID]struct{}, len(waiting))
	for i, prompt := range waiting {
		if err := checkQueued(key, prompt); err != nil {
			return fmt.Errorf("prompt %d: %w", i+1, err)
		}
		if _, repeated := seen[prompt.ID]; repeated {
			return fmt.Errorf("prompt %d repeats %s", i+1, prompt.ID)
		}
		seen[prompt.ID] = struct{}{}
	}
	return nil
}

func checkQueued(key string, prompt authoring.Prompt) error {
	if (prompt.Opening != nil) != (key == string(prompt.ID)) {
		return errors.New("prompt waits in the queue of another session")
	}
	return errors.Join(protocol.ValidateSessionID(key), prompt.Validate())
}

func (q *Queue) View(key string) QueueView {
	return q.store.read(func() QueueView {
		var view QueueView
		waiting := q.store.queues.rows[key]
		if start, sent := q.store.starts.rows[key]; sent {
			view.Sending = new(start.Prompt)
		} else if q.ahead(waiting) == 1 {
			view.Sending, waiting = new(waiting[0]), waiting[1:]
		}
		for _, prompt := range waiting {
			view.Waiting = append(view.Waiting, WaitingPrompt{Prompt: prompt, Held: q.store.claims[prompt.ID] == editingPrompt})
		}
		return view
	})
}

func (q *Queue) Sending(key string) bool { return q.View(key).Sending != nil }

func (q *Queue) WaitingCount(key string) int { return len(q.View(key).Waiting) }

// Openings are the prompts that have no session yet.
func (q *Queue) Openings() []authoring.Prompt {
	return q.store.read(func() []authoring.Prompt {
		var openings []authoring.Prompt
		for _, waiting := range q.store.queues.rows {
			if waiting[0].Opening != nil {
				openings = append(openings, waiting[0])
			}
		}
		for _, start := range q.store.starts.rows {
			if start.Prompt.Opening != nil {
				openings = append(openings, start.Prompt)
			}
		}
		slices.SortFunc(openings, func(a, b authoring.Prompt) int { return strings.Compare(string(a.ID), string(b.ID)) })
		return openings
	})
}

func newPrompt(opening *authoring.SessionOpening, message authoring.Message, options authoring.RunOptions) authoring.Prompt {
	return authoring.Prompt{ID: authoring.PromptID(rand.Text()), Opening: opening, Message: message, Options: options}
}

// Enqueue takes over what the user wrote in the session, so its draft ends.
func (q *Queue) Enqueue(sessionID string, message authoring.Message, options authoring.RunOptions, place QueuePlace) (authoring.PromptID, error) {
	prompt := newPrompt(nil, message, options)
	return prompt.ID, q.store.update(func(c *change) error {
		q.store.drafts.remove(c, sessionID)
		return q.insert(c, sessionID, place, prompt)
	})
}

// EnqueueIndependent takes a prompt that was written elsewhere. The draft of
// the session stays.
func (q *Queue) EnqueueIndependent(to authoring.Destination, message authoring.Message, options authoring.RunOptions, place QueuePlace) (authoring.PromptID, error) {
	prompt := newPrompt(to.Opening, message, options)
	return prompt.ID, q.store.update(func(c *change) error {
		s := q.store
		_, steering := pendingSteer(s.steers.rows[to.SessionID])
		_, answering := s.answers.rows[to.SessionID]
		_, rollingBack := s.rollbacks.rows[to.SessionID]
		_, restoring := s.restorations.rows[to.SessionID]
		if steering || answering || rollingBack || restoring {
			return errors.New("resolve pending session commands before sending a separate prompt")
		}
		return q.insert(c, cmp.Or(to.SessionID, string(prompt.ID)), place, prompt)
	})
}

// EnqueueUnread moves the instructions a Run missed to the front of the
// queue together, in their original order.
func (q *Queue) EnqueueUnread(sessionID string, steers []Steer, options authoring.RunOptions) error {
	return q.store.update(func(c *change) error {
		if err := q.store.removeSteers(c, sessionID, steers); err != nil {
			return err
		}
		prompts := make([]authoring.Prompt, len(steers))
		for i, steer := range steers {
			prompts[i] = newPrompt(nil, steer.Message, options)
			prompts[i].Uploaded = steer.Uploaded
		}
		return q.insert(c, sessionID, AheadOfWaiting, prompts...)
	})
}

func (q *Queue) insert(c *change, key string, place QueuePlace, prompts ...authoring.Prompt) error {
	waiting := q.store.queues.rows[key]
	at := len(waiting)
	if place == AheadOfWaiting {
		at = q.ahead(waiting)
	}
	return q.put(c, key, slices.Insert(slices.Clone(waiting), at, prompts...))
}

func (q *Queue) put(c *change, key string, waiting []authoring.Prompt) error {
	if len(waiting) == 0 {
		q.store.queues.remove(c, key)
		return nil
	}
	return q.store.queues.put(c, key, waiting)
}

// ahead is the first place that a prompt can take. One that is being prepared
// has already left the line.
func (q *Queue) ahead(waiting []authoring.Prompt) int {
	if len(waiting) != 0 && q.store.claims[waiting[0].ID] == preparingPrompt {
		return 1
	}
	return 0
}

func (q *Queue) find(key string, id authoring.PromptID) (int, error) {
	if start, sent := q.store.starts.rows[key]; sent && start.Prompt.ID == id || q.store.claims[id] == preparingPrompt {
		return -1, ErrPromptBeingSent
	}
	at := slices.IndexFunc(q.store.queues.rows[key], func(prompt authoring.Prompt) bool { return prompt.ID == id })
	if at < 0 {
		return -1, ErrPromptNotFound
	}
	return at, nil
}

func (s *Store) setClaim(c *change, id authoring.PromptID, claim promptClaim) {
	c.then(func() {
		if claim == unclaimedPrompt {
			delete(s.claims, id)
			return
		}
		s.claims[id] = claim
	})
}

// Hold keeps a prompt from going out until it is released or updated.
func (q *Queue) Hold(key string, id authoring.PromptID) error {
	return q.store.update(func(c *change) error {
		if _, err := q.find(key, id); err != nil {
			return err
		}
		if q.store.claims[id] == editingPrompt {
			return errors.New("the prompt is already being edited")
		}
		q.store.setClaim(c, id, editingPrompt)
		return nil
	})
}

func (q *Queue) Release(key string, id authoring.PromptID) error {
	return q.store.update(func(c *change) error {
		if _, err := q.find(key, id); err != nil {
			return err
		}
		q.store.setClaim(c, id, unclaimedPrompt)
		return nil
	})
}

func (q *Queue) Update(key string, id authoring.PromptID, message authoring.Message) error {
	return q.edit(key, id, func(c *change, waiting []authoring.Prompt, at int) ([]authoring.Prompt, error) {
		waiting[at].Message = message
		waiting[at].Uploaded = nil
		q.store.setClaim(c, id, unclaimedPrompt)
		return waiting, nil
	})
}

func (q *Queue) Remove(key string, id authoring.PromptID) (authoring.Prompt, error) {
	var removed authoring.Prompt
	err := q.edit(key, id, func(c *change, waiting []authoring.Prompt, at int) ([]authoring.Prompt, error) {
		removed = waiting[at]
		q.store.setClaim(c, id, unclaimedPrompt)
		return slices.Delete(waiting, at, at+1), nil
	})
	return removed, err
}

func (q *Queue) Move(key string, id authoring.PromptID, offset int) error {
	return q.edit(key, id, func(_ *change, waiting []authoring.Prompt, at int) ([]authoring.Prompt, error) {
		to := at + offset
		if offset == 0 || to < q.ahead(waiting) || to >= len(waiting) {
			return nil, ErrMoveUnavailable
		}
		return movePrompt(waiting, at, to), nil
	})
}

func (q *Queue) Promote(key string, id authoring.PromptID) error {
	return q.edit(key, id, func(_ *change, waiting []authoring.Prompt, at int) ([]authoring.Prompt, error) {
		return movePrompt(waiting, at, q.ahead(waiting)), nil
	})
}

func movePrompt(waiting []authoring.Prompt, from, to int) []authoring.Prompt {
	prompt := waiting[from]
	return slices.Insert(slices.Delete(waiting, from, from+1), to, prompt)
}

func (q *Queue) edit(key string, id authoring.PromptID, edit func(c *change, waiting []authoring.Prompt, at int) ([]authoring.Prompt, error)) error {
	return q.store.update(func(c *change) error {
		at, err := q.find(key, id)
		if err != nil {
			return err
		}
		waiting, err := edit(c, slices.Clone(q.store.queues.rows[key]), at)
		if err != nil {
			return err
		}
		return q.put(c, key, waiting)
	})
}
