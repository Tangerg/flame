package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	frame "github.com/Tangerg/frame/sdk/go"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/tool"
)

const CommandsSchema = `CREATE TABLE IF NOT EXISTS commands (id TEXT PRIMARY KEY, method TEXT NOT NULL, business_input_json TEXT NOT NULL CHECK(json_valid(business_input_json)), reply TEXT CHECK(reply IS NULL OR json_valid(reply)));
CREATE VIEW IF NOT EXISTS flame_receipts AS SELECT id,method,business_input_json AS input,NULL AS digest,reply FROM commands`

var ErrCommandUnconfirmed = errors.New("managed plugin: command outcome is unconfirmed")

// The callback only persists the decision; a write error cannot become a refusal.
type CommandPlan[R any] struct {
	reply pluginsdk.EncodedReply[R]
	apply func(context.Context) error
}

func NewCommandPlan[R any](result R, apply func(context.Context) error) (CommandPlan[R], error) {
	reply, err := pluginsdk.EncodeReply(result, nil, nil)
	if err != nil {
		return CommandPlan[R]{}, err
	}
	return CommandPlan[R]{reply: reply, apply: apply}, nil
}

func (p CommandPlan[R]) validateOutput(method frame.Method) error {
	value, err := pluginsdk.DecodeReply[framevalue.JSON](p.reply.JSON().Bytes())
	if err != nil {
		return err
	}
	return method.ValidateOutput(value.Bytes())
}

func Command[P, R any](ctx context.Context, db framesqlite.Database, method, id string, admitted framevalue.JSON, classify pluginsdk.Classifier, prepare func(context.Context, P) (CommandPlan[R], error)) (R, error) {
	if prepare == nil {
		var zero R
		return zero, errors.New("managed plugin: command preparation is required")
	}
	invocation, err := frame.NewCommandInvocation(id, method, admitted)
	if err != nil {
		var zero R
		return zero, err
	}
	return Invoke(ctx, db, invocation, classify, func(ctx context.Context) (CommandPlan[R], error) {
		var input P
		if err := admitted.Decode(&input); err != nil {
			return CommandPlan[R]{}, errors.Join(frame.ErrOutcomeUnknown, err)
		}
		return prepare(ctx, input)
	})
}

// Invoke keeps the original Frame input for replay. A typed handler can
// prepare from its own projection without encoding that projection as intent.
func Invoke[R any](ctx context.Context, db framesqlite.Database, invocation frame.Invocation, classify pluginsdk.Classifier, prepare func(context.Context) (CommandPlan[R], error)) (R, error) {
	var zero R
	if !db.Valid() || invocation.Kind() != frame.Command || prepare == nil {
		return zero, errors.New("managed plugin: database, command invocation and preparation are required")
	}
	id, method, admitted := invocation.CommandID(), invocation.Member(), invocation.Input()
	var reply string
	err := db.RunIndependentTx(ctx, func(ctx context.Context) error {
		connection := db.Executor(ctx)
		stored, err := readStoredCommand(ctx, connection, id)
		if err == nil {
			if !stored.admits(method, admitted) {
				conflict, err := pluginsdk.EncodeReply(zero, frame.ErrConflict, nil)
				reply = conflict.JSON().String()
				return err
			}
			if stored.reply == nil {
				return ErrCommandUnconfirmed
			}
			reply = *stored.reply
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		decision, err := executeCommandPlan(ctx, db, classify, prepare)
		if err != nil {
			return err
		}
		reply = decision.JSON().String()
		_, err = connection.ExecContext(ctx, `INSERT INTO commands(id,method,business_input_json,reply) VALUES(?,?,?,?)`, id, method, admitted.String(), reply)
		return err
	})
	if err != nil {
		if errors.Is(err, framesqlite.ErrIndeterminate) {
			return zero, errors.Join(frame.ErrOutcomeUnknown, ErrCommandUnconfirmed, err)
		}
		return zero, errors.Join(frame.ErrOutcomeUnknown, err)
	}
	return pluginsdk.DecodeReply[R]([]byte(reply))
}

func executeCommandPlan[R any](ctx context.Context, db framesqlite.Database, classify pluginsdk.Classifier, prepare func(context.Context) (CommandPlan[R], error)) (pluginsdk.EncodedReply[R], error) {
	var plan CommandPlan[R]
	var decisionErr error
	if err := db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		plan, decisionErr = prepare(ctx)
		return nil
	}); err != nil {
		return pluginsdk.EncodedReply[R]{}, err
	}
	if decisionErr != nil {
		var zero R
		return pluginsdk.EncodeReply(zero, decisionErr, classify)
	}
	if err := plan.reply.JSON().Validate(); err != nil {
		return pluginsdk.EncodedReply[R]{}, fmt.Errorf("managed plugin: invalid command plan: %w", err)
	}
	if plan.apply != nil {
		if err := plan.apply(ctx); err != nil {
			return pluginsdk.EncodedReply[R]{}, err
		}
	}
	return plan.reply, nil
}

