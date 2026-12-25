package sqlite

import (
	"context"
	"errors"
	"fmt"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

var errInterrupted = fmt.Errorf("managed plugin: the command was interrupted: %w", frame.ErrOutcomeUnknown)

// repeated answers a command that was admitted before.
func repeated[R any](stored storedCommand, command frame.Invocation) (R, error) {
	var zero R
	if stored.method != command.Member() || stored.input != command.Input().String() {
		return zero, pluginsdk.Refuse(frame.ErrConflict, nil)
	}
	if stored.reply == nil {
		return zero, errInterrupted
	}
	return pluginsdk.DecodeReply[R]([]byte(*stored.reply))
}

// admit records a command before anything is done for it, or returns the answer
// to one that was admitted before. accept joins the transaction, and its error
// admits nothing.
func admit[R any](ctx context.Context, db framesqlite.Database, command frame.Invocation, accept func(context.Context) error) (earlier func() (R, error), err error) {
	if !db.Valid() || command.Kind() != frame.Command {
		return nil, errors.New("managed plugin: database and command invocation are required")
	}
	err = db.RunInTx(ctx, func(ctx context.Context) error {
		connection := db.Executor(ctx)
		stored, admitted, err := readCommand(ctx, connection, command.CommandID())
		if err != nil {
			return err
		}
		if admitted {
			earlier = func() (R, error) { return repeated[R](stored, command) }
			return nil
		}
		if accept != nil {
			if err := accept(ctx); err != nil {
				return err
			}
		}
		_, err = connection.ExecContext(ctx, `INSERT INTO commands(id,method,business_input_json,reply) VALUES(?,?,?,NULL)`, command.CommandID(), command.Member(), command.Input().String())
		return err
	})
	return earlier, err
}

// settle retains how an admitted command ended together with the write of its
// plan.
func settle[R any](ctx context.Context, db framesqlite.Database, command frame.Invocation, plan CommandPlan[R]) error {
	reply := plan.reply.JSON()
	if err := reply.Validate(); err != nil {
		return fmt.Errorf("managed plugin: invalid command plan: %w", err)
	}
	return db.RunInTx(ctx, func(ctx context.Context) error {
		result, err := db.Executor(ctx).ExecContext(ctx, `UPDATE commands SET reply=? WHERE id=? AND reply IS NULL`, reply.String(), command.CommandID())
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return errors.Join(err, errors.New("managed plugin: the command has already ended"))
		}
		if plan.apply == nil {
			return nil
		}
		return plan.apply(ctx)
	})
}
