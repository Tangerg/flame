package sessions

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

// RunUsage is what the model calls of one Run used.
type RunUsage struct {
	modelcall.Summary
	// ContextTokens is what the conversation itself last sent to the model.
	ContextTokens int64
}

func (u RunUsage) Validate() error {
	if u.ContextTokens < 0 || u.ContextTokens > 0 && u.Reported == 0 {
		return errors.New("sessions: context size has no call that reported it")
	}
	return u.Summary.Validate()
}

// HistoryRun carries its usage along, because a copy of the Run has no calls of
// its own.
type HistoryRun struct {
	run.Run
	Usage RunUsage
}

func (r HistoryRun) validateFinished() error {
	if !r.State().IsTerminal() {
		return fmt.Errorf("sessions: Run %q is %s, want terminal", r.ID(), r.State())
	}
	if err := r.Usage.Validate(); err != nil {
		return fmt.Errorf("sessions: Run %q: %w", r.ID(), err)
	}
	if !r.Usage.Settled() {
		return fmt.Errorf("sessions: finished Run %q has open model calls", r.ID())
	}
	return nil
}

func runsOf(history []HistoryRun) []run.Run {
	values := make([]run.Run, len(history))
	for i, value := range history {
		values[i] = value.Run
	}
	return values
}

// ModelCall is a call with what it sent and what came back.
type ModelCall struct {
	modelcall.Record
	Exchange modelcall.Exchange
}

type modelCallReader interface {
	Get(context.Context, string) (ModelCall, bool, error)
}

func (c *QueryCoordinator) ModelCall(ctx context.Context, sessionID identity.SessionID, historyID, id string) (ModelCall, bool, error) {
	var call ModelCall
	var found bool
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		if err := c.checkHistory(ctx, sessionID, historyID); err != nil {
			return err
		}
		var err error
		call, found, err = c.modelCalls.Get(ctx, id)
		return err
	})
	if err != nil || !found || call.SessionID != sessionID {
		return ModelCall{}, false, err
	}
	return call, true, nil
}
