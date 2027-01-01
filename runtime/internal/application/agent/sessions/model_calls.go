package sessions

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/core/chat"
)

// RunUsage is what the model calls of one Run used.
type RunUsage struct {
	modelcall.Summary
	// ContextTokens is the input size of the last interaction that reported usage.
	ContextTokens int64
}

func (u RunUsage) Validate() error {
	if u.ContextTokens < 0 || u.ContextTokens > 0 && u.Reported == 0 {
		return errors.New("context size has no call that reported it")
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
		return fmt.Errorf("sessions: run %q is %s, want terminal", r.ID(), r.State())
	}
	if err := r.Usage.Validate(); err != nil {
		return fmt.Errorf("sessions: run %q: %w", r.ID(), err)
	}
	if !r.Usage.Settled() {
		return fmt.Errorf("sessions: finished run %q has open model calls", r.ID())
	}
	return nil
}

// A call's accounting survives removal of its Session. The selected
// messages of a visible chat belong to the history that admitted it.
type ModelCall struct {
	modelcall.Record
	Request  *chat.Request
	Response *chat.Response
}

// Only a full exchange includes the provider's failure detail.
type CallView uint8

const (
	CallSummary CallView = iota
	CallRequest
	CallResponse
	CallExchange
)

func (view CallView) forCaller(ctx context.Context) CallView {
	if _, delegated := operation.ActorFrom(ctx); delegated {
		return CallSummary
	}
	return view
}

type modelCallReader interface {
	LastAnsweredInteraction(context.Context, identity.SessionID) (ModelCall, bool, error)
	Get(context.Context, identity.SessionID, string, CallView) (ModelCall, bool, error)
	Usage(ctx context.Context, filter UsageFilter, offset, limit int) (UsageSnapshot, []UsageBucket, error)
}

func (c *QueryCoordinator) ModelCall(ctx context.Context, sessionID identity.SessionID, historyID, id string, view CallView) (ModelCall, bool, error) {
	var call ModelCall
	var found bool
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		if err := c.sessions.CheckHistory(ctx, sessionID, historyID); err != nil {
			return err
		}
		var err error
		call, found, err = c.modelCalls.Get(ctx, sessionID, id, view.forCaller(ctx))
		return err
	})
	return call, found, err
}
