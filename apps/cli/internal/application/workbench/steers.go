package workbench

import (
	"errors"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

// PendingSteer is a message that was sent to a working Run.
type PendingSteer struct {
	mutation.Command `json:"command"`
	Target           authoring.SteerTarget `json:"target"`
	Prompt           authoring.Prompt      `json:"prompt"`
}

// NewSteer keeps the entire prompt in case the Run ends before reading it.
func NewSteer(command mutation.Command, target authoring.SteerTarget, message authoring.Message, options authoring.RunOptions, uploaded []protocol.InputBlock) PendingSteer {
	prompt := newPrompt(nil, message, options)
	prompt.Uploaded = uploaded
	return PendingSteer{Command: command, Target: target, Prompt: prompt}
}

func (p PendingSteer) Request() authoring.SteerRun {
	return authoring.SteerRun{SteerTarget: p.Target, Input: p.Prompt.Message.Input(p.Prompt.Uploaded)}
}

func (p PendingSteer) Key() protocol.SessionKey {
	return protocol.SessionKey{SessionID: p.Target.SessionID, HistoryID: p.Target.HistoryID}
}

// A command may be refused before the watch shows how its Run ended.
// Keep it with the other instructions until their fate is known.
type SteerReply struct {
	UserItemID string `json:"userItemId,omitempty"`
	Refused    bool   `json:"refused,omitempty"`
}

type Steer struct {
	PendingSteer `json:"request"`
	SteerReply   `json:"reply"`
}

func (s Steer) awaitingReply() bool {
	return s.SteerReply == (SteerReply{})
}

func checkSteers(sessionID string, steers []Steer) error {
	if len(steers) == 0 {
		return errors.New("no steering instructions")
	}
	seen := make(map[mutation.CommandID]bool)
	for i, steer := range steers {
		if steer.Target.SessionID != sessionID {
			return errors.New("message belongs to another session")
		}
		if seen[steer.ID] {
			return errors.New("repeated steering command")
		}
		seen[steer.ID] = true
		switch {
		case steer.awaitingReply():
			if i != len(steers)-1 {
				return errors.New("only the last instruction can still be awaiting a reply")
			}
		case steer.Refused:
			if steer.UserItemID != "" {
				return errors.New("a refused instruction cannot have a user item")
			}
		default:
			if err := identity.ValidateItem(steer.UserItemID); err != nil {
				return err
			}
		}
		if steer.Prompt.Opening != nil || steer.Prompt.NeedsUpload() {
			return errors.New("steering requires a prepared prompt for an existing session")
		}
		if err := errors.Join(steer.Command.Validate(), steer.Target.Validate(), steer.Prompt.Validate()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) HasSteers(sessionID string) bool {
	return s.read(func() bool { return len(s.steers.rows[sessionID]) != 0 })
}

func (s *Store) Steers(sessionID string) []Steer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.steers.rows[sessionID])
}

// Only the last instruction can still be waiting for a command receipt.
func pendingSteer(steers []Steer) (PendingSteer, bool) {
	if n := len(steers); n > 0 && steers[n-1].awaitingReply() {
		return steers[n-1].PendingSteer, true
	}
	return PendingSteer{}, false
}

func (s *Store) PendingSteer(sessionID string) (PendingSteer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return pendingSteer(s.steers.rows[sessionID])
}

// StageSteer takes over what the user wrote in the session, so its draft ends.
func (s *Store) StageSteer(steer PendingSteer) error {
	return s.update(func(c *change) error {
		id := steer.Target.SessionID
		steers := s.steers.rows[id]
		if _, pending := pendingSteer(steers); pending {
			return errors.New("another message to the run is already pending")
		}
		s.drafts.remove(c, id)
		return s.steers.put(c, id, append(slices.Clone(steers), Steer{PendingSteer: steer}))
	})
}

// RecordSteerReply ends the command and records the instruction in history.
// A nil reply retires the command when its user Item no longer exists.
func (s *Store) RecordSteerReply(sessionID string, id mutation.CommandID, reply *SteerReply) error {
	return s.update(func(c *change) error {
		steers := s.steers.rows[sessionID]
		pending, found := pendingSteer(steers)
		if !found || pending.ID != id {
			return nil
		}
		if err := s.remember(c, pending.Prompt.Message); err != nil {
			return err
		}
		if reply == nil {
			return s.putSteers(c, sessionID, steers[:len(steers)-1])
		}
		next := slices.Clone(steers)
		next[len(next)-1].SteerReply = *reply
		return s.putSteers(c, sessionID, next)
	})
}

func (s *Store) putSteers(c *change, sessionID string, steers []Steer) error {
	if len(steers) == 0 {
		s.steers.remove(c, sessionID)
		return nil
	}
	return s.steers.put(c, sessionID, steers)
}

type steerAction uint8

const (
	waitForRun steerAction = iota
	findInput
	retireSteer
	returnSteer
	queueSteer
)

func (s Steer) action(view conversation.View, found map[string]protocol.Delivery) steerAction {
	switch {
	case s.awaitingReply():
		return waitForRun
	case s.Refused:
		// Only the original Run can release this instruction to the queue.
		// The refusal can arrive before the watch reports a stop.
		run, ok := view.RunByID(s.Target.RunID)
		switch {
		case s.Key() != view.Info.Key() || !ok || run.Stopping:
			return returnSteer
		case run.Outcome == nil:
			return waitForRun
		case run.Outcome.Kind == runoutcome.Canceled:
			return returnSteer
		default:
			return queueSteer
		}
	case s.Key() != view.Info.Key():
		return retireSteer
	}
	delivery, ok := view.Delivery(s.UserItemID)
	if !ok {
		delivery, ok = found[s.UserItemID]
	}
	switch {
	case !ok:
		return findInput
	case delivery.Disposition == protocol.InputApplied:
		return retireSteer
	case delivery.Disposition == protocol.InputNotApplied:
		if delivery.Reason == "cancelled" {
			return returnSteer
		}
		return queueSteer
	default:
		return waitForRun
	}
}

type SteerSettlement struct {
	sessionID string
	Missing   []protocol.GetInputRequest
	returned  []authoring.Message
	actions   map[mutation.CommandID]steerAction
}

func (s SteerSettlement) Ready() bool { return len(s.actions) != 0 }

// ReturnedDraft can combine only instructions that fit in one editor.
// Each original message is already in the input history.
func (s SteerSettlement) ReturnedDraft() (*authoring.Message, error) {
	if len(s.returned) == 0 {
		return nil, nil
	}
	draft := authoring.Join(s.returned...)
	if err := draft.ValidateDraft(); err != nil {
		return nil, err
	}
	return &draft, nil
}

// ResolveSteers gathers the unread instructions of each Run together. A
// late receipt must not split a draft or reverse two prompts in the queue.
func (s *Store) ResolveSteers(view conversation.View, found map[string]protocol.Delivery) SteerSettlement {
	steers := s.Steers(view.Info.ID)
	result := SteerSettlement{sessionID: view.Info.ID, actions: make(map[mutation.CommandID]steerAction)}
	waiting := make(map[string]bool)
	for _, steer := range steers {
		action := steer.action(view, found)
		switch action {
		case findInput:
			result.Missing = append(result.Missing, protocol.GetInputRequest{SessionKey: steer.Key(), UserItemID: steer.UserItemID})
			waiting[steer.Target.RunID] = true
		case waitForRun:
			waiting[steer.Target.RunID] = true
		default:
			result.actions[steer.ID] = action
		}
	}
	for _, steer := range steers {
		action := result.actions[steer.ID]
		if waiting[steer.Target.RunID] && (action == queueSteer || action == returnSteer) {
			delete(result.actions, steer.ID)
		} else if action == returnSteer {
			result.returned = append(result.returned, steer.Prompt.Message)
		}
	}
	return result
}

// FinishSteers moves each instruction directly from its Run to its next
// destination. The author may already have another draft.
func (s *Store) FinishSteers(result SteerSettlement, draft *authoring.Message) error {
	sessionID := result.sessionID
	return s.update(func(c *change) error {
		steers := s.steers.rows[sessionID]
		var remaining []Steer
		var prompts []authoring.Prompt
		for _, steer := range steers {
			action, settled := result.actions[steer.ID]
			switch {
			case !settled:
				remaining = append(remaining, steer)
			case action == queueSteer:
				prompts = append(prompts, steer.Prompt)
			}
		}
		if len(steers)-len(remaining) != len(result.actions) {
			return errors.New("the steering instructions have changed")
		}
		if err := s.putSteers(c, sessionID, remaining); err != nil {
			return err
		}
		if draft != nil {
			if err := s.saveDraft(c, sessionID, Draft{Message: *draft}); err != nil {
				return err
			}
		}
		if len(prompts) == 0 {
			return nil
		}
		return s.Queue().insert(c, sessionID, AheadOfWaiting, prompts...)
	})
}
