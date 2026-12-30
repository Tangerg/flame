package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"errors"
	"path/filepath"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// The input can be large or hold a secret, and a repeated command is recognized
// by its digest alone.
const CommandsSchema = `CREATE TABLE IF NOT EXISTS commands (id TEXT PRIMARY KEY, method TEXT NOT NULL, input_digest TEXT NOT NULL, reply TEXT CHECK(reply IS NULL OR json_valid(reply)))`

// Open gives the activation a database for its command receipts and state.
// The activation closes it after its calls and background work finish.
func Open(ctx context.Context, setup backend.Setup, path string, schema ...string) (framesqlite.Database, error) {
	db, err := framesqlite.OpenSchema(ctx, path, append([]string{CommandsSchema}, schema...))
	if err != nil {
		return framesqlite.Database{}, err
	}
	if err := setup.Cleanup(filepath.Base(path), db.Close); err != nil {
		return framesqlite.Database{}, err
	}
	return db, nil
}

// storedCommand is one admitted command. A nil reply means it has no end.
type storedCommand struct {
	method string
	input  framevalue.Digest
	reply  *string
}

type rowReader interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *framesqlite.Row
}

func readCommand(ctx context.Context, rows rowReader, id string) (stored storedCommand, admitted bool, err error) {
	err = rows.QueryRowContext(ctx, `SELECT method,input_digest,reply FROM commands WHERE id=?`, id).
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

// Receipts reads the CommandsSchema table of db, so that a caller can learn how
// a command ended whose answer was lost.
func Receipts(db framesqlite.Database) ReceiptStore { return ReceiptStore{db: db} }

// Read tells that a command was never admitted when another command took its
// identity.
func (s ReceiptStore) Read(ctx context.Context, request pluginsdk.ReceiptRequest) (jsontext.Value, bool, error) {
	stored, admitted, err := findCommand(ctx, s.db, string(request.ID))
	if err != nil || !admitted {
		return nil, false, err
	}
	if stored.method != request.Method || stored.input != request.InputDigest {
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
		_, err := s.db.Executor(ctx).ExecContext(ctx, `INSERT INTO commands(id,method,input_digest,reply) VALUES(?,?,?,?) ON CONFLICT(id) DO NOTHING`,
			command.CommandID(), command.Member(), command.Input().Digest(), reply.JSON().String())
		return err
	})
}