func CommandTool[P, R any](db framesqlite.Database, config pluginsdk.ToolConfig, method string, classify pluginsdk.Classifier, prepare func(context.Context, P) (CommandPlan[R], error)) (tool.Tool, error) {
	if !db.Valid() || prepare == nil {
		return nil, errors.New("managed plugin: command Tool requires a database and preparation")
	}
	return pluginsdk.NewCommandTool(config, pluginsdk.ToolCommand[P, R]{
		Method: method,
		Execute: func(ctx context.Context, invocation frame.Invocation, input P) (R, error) {
			return Invoke(ctx, db, invocation, classify, func(ctx context.Context) (CommandPlan[R], error) {
				return prepare(ctx, input)
			})
		},
	})
}

// CommandImplementation retains each command's reply under its Frame command
// identity, so a lost reply can be read back through the receipts export.
func CommandImplementation[P, R any](db framesqlite.Database, method frame.TypedMethod[P, R], classify pluginsdk.Classifier, prepare func(context.Context, P) (CommandPlan[R], error)) (frame.Implementation, error) {
	definition := method.Method()
	if !db.Valid() || prepare == nil || definition.Kind() != frame.Command {
		return frame.Implementation{}, errors.New("managed plugin: database, command method and command preparation are required")
	}
	return method.ImplementInvocation(func(ctx context.Context, invocation frame.Invocation, input P) (R, error) {
		return Invoke(ctx, db, invocation, classify, func(ctx context.Context) (CommandPlan[R], error) {
			plan, err := prepare(ctx, input)
			if err != nil {
				return CommandPlan[R]{}, err
			}
			if err := plan.validateOutput(definition); err != nil {
				return CommandPlan[R]{}, errors.Join(frame.ErrOutcomeUnknown, err)
			}
			return plan, nil
		})
	})
}

func validateCommandIdentity(db framesqlite.Database, method, id string) error {
	if !db.Valid() || !frame.ValidName(method) {
		return errors.New("managed plugin: database and valid method identity are required")
	}
	if err := pluginsdk.CommandID(id).Validate(); err != nil {
		return fmt.Errorf("managed plugin: %w", err)
	}
	return nil
}

func ReadReceipt(ctx context.Context, db framesqlite.Database, input pluginsdk.ReceiptRequest) (pluginsdk.Receipt, error) {
	if !db.Valid() {
		return pluginsdk.Receipt{}, errors.New("managed plugin: database is required")
	}
	if err := input.Validate(); err != nil {
		return pluginsdk.Receipt{}, err
	}
	var stored storedCommand
	err := db.Read(ctx, func(reader framesqlite.Reader) error {
		var err error
		stored, err = readStoredCommand(ctx, reader, string(input.ID))
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return pluginsdk.Receipt{}, nil
	}
	if err != nil {
		return pluginsdk.Receipt{}, err
	}
	admitted, err := framevalue.ParseJSON([]byte(stored.input))
	if err != nil {
		return pluginsdk.Receipt{}, err
	}
	if stored.method != input.Method || admitted.Digest() != input.InputDigest {
		return pluginsdk.Receipt{}, frame.ErrConflict
	}
	if stored.reply == nil {
		return pluginsdk.Receipt{}, nil
	}
	return pluginsdk.Receipt{Reply: []byte(*stored.reply)}, nil
}

func Receipts(db framesqlite.Database) pluginsdk.ReceiptReader {
	return func(ctx context.Context, request pluginsdk.ReceiptRequest) (pluginsdk.Receipt, error) {
		return ReadReceipt(ctx, db, request)
	}
}
