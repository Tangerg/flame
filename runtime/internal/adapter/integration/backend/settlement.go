package backend

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	framewire "github.com/Tangerg/frame/sdk/go/wire"
)

// receiptWait bounds how long a caller waits to learn how a command ended
// whose answer was lost.
const receiptWait = 15 * time.Second

var errReceiptLate = errors.New("the plugin did not state in time how the command ended")

// settle sends one command and returns how it ended. A lost answer does not
// lose the end, because the backend retains it for this process and for its
// successor. ctx ends only the wait for the answer. The error asserts
// frame.ErrOutcomeUnknown when a command was sent whose end nobody could state.
func settle[T any](ctx context.Context, lease *Lease, export string, send func(context.Context, frame.Service) (T, error), read func(context.Context, *Lease) (T, error), scoped ...frame.Implementation) (T, error) {
	waiting, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	var end T
	var unread error
	sent := lease.Call(waiting, export, func(held context.Context, service frame.Service) error {
		sending, stop := within(ctx, held)
		defer stop()
		var err error
		if end, err = send(sending, service); !errors.Is(err, frame.ErrOutcomeUnknown) {
			return err
		}
		// The command may still run and call its host, so this call stays open
		// until the backend has stated the end.
		time.AfterFunc(receiptWait, cancel)
		if end, unread = read(held, lease); unread == nil {
			return nil
		}
		return err
	}, scoped...)
	if unread == nil {
		return end, sent
	}
	if _, answered := errors.AsType[*framewire.Problem](unread); !answered {
		if end, unread = readSuccessor(waiting, lease, read); unread == nil {
			return end, nil
		}
	}
	if waiting.Err() != nil {
		unread = errReceiptLate
	}
	return end, errors.Join(sent, unread)
}

// readSuccessor asks the instance that takes over from a process that died.
func readSuccessor[T any](ctx context.Context, lease *Lease, read func(context.Context, *Lease) (T, error)) (T, error) {
	var zero T
	select {
	case <-ctx.Done():
	case <-lease.Withdrawn:
	}
	if err := frame.ContextError(ctx); err != nil {
		return zero, err
	}
	// A successor starts only after every use of the dead instance has ended.
	lease.Release(ctx)
	successor, err := lease.backends.Borrow(ctx, lease.actor.InstallationID())
	if err != nil {
		return zero, err
	}
	defer successor.Release(ctx)
	return read(ctx, successor)
}

// Command sends a contribution's command under the invocation that ctx carries.
// It fails only while nobody can learn how the command ended.
func (l *Lease) Command(ctx context.Context, contribution plugin.ContributionID, method frame.Method, input framevalue.JSON, emit frame.Send[framevalue.JSON], scoped ...frame.Implementation) (plugins.CommandEnd, error) {
	caller, found := framecall.InvocationFrom(ctx)
	if !found {
		return plugins.CommandEnd{Failure: errInvocationRequired}, nil
	}
	invocation, err := frame.NewCommandInvocation(caller.ID, method.Name(), input)
	if err != nil {
		return plugins.CommandEnd{Failure: err}, nil
	}
	end, err := settle(ctx, l, contribution.String(),
		func(ctx context.Context, service frame.Service) (plugins.CommandEnd, error) {
			var output framevalue.JSON
			var err error
			if emit == nil {
				output, err = service.Invoke(ctx, invocation)
			} else {
				output, err = service.Stream(ctx, invocation, emit)
			}
			return plugins.CommandEnd{Output: output}, err
		},
		func(ctx context.Context, lease *Lease) (plugins.CommandEnd, error) {
			end, err := lease.End(ctx, method.Name(), input.Digest())
			return end.Under(method), err
		}, scoped...)
	switch {
	case err == nil:
		return end, nil
	case errors.Is(err, frame.ErrOutcomeUnknown):
		return plugins.CommandEnd{}, errors.Join(plugin.ErrCommandUnconfirmed, err)
	default:
		return plugins.CommandEnd{Failure: err}, nil
	}
}

// Command is Lease.Command for a typed method. A failure that the backend
// settled on is an error like an end that nobody can learn.
func Command[P, R any](ctx context.Context, lease *Lease, contribution plugin.ContributionID, method frame.TypedMethod[P, R], input P, scoped ...frame.Implementation) (R, error) {
	var value R
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return value, err
	}
	end, err := lease.Command(ctx, contribution, method.Method(), admitted, nil, scoped...)
	if err != nil {
		return value, err
	}
	return decodeEnd[R](end)
}

func decodeEnd[R any](end plugins.CommandEnd) (R, error) {
	var value R
	output, err := end.Result()
	if err != nil {
		return value, err
	}
	err = output.Decode(&value)
	return value, err
}

// Stated reports whether err is how a command ended rather than a failure to
// learn it. Whoever sent the command under a lasting identity can send it again
// after any other error, and its backend answers with the first decision.
func Stated(err error) bool {
	_, refused := frame.RefusalOf(err)
	return refused || plugin.OutcomeLost(err)
}

// End reads how the command of ctx's invocation ended. It fails while the
// backend cannot tell, such as when it still works on the command itself.
func (l *Lease) End(ctx context.Context, method string, input framevalue.Digest) (plugins.CommandEnd, error) {
	caller, found := framecall.InvocationFrom(ctx)
	if !found {
		return plugins.CommandEnd{}, errInvocationRequired
	}
	get, err := pluginsdk.ReceiptMethod()
	if err != nil {
		return plugins.CommandEnd{}, err
	}
	var receipt pluginsdk.Receipt
	err = l.read(ctx, backend.ReceiptsExport, func(ctx context.Context, receipts frame.Service) error {
		var err error
		receipt, err = get.Query(ctx, receipts, pluginsdk.ReceiptRequest{ID: pluginsdk.CommandID(caller.ID), Method: method, InputDigest: input})
		return err
	})
	if err != nil {
		return plugins.CommandEnd{}, err
	}
	output, failure := pluginsdk.DecodeReply[framevalue.JSON](receipt.Reply)
	return plugins.CommandEnd{Output: output, Failure: failure}, nil
}

// End is Lease.End for a typed method.
func End[P, R any](ctx context.Context, lease *Lease, method frame.TypedMethod[P, R], input P) (R, error) {
	var value R
	admitted, err := framevalue.EncodeJSON(input)
	if err != nil {
		return value, err
	}
	end, err := lease.End(ctx, method.Method().Name(), admitted.Digest())
	if err != nil {
		return value, errors.Join(plugin.ErrCommandUnconfirmed, err)
	}
	return decodeEnd[R](end.Under(method.Method()))
}
