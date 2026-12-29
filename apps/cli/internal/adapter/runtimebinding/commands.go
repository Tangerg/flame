package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/application/journal"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (c *Connection) GetCommand(ctx context.Context, query protocol.GetCommandRequest) (protocol.CommandLookup, error) {
	result, err := c.client.GetCommand(ctx, query)
	if err != nil {
		return protocol.CommandLookup{}, classifyError(err)
	}
	if result == nil || result.Key != query.Key {
		return protocol.CommandLookup{}, runtimeContractViolation("command lookup returned the wrong key")
	}
	return *result, nil
}

func (c *Connection) RetireCommand(ctx context.Context, request protocol.RetireCommandRequest, id mutation.CommandID) (*protocol.Retirement, error) {
	value, err := c.client.RetireCommand(ctx, request, c.commandOptions(id))
	if err != nil {
		return nil, classifyError(err)
	}
	if value == nil || value.Key != request.Key {
		return nil, runtimeContractViolation("retire command returned a different decision")
	}
	return value, nil
}

func (c *Connection) commandOptions(id mutation.CommandID) protocol.CommandOptions {
	return protocol.CommandOptions{IdempotencyKey: string(id), IdempotencyNamespace: c.policy.Scope()}
}

// delivery learns the result of a command from the answer to its request or
// from the Runtime's record of it. Whatever send returns without an answer
// tells whether the request left, so a check of the answer belongs in Reading.
func (c *Connection) delivery[T any](
	send func(context.Context, protocol.CommandOptions) (T, error),
	recorded func(record protocol.CommandLookup, scope, key string) (T, error),
) mutation.Delivery[T] {
	return mutation.Delivery[T]{
		Settlement: mutation.Settlement[T]{Ledger: c, Policy: c.policy, Recorded: func(id mutation.CommandID, record protocol.CommandLookup) (T, error) {
			result, err := recorded(record, c.policy.Scope(), string(id))
			return result, classifyError(err)
		}},
		Send: func(ctx context.Context, id mutation.CommandID) (T, error) {
			result, err := send(ctx, c.commandOptions(id))
			return result, attemptError(err)
		},
	}
}

func resultOf[T any](method string) func(protocol.CommandLookup, string, string) (*T, error) {
	return func(record protocol.CommandLookup, scope, key string) (*T, error) {
		return record.Result[T](scope, method, key)
	}
}

func (c *Connection) command[Request, T any](method string, request Request, send func(context.Context, Request, protocol.CommandOptions) (*T, error)) mutation.Delivery[*T] {
	return c.delivery(func(ctx context.Context, options protocol.CommandOptions) (*T, error) {
		if err := protocol.ValidateWireTree(request); err != nil {
			return nil, err
		}
		return send(ctx, request, options)
	}, resultOf[T](method))
}

func (c *Connection) carryOut[T any](ctx context.Context, write journal.Write, delivery mutation.Delivery[T]) (T, error) {
	commands, err := c.Journal()
	if err != nil {
		var none T
		return none, err
	}
	return commands.Submit(ctx, write, delivery)
}

// ask is for a command that changes nothing, so each one asks anew. Nothing has
// to know how one ended whose answer is missing.
func (c *Connection) ask[Request, T any](ctx context.Context, method string, request Request, send func(context.Context, Request, protocol.CommandOptions) (*T, error)) (*T, error) {
	return c.command(method, request, send).Begin(ctx, c.policy.NewCommand())
}

// submit creates something, or does what is done once and for all. The same
// request without an answer is the same action.
func (c *Connection) submit[Request, T any](ctx context.Context, method string, request Request, send func(context.Context, Request, protocol.CommandOptions) (*T, error)) (*T, error) {
	return c.carryOut(ctx, journal.Write{Method: method, Action: request}, c.command(method, request, send))
}

// change gives the subject another state. An earlier change of it without an
// answer comes to its end first.
func (c *Connection) change[Request, T any](ctx context.Context, method string, subject any, request Request, send func(context.Context, Request, protocol.CommandOptions) (*T, error)) (*T, error) {
	return c.carryOut(ctx, journal.Write{Method: method, Action: subject, Request: request}, c.command(method, request, send))
}
