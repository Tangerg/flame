package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// Admission describes one observation of a command. It never advances with
// later settlement. The database owns the receipt across calls and restarts.
type Admission[R any] struct {
	db         framesqlite.Database
	id, method string
	input      framevalue.JSON
	fresh      bool
	reply      *string
}

func AdmitCommand[R any](ctx context.Context, db framesqlite.Database, method, id string, input framevalue.JSON, validateNew func(context.Context) error) (*Admission[R], error) {
	if err := validateCommandIdentity(db, method, id); err != nil {
		return nil, err
	}
	if err := input.Validate(); err != nil {
		return nil, err
	}
	admission := &Admission[R]{db: db, id: id, method: method, input: input}
	err := db.RunInTx(ctx, func(ctx context.Context) error {
		connection := db.Executor(ctx)
		stored, err := readStoredCommand(ctx, connection, id)
		if err == nil {
			if !stored.admits(method, input) {
				return frame.ErrConflict
			}
			admission.reply = stored.reply
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if validateNew != nil {
			if err := validateNew(ctx); err != nil {
				return err
			}
		}
		if _, err := connection.ExecContext(ctx, `INSERT INTO commands(id,method,business_input_json,reply) VALUES(?,?,?,NULL)`, id, method, input.String()); err != nil {
			return err
		}
		admission.fresh = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	return admission, nil
}

func ResumeCommand[R any](ctx context.Context, db framesqlite.Database, method, id string) (*Admission[R], error) {
	if err := validateCommandIdentity(db, method, id); err != nil {
		return nil, err
	}
	var stored storedCommand
	if err := db.Read(ctx, func(reader framesqlite.Reader) error {
		var err error
		stored, err = readStoredCommand(ctx, reader, id)
		return err
	}); err != nil {
		return nil, err
	}
	if stored.method != method {
		return nil, frame.ErrConflict
	}
	input, err := framevalue.ParseJSON([]byte(stored.input))
	if err != nil {
		return nil, err
	}
	if input.String() != stored.input {
		return nil, errors.New("managed plugin: retained input is not canonical")
	}
	return &Admission[R]{db: db, id: id, method: method, input: input, reply: stored.reply}, nil
}

func (c *Admission[R]) BelongsTo(db framesqlite.Database, method, id string) bool {
	return c.db == db && c.method == method && c.id == id
}

func (c *Admission[R]) Input() framevalue.JSON { return c.input }

func (c *Admission[R]) NewlyAdmitted() bool { return c.fresh }

func (c *Admission[R]) Settled() bool { return c.reply != nil }

func (c *Admission[R]) Replay() (R, error) {
	return c.ReplayWith(pluginsdk.DecodeReply[R])
}

// ReplayWith applies the same contract-specific decoder as the installed Tool.
func (c *Admission[R]) ReplayWith(decode func([]byte) (R, error)) (R, error) {
	if !c.Settled() {
		var zero R
		return zero, ErrCommandUnconfirmed
	}
	return decode([]byte(*c.reply))
}

const externalSettlementTimeout = 10 * time.Second

func (c *Admission[R]) SettleExternal(ctx context.Context, reply pluginsdk.EncodedReply[R], record func(context.Context) error) error {
	settlement, cancel := context.WithTimeout(context.WithoutCancel(ctx), externalSettlementTimeout)
	defer cancel()
	return c.complete(settlement, reply, record, framesqlite.Database.RunIndependentTx)
}

func (c *Admission[R]) Complete(ctx context.Context, reply pluginsdk.EncodedReply[R]) error {
	return c.complete(ctx, reply, nil, framesqlite.Database.RunInTx)
}

type replyTransaction func(framesqlite.Database, context.Context, func(context.Context) error) error

func (c *Admission[R]) complete(ctx context.Context, reply pluginsdk.EncodedReply[R], record func(context.Context) error, transact replyTransaction) error {
	if c == nil {
		return errors.New("managed plugin: command admission is required")
	}
	if err := validateCommandIdentity(c.db, c.method, c.id); err != nil {
		return err
	}
	if err := reply.JSON().Validate(); err != nil {
		return errors.Join(frame.ErrOutcomeUnknown, err)
	}
	err := transact(c.db, ctx, func(ctx context.Context) error {
		original, err := c.readReply(ctx)
		if err != nil {
			return err
		}
		if original != nil {
			if *original != reply.JSON().String() {
				return frame.ErrConflict
			}
			return nil
		}
		if record != nil {
			if err := record(ctx); err != nil {
				return err
			}
		}
		return c.storeReply(ctx, reply)
	})
	if err != nil {
		return errors.Join(frame.ErrOutcomeUnknown, err)
	}
	return nil
}

func (c *Admission[R]) readReply(ctx context.Context) (*string, error) {
	stored, err := readStoredCommand(ctx, c.db.Executor(ctx), c.id)
	if err != nil {
		return nil, err
	}
	if !stored.admits(c.method, c.input) {
		return nil, frame.ErrConflict
	}
	return stored.reply, nil
}

func (c *Admission[R]) storeReply(ctx context.Context, reply pluginsdk.EncodedReply[R]) error {
	result, err := c.db.Executor(ctx).ExecContext(ctx, `UPDATE commands SET reply=? WHERE id=? AND reply IS NULL`, reply.JSON().String(), c.id)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return errors.New("managed plugin: command admission changed inside its settlement transaction")
	}
	return nil
}

func CompleteExternalCommand[R any](ctx context.Context, command *Admission[R], classify pluginsdk.Classifier, prepare func(context.Context) (CommandPlan[R], error)) (R, error) {
	settlement, cancel := context.WithTimeout(context.WithoutCancel(ctx), externalSettlementTimeout)
	defer cancel()
	return CompleteCommand(settlement, command, classify, prepare)
}

func CompleteCommand[R any](ctx context.Context, command *Admission[R], classify pluginsdk.Classifier, prepare func(context.Context) (CommandPlan[R], error)) (R, error) {
	var zero R
	if command == nil || prepare == nil {
		return zero, errors.New("managed plugin: command admission and preparation are required")
	}
	if err := validateCommandIdentity(command.db, command.method, command.id); err != nil {
		return zero, err
	}
	var reply string
	err := command.db.RunIndependentTx(ctx, func(ctx context.Context) error {
		original, err := command.readReply(ctx)
		if err != nil {
			return err
		}
		if original != nil {
			reply = *original
			return nil
		}
		decision, err := executeCommandPlan(ctx, command.db, classify, prepare)
		if err != nil {
			return err
		}
		reply = decision.JSON().String()
		return command.storeReply(ctx, decision)
	})
	if err != nil {
		return zero, errors.Join(frame.ErrOutcomeUnknown, err)
	}
	return pluginsdk.DecodeReply[R]([]byte(reply))
}
