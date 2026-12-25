package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/plugin"
	pluginsqlite "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	"github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestUndecodableCommandReplyCannotCommitAnEffect(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "commands.db")
	schema := []string{pluginsqlite.CommandsSchema, "CREATE TABLE effects (id TEXT PRIMARY KEY)"}
	db, err := sqlite.OpenSchema(ctx, path, schema)
	if err != nil {
		t.Fatal(err)
	}
	input, err := framevalue.EncodeJSON(struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	command := func(id string) frame.Invocation {
		invocation, err := frame.NewCommandInvocation(id, "record", input)
		if err != nil {
			t.Fatal(err)
		}
		return invocation
	}
	record := func(id string) func(context.Context) (pluginsqlite.CommandPlan[*int], error) {
		return func(context.Context) (pluginsqlite.CommandPlan[*int], error) {
			return pluginsqlite.NewCommandPlan[*int](nil, func(ctx context.Context) error {
				_, err := db.Executor(ctx).ExecContext(ctx, "INSERT INTO effects VALUES (?)", id)
				return err
			})
		}
	}
	_, decidedErr := pluginsqlite.Invoke(ctx, db, command("decided"), nil, record("decided"))
	_, performedErr := pluginsqlite.Perform(ctx, db, command("performed"), nil, pluginsqlite.External[*int]{Run: record("performed")})
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sqlite.OpenSchema(ctx, path, schema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var effects int
	if err := db.RunReadSnapshot(ctx, func(ctx context.Context) error {
		return db.Executor(ctx).QueryRowContext(ctx, "SELECT count(*) FROM effects").Scan(&effects)
	}); err != nil {
		t.Fatal(err)
	}
	if decidedErr == nil || performedErr == nil || effects != 0 {
		t.Fatalf("unreadable result committed an effect: decided = %v, performed = %v, effects = %d", decidedErr, performedErr, effects)
	}
	retained := func(id plugin.CommandID) (reply []byte, admitted bool) {
		reply, admitted, err := pluginsqlite.Receipts(db).Read(ctx, plugin.ReceiptRequest{ID: id, Method: "record", InputDigest: input.Digest()})
		if err != nil {
			t.Fatal(err)
		}
		return reply, admitted
	}
	if _, admitted := retained("decided"); admitted {
		t.Error("a command that was rolled back left a receipt")
	}
	reply, _ := retained("performed")
	if _, err := plugin.DecodeReply[*int](reply); !errors.Is(err, frame.ErrOutcomeUnknown) {
		t.Errorf("an external effect with an unreadable result did not end as unknown: %v", err)
	}
}
