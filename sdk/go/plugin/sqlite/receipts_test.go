package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestUndecodableCommandReplyCannotCommitAnEffect(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "commands.db")
	schema := []string{pluginstorage.CommandsSchema, "CREATE TABLE effects (id TEXT PRIMARY KEY)"}
	db, err := framesqlite.OpenSchema(ctx, path, schema)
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
	record := func(id string) func(context.Context) (pluginstorage.CommandPlan[*int], error) {
		return func(context.Context) (pluginstorage.CommandPlan[*int], error) {
			return pluginstorage.NewCommandPlan[*int](nil, func(ctx context.Context) error {
				_, err := db.Executor(ctx).ExecContext(ctx, "INSERT INTO effects VALUES (?)", id)
				return err
			})
		}
	}
	_, decidedErr := pluginstorage.Invoke(ctx, db, command("decided"), nil, record("decided"))
	_, performedErr := pluginstorage.Perform(ctx, db, command("performed"), nil, pluginstorage.External[*int]{Run: record("performed")})
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = framesqlite.OpenSchema(ctx, path, schema)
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
	retained := func(id pluginsdk.CommandID) (reply []byte, admitted bool) {
		reply, admitted, err := pluginstorage.Receipts(db).Read(ctx, pluginsdk.ReceiptRequest{ID: id, Method: "record", InputDigest: input.Digest()})
		if err != nil {
			t.Fatal(err)
		}
		return reply, admitted
	}
	if _, admitted := retained("decided"); admitted {
		t.Error("a command that was rolled back left a receipt")
	}
	reply, _ := retained("performed")
	if _, err := pluginsdk.DecodeReply[*int](reply); !errors.Is(err, frame.ErrOutcomeUnknown) {
		t.Errorf("an external effect with an unreadable result did not end as unknown: %v", err)
	}
}
