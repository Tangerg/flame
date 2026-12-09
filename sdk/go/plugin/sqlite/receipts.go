package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"

	"github.com/Tangerg/frame/sdk/go"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const CommandsSchema = `CREATE TABLE IF NOT EXISTS commands (id TEXT PRIMARY KEY, method TEXT NOT NULL, business_input_json TEXT NOT NULL CHECK(json_valid(business_input_json)), reply TEXT CHECK(reply IS NULL OR json_valid(reply)))`

var ErrCommandUnconfirmed = errors.New("managed plugin: command outcome is unconfirmed")

// The callback only persists the decision; a write error cannot become a refusal.
type CommandPlan[R any] struct {
	reply framevalue.JSON
	apply func(context.Context) error
}

func NewCommandPlan[R any](result R, apply func(context.Context) error) (CommandPlan[R], error) {
	if err := framevalue.ValidateType(reflect.TypeFor[R]()); err != nil {
		return CommandPlan[R]{}, errors.Join(pluginmcp.ErrOutcomeUnconfirmed, err)
	}
	reply, err := pluginmcp.EncodeReply(result, nil, nil)
	if err != nil {
		return CommandPlan[R]{}, errors.Join(pluginmcp.ErrOutcomeUnconfirmed, err)
	}
	return CommandPlan[R]{reply: reply, apply: apply}, nil
}

func (p CommandPlan[R]) validateOutput(method *frame.Method) error {
	value, err := pluginmcp.DecodeReply[framevalue.JSON](p.reply.Bytes())
	if err != nil {
		return err
	}
	return method.ValidateOutput(value.Bytes())
}

func Command[P, R any](ctx context.Context, db framesqlite.Database, method, id string, admitted framevalue.JSON, classify pluginmcp.Classifier, prepare func(context.Context, P) (CommandPlan[R], error)) (R, error) {
	var zero R
	if err := validateCommandIdentity(db, method, id); err != nil {
		return zero, err
	}
	if prepare == nil {
		return zero, errors.New("managed plugin: command preparation is required")
	}
	if err := admitted.Validate(); err != nil {
		return zero, err
	}
	var reply []byte
	err := db.RunIndependentTx(ctx, func(ctx context.Context) error {
		connection := db.Executor(ctx)
		stored, err := readStoredCommand(ctx, connection, id)
		if err == nil {
			if !stored.admits(method, admitted) {
				conflict, err := pluginmcp.EncodeReply(zero, framecall.ErrConflict, nil)
				reply = conflict.Bytes()
				return err
			}
			reply = stored.reply
			if len(reply) == 0 {
				return ErrCommandUnconfirmed
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// The retained request is the only input authority; a separate typed argument
		// would allow effects that disagree with their receipt. A model Tool retains
		// its snake_case arguments, which decode through the wire projection.
		input, err := pluginsdk.DecodeInput[P](admitted)
		if err != nil {
			return err
		}
		reply, err = executeCommandPlan(ctx, db, classify, func(ctx context.Context) (CommandPlan[R], error) {
			return prepare(ctx, input)
		})
		if err != nil {
			return err
		}
		_, err = connection.ExecContext(ctx, `INSERT INTO commands(id,method,business_input_json,reply) VALUES(?,?,?,?)`, id, method, admitted.String(), string(reply))
		return err
	})
	if err != nil {
		if errors.Is(err, framesqlite.ErrIndeterminate) {
			return zero, errors.Join(pluginmcp.ErrOutcomeUnconfirmed, ErrCommandUnconfirmed, err)
		}
		return zero, errors.Join(pluginmcp.ErrOutcomeUnconfirmed, err)
	}
	return pluginmcp.DecodeReply[R](reply)
}

func executeCommandPlan[R any](ctx context.Context, db framesqlite.Database, classify pluginmcp.Classifier, prepare func(context.Context) (CommandPlan[R], error)) ([]byte, error) {
	var plan CommandPlan[R]
	var decisionErr error
	if err := db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		plan, decisionErr = prepare(ctx)
		return nil
	}); err != nil {
		return nil, err
	}
	if decisionErr != nil {
		var zero R
		outcome, err := pluginmcp.EncodeReply(zero, decisionErr, classify)
		return outcome.Bytes(), err
	}
	if err := plan.reply.Validate(); err != nil {
		return nil, fmt.Errorf("managed plugin: invalid command plan: %w", err)
	}
	if plan.apply != nil {
		if err := plan.apply(ctx); err != nil {
			return nil, err
		}
	}
	return plan.reply.Bytes(), nil
}

