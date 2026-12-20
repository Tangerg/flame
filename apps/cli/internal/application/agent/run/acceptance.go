package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type commandReader interface {
	GetCommand(context.Context, protocol.GetCommandRequest) (protocol.CommandLookup, error)
}

type admission struct {
	sessionID string
	rootID    string
	itemID    string
	retired   bool
}

func readAdmission(ctx context.Context, source commandReader, method string, key authoring.CommandID, guard authoring.ReplayGuard, policy mutation.ReplayPolicy) (admission, error) {
	if !policy.SameStore(guard) {
		return admission{}, mutation.ErrReplayGuaranteeUnavailable
	}
	lookup, err := source.GetCommand(ctx, protocol.GetCommandRequest{Key: string(key), IncludeResult: new(false)})
	if err != nil {
		return admission{}, fmt.Errorf("%w: look up %s: %w", authoring.ErrCommandOutcomeUnknown, method, err)
	}
	session, run, item, err := lookup.RunReferences(guard.Namespace(), method, string(key))
	if err != nil {
		if failure, ok := errors.AsType[protocol.Failure](err); ok && failure.Recorded() {
			return admission{}, failure
		}
		return admission{}, errors.Join(authoring.ErrCommandOutcomeUnknown, err)
	}
	return admission{sessionID: session, rootID: run, itemID: item, retired: lookup.Body != nil && lookup.Body.State == "expired"}, nil
}

// An unknown result can only be resolved with the original key. Attaching to
// whichever root happens to be current would claim someone else's command.
func admit(ctx context.Context, source commandReader, method string, key authoring.CommandID, guard authoring.ReplayGuard, policy mutation.ReplayPolicy, dispatch func(context.Context) (admission, error)) (admission, error) {
	if dispatch == nil {
		return readAdmission(ctx, source, method, key, guard, policy)
	}
	if err := policy.Admit(guard); err != nil {
		return admission{}, err
	}
	result, err := dispatch(ctx)
	if err == nil {
		return result, nil
	}
	if !mutation.AcknowledgementUncertain(err) && !errors.Is(err, protocol.ErrInvalidResponse) && !errors.Is(err, conversation.ErrInvalidOpeningObservation) && !errors.Is(err, conversation.ErrSteerReceiptUnavailable) {
		return admission{}, err
	}
	recovered, lookupErr := readAdmission(ctx, source, method, key, guard, policy)
	if lookupErr != nil {
		if mutation.OutcomeUnknown(lookupErr) {
			return admission{}, errors.Join(lookupErr, err)
		}
		return admission{}, lookupErr
	}
	return recovered, nil
}
