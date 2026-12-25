package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// ErrNotAccepted reports a command that did not take effect and never will.
var ErrNotAccepted = errors.New("the Runtime did not accept it")

var errUnrecorded = errors.New("the Runtime has no record of the command")

type commandLedger interface {
	GetCommand(context.Context, protocol.GetCommandRequest) (protocol.CommandLookup, error)
	RetireCommand(context.Context, protocol.RetireCommandRequest, authoring.CommandID) (*protocol.Retirement, error)
}

// command is one saved intent under the key it was first sent with.
type command struct {
	method string
	key    authoring.CommandID
	guard  authoring.ReplayGuard
}

type admission struct {
	sessionID string
	rootID    string
	itemID    string
	retired   bool
}

func (c command) lookup(ctx context.Context, source commandLedger, policy mutation.ReplayPolicy) (admission, error) {
	if !policy.SameStore(c.guard) {
		return admission{}, mutation.ErrReplayGuaranteeUnavailable
	}
	lookup, err := source.GetCommand(ctx, protocol.GetCommandRequest{Key: string(c.key), IncludeResult: new(false)})
	if err != nil {
		return admission{}, fmt.Errorf("%w: look up %s: %w", authoring.ErrCommandOutcomeUnknown, c.method, err)
	}
	switch lookup.State {
	case protocol.LookupAbsent:
		return admission{}, errors.Join(authoring.ErrCommandOutcomeUnknown, errUnrecorded)
	case protocol.LookupProcessing:
		return admission{}, conversation.ErrCommandInProgress
	case protocol.LookupExpired, protocol.LookupRetired:
		// An accepted Run command stays on record. Only a refusal expires.
		return admission{}, ErrNotAccepted
	}
	session, run, item, err := lookup.RunReferences(c.guard.Namespace(), c.method, string(c.key))
	if err != nil {
		if failure, ok := errors.AsType[protocol.Failure](err); ok && failure.Recorded() {
			return admission{}, failure
		}
		return admission{}, errors.Join(authoring.ErrCommandOutcomeUnknown, err)
	}
	return admission{sessionID: session, rootID: run, itemID: item, retired: lookup.Body != nil && lookup.Body.State == "expired"}, nil
}

// withdraw keeps a command from taking effect unless it already did. A request
// can still be on its way when the Runtime has no record of it, so its key is
// retired before anyone may send the same work again.
func (c command) withdraw(ctx context.Context, source commandLedger, policy mutation.ReplayPolicy) (admission, error) {
	for {
		found, err := c.lookup(ctx, source, policy)
		if !errors.Is(err, errUnrecorded) {
			return found, err
		}
		_, err = source.RetireCommand(ctx, protocol.RetireCommandRequest{Key: string(c.key)}, mutation.NewCommandID())
		if err == nil {
			return admission{}, ErrNotAccepted
		}
		if !errors.Is(err, conversation.ErrCommandConflict) {
			return admission{}, errors.Join(authoring.ErrCommandOutcomeUnknown, err)
		}
	}
}

// deliver goes on until the Runtime has decided. An unknown result can only be
// resolved with the original key. Attaching to whichever root happens to be
// current would claim someone else's command. While the connection is away the
// same command is sent again only if the Runtime has no record of it.
func (c command) deliver(ctx context.Context, source commandLedger, policy mutation.ReplayPolicy, dispatch func(context.Context) (admission, error)) (admission, error) {
	var cause error
	for failures := 1; policy.Replayable(c.guard); failures++ {
		sent, err := dispatch(ctx)
		if err == nil || !undecided(err) {
			return sent, err
		}
		found, lookupErr := retry.UntilReached(func(ctx context.Context) (admission, error) {
			return c.lookup(ctx, source, policy)
		})(ctx)
		if !errors.Is(lookupErr, errUnrecorded) {
			if mutation.OutcomeUnknown(lookupErr) {
				lookupErr = errors.Join(lookupErr, err)
			}
			return found, lookupErr
		}
		delay, lost, delayErr := retry.ReconnectDelay(failures, err)
		if !lost || delayErr != nil {
			cause = err
			break
		}
		if err := retry.Wait(ctx, delay); err != nil {
			return admission{}, err
		}
	}
	found, err := retry.UntilReached(func(ctx context.Context) (admission, error) {
		return c.withdraw(ctx, source, policy)
	})(ctx)
	if errors.Is(err, ErrNotAccepted) && cause != nil {
		// Its uncertainty is settled now, so only the words remain.
		err = fmt.Errorf("%w: %v", ErrNotAccepted, cause)
	}
	return found, err
}

// undecided reports an attempt that says nothing about the command itself, even
// one that never left: an earlier attempt can have used the same key.
func undecided(err error) bool {
	return mutation.OutcomeUnknown(err) || errors.Is(err, protocol.ErrInvalidResponse) ||
		errors.Is(err, conversation.ErrInvalidOpeningObservation) || errors.Is(err, conversation.ErrSteerReceiptUnavailable)
}
