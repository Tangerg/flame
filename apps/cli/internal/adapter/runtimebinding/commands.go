package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) GetCommand(ctx context.Context, query protocol.GetCommandRequest) (protocol.CommandLookup, error) {
	result, err := r.client.GetCommand(ctx, query)
	if err != nil {
		return protocol.CommandLookup{}, classifyError(err)
	}
	if result == nil || result.Key != query.Key {
		return protocol.CommandLookup{}, runtimeContractViolation("command lookup returned the wrong key")
	}
	return *result, nil
}

func (r *Connection) RetireCommand(ctx context.Context, request protocol.RetireCommandRequest, id mutation.CommandID) (*protocol.Retirement, error) {
	value, err := r.client.RetireCommand(ctx, request, r.commandOptions(id))
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.Key != request.Key {
		return nil, runtimeContractViolation("retire command returned a different decision")
	}
	return value, nil
}

func (r *Connection) commandOptions(id mutation.CommandID) protocol.CommandOptions {
	return protocol.CommandOptions{IdempotencyKey: string(id), IdempotencyNamespace: r.policy.Scope()}
}

// delivery learns the result of a command from the answer to its request or
// from the Runtime's record of it. Whatever send returns without an answer
// tells whether the request left, so a check of the answer belongs in Reading.
func (r *Connection) delivery[T any](
	send func(context.Context, protocol.CommandOptions) (T, error),
	recorded func(record protocol.CommandLookup, scope, key string) (T, error),
) mutation.Delivery[T] {
	return mutation.Delivery[T]{
		Settlement: mutation.Settlement[T]{Ledger: r, Policy: r.policy, Recorded: func(id mutation.CommandID, record protocol.CommandLookup) (T, error) {
			result, err := recorded(record, r.policy.Scope(), string(id))
			return result, classifyError(err)
		}},
		Send: func(ctx context.Context, id mutation.CommandID) (T, error) {
			result, err := send(ctx, r.commandOptions(id))
			return result, attemptError(err)
		},
	}
}

func resultOf[T any](method string) func(protocol.CommandLookup, string, string) (*T, error) {
	return func(record protocol.CommandLookup, scope, key string) (*T, error) {
		return record.Result[T](scope, method, key)
	}
}

func (r *Connection) command[Request, T any](method string, request Request, send func(context.Context, Request, protocol.CommandOptions) (*T, error)) mutation.Delivery[*T] {
	return r.delivery(func(ctx context.Context, options protocol.CommandOptions) (*T, error) {
		if err := protocol.ValidateWireTree(request); err != nil {
			return nil, err
		}
		return send(ctx, request, options)
	}, resultOf[T](method))
}

func (r *Connection) carryOut[T any](ctx context.Context, write journal.Write, delivery mutation.Delivery[T]) (T, error) {
	commands, err := r.Journal()
	if err != nil {
		var none T
		return none, err
	}
	return commands.Submit(ctx, write, delivery)
}

// ask is for a command that changes nothing, so each one asks anew. Nothing has
// to know how one ended whose answer is missing.
func (r *Connection) ask[Request, T any](ctx context.Context, method string, request Request, send func(context.Context, Request, protocol.CommandOptions) (*T, error)) (*T, error) {
	return r.command(method, request, send).Begin(ctx, r.policy.NewCommand())
}

// submit creates something, or does what is done once and for all. The same
// request without an answer is the same action.
func (r *Connection) submit[Request, T any](ctx context.Context, method string, request Request, send func(context.Context, Request, protocol.CommandOptions) (*T, error)) (*T, error) {
	return r.carryOut(ctx, journal.Write{Method: method, Action: request}, r.command(method, request, send))
}

// change gives the subject another state. An earlier change of it without an
// answer comes to its end first.
func (r *Connection) change[Request, T any](ctx context.Context, method string, subject any, request Request, send func(context.Context, Request, protocol.CommandOptions) (*T, error)) (*T, error) {
	return r.carryOut(ctx, journal.Write{Method: method, Action: subject, Request: request}, r.command(method, request, send))
}
