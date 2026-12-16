package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/sdk/go/plugin"
	pluginsqlite "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/Tangerg/frame/sdk/go/sqlite"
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
	_, callErr := pluginsqlite.Command(ctx, db, "record", "one", input, nil, func(context.Context, struct{}) (pluginsqlite.CommandPlan[*int], error) {
		return pluginsqlite.NewCommandPlan[*int](nil, func(ctx context.Context) error {
			_, err := db.Executor(ctx).ExecContext(ctx, "INSERT INTO effects VALUES ('one')")
			return err
		})
	})
	external, err := pluginsqlite.AdmitCommand[*int](ctx, db, "record", "two", input, nil)
	if err != nil {
		t.Fatal(err)
	}
	wrongType, err := plugin.EncodeReply("not an integer", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	settlementErr := external.SettleExternal(ctx, wrongType, func(ctx context.Context) error {
		_, err := db.Executor(ctx).ExecContext(ctx, "INSERT INTO effects VALUES ('two')")
		return err
	})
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
	receipt, err := pluginsqlite.ReadReceipt(ctx, db, plugin.ReceiptRequest{ID: "one", Method: "record", InputDigest: input.Digest()})
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := pluginsqlite.ResumeCommand[*int](ctx, db, "record", "two")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := recovered.Replay(); !errors.Is(err, pluginsqlite.ErrCommandUnconfirmed) || recovered.NewlyAdmitted() || recovered.Settled() {
		t.Errorf("external command was redispatched or settled after restart: %v", err)
	}
	if !errors.Is(settlementErr, frame.ErrOutcomeUnknown) {
		t.Errorf("external settlement accepted an unreadable result: %v", settlementErr)
	}
	if !errors.Is(callErr, frame.ErrOutcomeUnknown) || effects != 0 || receipt.HasReply() {
		t.Fatalf("unreadable reply after restart: error = %v, effects = %d, retained = %t", callErr, effects, receipt.HasReply())
	}
}
