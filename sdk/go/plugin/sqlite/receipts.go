package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"errors"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const CommandsSchema = `CREATE TABLE IF NOT EXISTS commands (id TEXT PRIMARY KEY, method TEXT NOT NULL, business_input_json TEXT NOT NULL CHECK(json_valid(business_input_json)), reply TEXT CHECK(reply IS NULL OR json_valid(reply)))`

// storedCommand is one admitted command. A nil reply means it has no end.
type storedCommand struct {
	method string
	input  string
	reply  *string
}

type rowReader interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *framesqlite.Row
}

func readCommand(ctx context.Context, rows rowReader, id string) (stored storedCommand, admitted bool, err error) {
	err = rows.QueryRowContext(ctx, `SELECT method,business_input_json,reply FROM commands WHERE id=?`, id).
		Scan(&stored.method, &stored.input, &stored.reply)
	if errors.Is(err, sql.ErrNoRows) {
		return storedCommand{}, false, nil
	}
	return stored, err == nil, err
}

func findCommand(ctx context.Context, db framesqlite.Database, id string) (stored storedCommand, admitted bool, err error) {
	if !db.Valid() {
		return storedCommand{}, false, errors.New("managed plugin: database is required")
	}
	err = db.Read(ctx, func(reader framesqlite.Reader) (err error) {
		stored, admitted, err = readCommand(ctx, reader, id)
		return err
	})
	return stored, admitted, err
}

// ReceiptStore keeps the commands of one database.
type ReceiptStore struct{ db framesqlite.Database }

func Receipts(db framesqlite.Database) ReceiptStore { return ReceiptStore{db: db} }

// Read tells that a command was never admitted when another command took its
// identity.
func (s ReceiptStore) Read(ctx context.Context, request pluginsdk.ReceiptRequest) (jsontext.Value, bool, error) {
	stored, admitted, err := findCommand(ctx, s.db, string(request.ID))
	if err != nil || !admitted {
		return nil, false, err
	}
	original, err := framevalue.ParseJSON([]byte(stored.input))
	if err != nil {
		return nil, false, err
	}
	if stored.method != request.Method || original.Digest() != request.InputDigest {
		return nil, false, nil
	}
	if stored.reply == nil {
		return nil, true, nil
	}
	return jsontext.Value(*stored.reply), true, nil
}

func (s ReceiptStore) Refuse(ctx context.Context, command frame.Invocation, refusal *frame.Refusal) error {
	reply, err := pluginsdk.EncodeReply(struct{}{}, refusal)
	if err != nil {
		return err
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		_, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO commands(id,method,business_input_json,reply) VALUES(?,?,?,?) ON CONFLICT(id) DO NOTHING`,
			command.CommandID(), command.Member(), command.Input().String(), reply.JSON().String())
		return err
	})
}
