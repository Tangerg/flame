package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

const startCrashKey = "test-command-start-opening-crash"

func TestStartAcceptanceCrashHelper(t *testing.T) {
	phase := os.Getenv("FLAME_TEST_START_CRASH")
	if phase == "" {
		return
	}
	home := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	if phase == "commit" {
		tx := stores.Transactor
		stores.Transactor = func(ctx context.Context, apply func(context.Context) error) error {
			if err := tx(ctx, apply); err != nil {
				return err
			}
			record, err := stores.CommandAcceptances.Lookup(ctx, startCrashKey)
			if err != nil {
				return err
			}
			if _, accepted := record.Accepted(); accepted {
				os.Exit(commandCrashExit)
			}
			return nil
		}
	}
	model := chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		if err := os.WriteFile(filepath.Join(home, "unexpected-model-call"), []byte("called"), 0o600); err != nil {
			return nil, err
		}
		return nil, errors.New("start crash fixture must not dispatch a model")
	})
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model))
	endpoint := host.Endpoint()
	if phase == "commit" {
		session, err := api.command[*protocol.SessionInfo](t.Context(), "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
		if err != nil {
			t.Fatal(err)
		}
		options := runCommandOptions(endpoint, startCrashKey)
		result := endpoint.Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{
			Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "retain the original opening"}},
		}, options)
		t.Fatalf("start commit crash was not reached: %v", result.Failure)
	}
	ack := recordedCommand[protocol.Started](t, t.Context(), endpoint, delivery.RunsStart, startCrashKey)
	page, err := api.query[*protocol.Page[protocol.Run]](t.Context(), "runs.list", protocol.ListRunsRequest{SessionID: ack.SessionID})
	if err != nil || len(page.Data) != 1 || page.Data[0].ID != ack.RunID {
		t.Fatalf("lookup changed original Run history: %+v,%v", page, err)
	}
	encoded, err := json.Marshal(ack)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "start-acceptance.json"), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStartAcceptanceSurvivesCommitBeforeResponseCrash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	requireCrash(t, "TestStartAcceptanceCrashHelper", "FLAME_TEST_START_CRASH=commit")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	record, found, err := stores.Idempotency.InspectCommand(t.Context(), startCrashKey)
	if err != nil || !found || record.Removed || record.InputSequence == 0 {
		t.Fatalf("committed opening: %+v,%v", record, err)
	}
	if err := stores.Close(); err != nil {
		t.Fatal(err)
	}
	if output, err := runCrashHelper(t, "TestStartAcceptanceCrashHelper", "FLAME_TEST_START_CRASH=query"); err != nil {
		t.Fatalf("fresh Runtime query: %v\n%s", err, output)
	}
	encoded, err := os.ReadFile(filepath.Join(home, "start-acceptance.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ack protocol.Started
	if err := json.Unmarshal(encoded, &ack); err != nil {
		t.Fatal(err)
	}
	if ack.Delivery.Origin != protocol.DeliveryOpening || ack.Delivery.UserItemID != ack.UserItemID || ack.RunID != record.RunID || ack.HistoryID == "" || ack.UserItemID != record.UserItemID || ack.SessionID != record.SessionID {
		t.Fatalf("fresh query changed acceptance: %+v, original=%+v", ack, record)
	}
	if _, err := os.Stat(filepath.Join(home, "unexpected-model-call")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("acceptance query dispatched model work: %v", err)
	}
}

func TestStartKeepsItsReceiptWhenTheCallerCancelsAtCommit(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	key := fixtureCommandKey("start-before-interruption")
	stores := interceptCommit(t, home, "AFTER INSERT ON idempotency_records WHEN NEW.key='"+key+"'", func(context.Context, func() error) error {
		cancel()
		return nil
	})
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, newReplyStub("completed")))
	session, err := api.command[*protocol.SessionInfo](t.Context(), delivery.SessionsCreate, protocol.CreateSessionRequest{
		SessionDestination: protocol.SessionDestination{Title: "Start receipt", WorkspaceID: testWorkspaceID(t, api, home)},
	})
	if err != nil {
		t.Fatal(err)
	}
	input := protocol.StartRunRequest{Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "keep the original turn"}}}
	options := runCommandOptions(host.Endpoint(), key)
	first := host.Endpoint().Invoke(ctx, delivery.RunsStart, input, options)
	if ctx.Err() == nil || first.Failure != nil || first.Receipt == nil {
		t.Fatalf("start interrupted at commit: context %v, receipt %+v, failure %v", ctx.Err(), first.Receipt, first.Failure)
	}
	lookup, err := api.query[*protocol.CommandLookup](t.Context(), delivery.CommandsGet, protocol.GetCommandRequest{Key: key})
	if err != nil || lookup.Receipt == nil || !first.Receipt.Equal(*lookup.Receipt) || lookup.Outcome != protocol.DecisionDone {
		t.Fatalf("lookup lost the original acceptance: %+v, %v", lookup, err)
	}
	replay := host.Endpoint().Invoke(t.Context(), delivery.RunsStart, input, options)
	if replay.Failure != nil || replay.Receipt == nil || !first.Receipt.Equal(*replay.Receipt) || *first.Value.(*protocol.Started) != *replay.Value.(*protocol.Started) {
		t.Fatalf("replay changed the accepted start: %+v", replay)
	}
}
