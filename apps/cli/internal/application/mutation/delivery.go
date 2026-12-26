package mutation

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

var (
	// ErrOutcomeUnknown is part of every error that leaves open whether the
	// command took effect. Any other error is the end of the command.
	ErrOutcomeUnknown = errors.New("nobody knows whether the command took effect")
	// ErrNotAccepted reports a command that did not take effect and never will.
	ErrNotAccepted = errors.New("the Runtime did not accept it")
	// ErrForgotten reports a command that ended so long ago that the Runtime no
	// longer tells how.
	ErrForgotten = errors.New("the Runtime no longer knows how it ended")

	// ErrNotDispatched reports an attempt that the Runtime did not take on. It
	// says nothing about an earlier attempt under the same key.
	ErrNotDispatched = errors.New("command was not dispatched")
	ErrInProgress    = errors.New("command is still committing")
	ErrConflict      = errors.New("command identity conflict")

	errUnrecorded = errors.New("the Runtime has no record of the command")
)

// Ledger is the Runtime's record of the commands it received.
type Ledger interface {
	GetCommand(context.Context, protocol.GetCommandRequest) (protocol.CommandLookup, error)
	RetireCommand(context.Context, protocol.RetireCommandRequest, CommandID) (*protocol.Retirement, error)
}

// Settlement finds out how commands of one kind ended.
type Settlement[T any] struct {
	Ledger Ledger
	Policy ReplayPolicy
	// Recorded reads the result out of a record that the Runtime still has.
	Recorded func(CommandID, protocol.CommandLookup) (T, error)
}

// Find reports how a command ended without changing anything.
func (s Settlement[T]) Find(ctx context.Context, command Command) (T, error) {
	var none T
	record, err := s.Ledger.GetCommand(ctx, protocol.GetCommandRequest{Key: string(command.ID)})
	switch {
	case err != nil:
		return none, Unsettled(err)
	case record.State == protocol.LookupAbsent:
		return none, Unsettled(errUnrecorded)
	case record.State == protocol.LookupRetired, record.Outcome == protocol.DecisionRetired:
		return none, ErrNotAccepted
	case record.State == protocol.LookupExpired:
		return none, ErrForgotten
	}
	found, err := s.Recorded(command.ID, record)
	if err == nil || Decided(err) {
		return found, err
	}
	return none, Unsettled(err)
}

// Withdraw keeps a command from taking effect unless it already did. A request
// can still be on its way when the Runtime has no record of it, so its key is
// retired before anyone may ask for the same work again.
func (s Settlement[T]) Withdraw(ctx context.Context, command Command) (T, error) {
	for {
		found, err := s.Find(ctx, command)
		if !errors.Is(err, errUnrecorded) {
			return found, err
		}
		_, err = s.Ledger.RetireCommand(ctx, protocol.RetireCommandRequest{Key: string(command.ID)}, NewCommandID())
		if err == nil {
			return found, ErrNotAccepted
		}
		// The request came in between.
		if !errors.Is(err, ErrConflict) {
			return found, Unsettled(err)
		}
	}
}

// Delivery also sends the commands. An unanswered request can only be followed
// up under its original key.
type Delivery[T any] struct {
	Settlement[T]
	Send func(context.Context, CommandID) (T, error)
}

// Reading gives the result another form. A result without that form says nothing
// about the command.
func (d Delivery[T]) Reading[U any](form func(T) (U, error)) Delivery[U] {
	read := func(result T, err error) (U, error) {
		if err != nil {
			var none U
			return none, err
		}
		return form(result)
	}
	return Delivery[U]{
		Settlement: Settlement[U]{Ledger: d.Ledger, Policy: d.Policy, Recorded: func(id CommandID, record protocol.CommandLookup) (U, error) {
			return read(d.Recorded(id, record))
		}},
		Send: func(ctx context.Context, id CommandID) (U, error) { return read(d.Send(ctx, id)) },
	}
}

// Begin sends a command for the first time.
func (d Delivery[T]) Begin(ctx context.Context, command Command) (T, error) {
	sent, err := d.Send(ctx, command.ID)
	if err == nil || Decided(err) || errors.Is(err, ErrNotDispatched) {
		return sent, err
	}
	return d.follow(ctx, command, err)
}

// Resume settles a command that may have been sent before.
func (d Delivery[T]) Resume(ctx context.Context, command Command) (T, error) {
	found, err := d.Find(ctx, command)
	if !errors.Is(err, errUnrecorded) {
		return found, err
	}
	if !d.Policy.Replayable(command) {
		return d.Withdraw(ctx, command)
	}
	sent, err := d.Send(ctx, command.ID)
	switch {
	case err == nil, Decided(err):
		return sent, err
	case errors.Is(err, ErrNotDispatched):
		// The earlier attempt may still arrive.
		found, withdrawn := d.Withdraw(ctx, command)
		if errors.Is(withdrawn, ErrNotAccepted) {
			withdrawn = err
		}
		return found, withdrawn
	}
	return d.follow(ctx, command, err)
}

// follow looks for the end of an attempt that did not bring one.
func (d Delivery[T]) follow(ctx context.Context, command Command, cause error) (T, error) {
	var none T
	if ctx.Err() != nil {
		return none, Unsettled(cause)
	}
	found, err := d.Find(ctx, command)
	if errors.Is(err, ErrOutcomeUnknown) {
		return none, Unsettled(cause, err)
	}
	return found, err
}

// Decided reports an answer of the Runtime that is the end of the command.
func Decided(err error) bool {
	if answer, ok := errors.AsType[*protocol.CommandError](err); ok {
		return answer.Evidence.Final()
	}
	failure, ok := errors.AsType[protocol.Failure](err)
	return ok && failure.Recorded()
}

// Done reports that the command took effect, also when nobody can read its
// result any more.
func Done(err error) bool {
	answer, ok := errors.AsType[*protocol.CommandError](err)
	return err == nil || ok && answer.Evidence.Outcome == protocol.DecisionDone
}

// Ended reports that nothing is left to find out about the command.
func Ended(err error) bool {
	return Done(err) || Decided(err) || errors.Is(err, ErrNotAccepted) || errors.Is(err, ErrForgotten)
}

// marked speaks in the words of what happened first.
type marked struct {
	mark   error
	causes []error
}

func (m marked) Error() string { return m.causes[0].Error() }

func (m marked) Unwrap() []error { return append([]error{m.mark}, m.causes...) }

// Unsettled marks what keeps the end of a command from being known.
func Unsettled(causes ...error) error { return marked{ErrOutcomeUnknown, causes} }

// NotDispatched marks why the Runtime did not take on an attempt.
func NotDispatched(cause error) error { return marked{ErrNotDispatched, []error{cause}} }
