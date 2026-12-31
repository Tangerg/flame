package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backendtest"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestUndecodableCommandReplyCannotCommitAnEffect(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "commands.db")
	const schema = "CREATE TABLE effects (id TEXT PRIMARY KEY)"
	setup, stop := backendtest.NewSetup(t)
	db, err := pluginstorage.Open(ctx, setup, path, schema)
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
	stop()
	setup, _ = backendtest.NewSetup(t)
	db, err = pluginstorage.Open(ctx, setup, path, schema)
	if err != nil {
		t.Fatal(err)
	}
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

// The command sends the spelling chosen by its author. A Go reader may
// normalize it without changing what was put on the wire.
type accountName string

func (n accountName) MarshalText() ([]byte, error) { return []byte(n), nil }
func (n *accountName) UnmarshalText(text []byte) error {
	*n = accountName(strings.ToLower(string(text)))
	return nil
}

func TestCommandDeliversTheReplyItCommitted(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "accounts.db")
	const schema = "CREATE TABLE attempts (name TEXT NOT NULL)"
	setup, stop := backendtest.NewSetup(t)
	db, err := pluginstorage.Open(ctx, setup, path, schema)
	if err != nil {
		t.Fatal(err)
	}
	method, err := frame.NewTypedMethod[string, accountName](frame.MethodConfig{Name: "example.accounts/create.v1", Kind: frame.Command, Target: "installation", Description: "Create an account and return its display name."})
	if err != nil {
		t.Fatal(err)
	}
	contract, err := frame.NewCapability("example.accounts/manage.v1", method.Method())
	if err != nil {
		t.Fatal(err)
	}
	handler, err := pluginstorage.CommandImplementation(db, method, nil, func(_ context.Context, name string) (pluginstorage.CommandPlan[accountName], error) {
		attempt := func(ctx context.Context) error {
			_, err := db.Executor(ctx).ExecContext(ctx, "INSERT INTO attempts VALUES (?)", name)
			return err
		}
		if name == "Taken" {
			return pluginstorage.NewFailurePlan[accountName](&frame.Refusal{Code: "taken", Message: "name already taken"}, attempt)
		}
		return pluginstorage.NewCommandPlan(accountName(name), attempt)
	})
	if err != nil {
		t.Fatal(err)
	}
	service, err := frame.Implement(contract, handler)
	if err != nil {
		t.Fatal(err)
	}
	service, err = pluginsdk.NewCommands(pluginstorage.Receipts(db)).Contribution(service)
	if err != nil {
		t.Fatal(err)
	}
	requests := make(map[string]pluginsdk.ReceiptRequest)
	check := func(name string, value framevalue.JSON, err error) {
		t.Helper()
		if name == "Taken" {
			if failure, ok := frame.RefusalOf(err); !ok || failure.Code != "taken" || failure.Message != "name already taken" {
				t.Errorf("lost refusal: %v", err)
			}
			return
		}
		if err != nil || value.String() != `"WestDesk"` {
			t.Errorf("display name = %s, %v", value, err)
		}
	}
	for _, name := range []string{"WestDesk", "Taken"} {
		input, err := framevalue.EncodeJSON(name)
		if err != nil {
			t.Fatal(err)
		}
		command, err := frame.NewCommandInvocation(name, method.Method().Name(), input)
		if err != nil {
			t.Fatal(err)
		}
		requests[name] = pluginsdk.ReceiptRequest{ID: pluginsdk.CommandID(command.CommandID()), Method: command.Member(), InputDigest: input.Digest()}
		for range 2 {
			reply, err := service.Invoke(ctx, command)
			check(name, reply, err)
		}
	}
	stop()
	setup, _ = backendtest.NewSetup(t)
	db, err = pluginstorage.Open(ctx, setup, path, schema)
	if err != nil {
		t.Fatal(err)
	}
	for name, request := range requests {
		reply, admitted, err := pluginstorage.Receipts(db).Read(ctx, request)
		if err != nil || !admitted {
			t.Fatalf("missing %s receipt: %v", name, err)
		}
		value, err := pluginsdk.DecodeReply[framevalue.JSON](reply)
		check(name, value, err)
		var count int
		if err := db.RunReadSnapshot(ctx, func(ctx context.Context) error {
			return db.Executor(ctx).QueryRowContext(ctx, "SELECT count(*) FROM attempts WHERE name=?", name).Scan(&count)
		}); err != nil || count != 1 {
			t.Errorf("%s attempts = %d, %v", name, count, err)
		}
	}
}
