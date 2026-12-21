package runtimebinding

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) write[T any](ctx context.Context, write workbench.Write, submit func(protocol.CommandOptions) (*T, error)) (*T, error) {
	store, err := r.CommandStore()
	if err != nil {
		return nil, err
	}
	claim, err := store.ClaimWrite(r.policy, write)
	if err != nil {
		return nil, err
	}
	options, err := r.originalCommandOptions(claim.CommandID)
	if err != nil {
		return nil, errors.Join(err, claim.Finish(false))
	}
	result, err := r.deliver(ctx, claim.Delivery, write.Method, options, func() (*T, error) { return submit(options) })
	settled := err == nil || mutation.DefinitelyRejected(err) || claim.Delivery == mutation.Initial &&
		(errors.Is(err, authoring.ErrCommandNotDispatched) || runtimeclient.RejectedBeforeDispatch(err))
	if cleanup := claim.Finish(settled); cleanup != nil {
		err = errors.Join(err, fmt.Errorf("settle command %s: %w", claim.CommandID, cleanup))
	}
	if !settled {
		return nil, fmt.Errorf("%s command %s: %w", write.Method, claim.CommandID, errors.Join(authoring.ErrCommandOutcomeUnknown, err))
	}
	return result, err
}

// Keep mutable preconditions in the exact request only. A repeated action
// after a successful write may observe a later target version.
func writeIntent(request any) any {
	switch value := request.(type) {
	case protocol.StartGoalRequest:
		if value.Replace != nil {
			replacement := *value.Replace
			replacement.Version = ""
			value.Replace = &replacement
		}
		value.SlotVersion = ""
		return value
	case protocol.GoalTarget:
		value.Version = ""
		return value
	case protocol.ReviseGoalRequest:
		value.Version = ""
		return value
	case protocol.SetFavoriteRequest:
		value.Version = ""
		return value
	case protocol.UpdateSessionRequest:
		value.Version = ""
		return value
	case protocol.SetSessionDefaultsRequest:
		value.Version = ""
		return value
	case protocol.SetHookTrustRequest:
		value.Version = ""
		return value
	case protocol.TestProviderRequest:
		value.Version = ""
		return value
	}
	return nil
}

func (r *Connection) submit[Request, Result any](ctx context.Context, method string, request Request, send func(context.Context, Request, protocol.CommandOptions) (*Result, error)) (*Result, error) {
	if err := protocol.ValidateWireTree(request); err != nil {
		return nil, err
	}
	write := workbench.Write{Method: method, Request: request, Intent: writeIntent(request)}
	// A digest of a secret would still make it testable offline. Require
	// confirmation of the original write before accepting a new credential.
	switch update := any(request).(type) {
	case protocol.UpdateProviderRequest:
		if update.Credential != nil {
			write.Intent, write.Request = update.Provider, nil
		}
	case protocol.ConfigurePluginRequest:
		if len(update.Inputs) != 0 {
			write.Intent, write.Request = update.ReleaseID, nil
		}
	}
	return r.write(ctx, write, func(options protocol.CommandOptions) (*Result, error) { return send(ctx, request, options) })
}