func RegisterCommand[P, R any](server *pluginmcp.Backend, db framesqlite.Database, method *pluginmcp.Method[P, R], classify pluginmcp.Classifier, prepare func(context.Context, *sdk.ServerSession, P) (CommandPlan[R], error)) error {
	if method == nil || server == nil || !db.Valid() || prepare == nil {
		return errors.New("managed plugin: backend, database, method and command preparation are required")
	}
	definition := method.Definition()
	if definition.Kind() != frame.Command {
		return errors.New("managed plugin: command method is required")
	}
	return method.RegisterServer(server, nil, func(ctx context.Context, session *sdk.ServerSession, command pluginmcp.Command[P]) (R, error) {
		admitted, err := command.RequestInput()
		if err != nil {
			var zero R
			return zero, err
		}
		return Command(ctx, db, definition.Name(), string(command.ID), admitted, classify, func(ctx context.Context, input P) (CommandPlan[R], error) {
			plan, err := prepare(ctx, session, input)
			if err != nil {
				return CommandPlan[R]{}, err
			}
			if err := plan.validateOutput(definition); err != nil {
				return CommandPlan[R]{}, errors.Join(pluginmcp.ErrOutcomeUnconfirmed, err)
			}
			return plan, nil
		})
	})
}

func validateCommandIdentity(db framesqlite.Database, method, id string) error {
	if !db.Valid() || !frame.ValidName(method) {
		return errors.New("managed plugin: database and valid method identity are required")
	}
	if err := pluginmcp.CommandID(id).Validate(); err != nil {
		return fmt.Errorf("managed plugin: %w", err)
	}
	return nil
}

func RegisterReceipts(server *pluginmcp.Backend, db framesqlite.Database) error {
	if server == nil || !db.Valid() {
		return errors.New("managed plugin: backend and database are required")
	}
	method, err := pluginmcp.ReceiptQuery()
	if err != nil {
		return err
	}
	return method.RegisterServer(server, nil, func(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[pluginmcp.ReceiptRequest]) (pluginmcp.Receipt, error) {
		return ReadReceipt(ctx, db, command.Input)
	})
}

func ReadReceipt(ctx context.Context, db framesqlite.Database, input pluginmcp.ReceiptRequest) (pluginmcp.Receipt, error) {
	if !db.Valid() {
		return pluginmcp.Receipt{}, errors.New("managed plugin: database is required")
	}
	if err := input.Validate(); err != nil {
		return pluginmcp.Receipt{}, err
	}
	var stored storedCommand
	err := db.Read(ctx, func(reader framesqlite.Reader) error {
		var err error
		stored, err = readStoredCommand(ctx, reader, string(input.ID))
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return pluginmcp.Receipt{}, nil
	}
	if err != nil {
		return pluginmcp.Receipt{}, err
	}
	admitted, err := framevalue.ParseJSON([]byte(stored.input))
	if err != nil {
		return pluginmcp.Receipt{}, err
	}
	if stored.method != input.Method || admitted.Digest() != input.InputDigest {
		return pluginmcp.Receipt{}, framecall.ErrConflict
	}
	return pluginmcp.Receipt{Found: len(stored.reply) != 0, Reply: stored.reply}, nil
}
