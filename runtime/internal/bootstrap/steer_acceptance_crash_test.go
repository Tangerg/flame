package bootstrap

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

const steerCrashKey = "test-command-original-steer-crash"
const steerCrashText = "retain this original steer"

// steerCrashStep is the helper process's role, passed through FLAME_TEST_STEER_CRASH:
// the first process dies after committing the steer, the second reads it cold.
type steerCrashStep string

const (
	noSteerCrash     steerCrashStep = ""
	steerCommitCrash steerCrashStep = "commit"
	steerColdQuery   steerCrashStep = "query"
)

func TestSteerAcceptanceCrashHelper(t *testing.T) {
	phase := steerCrashStep(os.Getenv("FLAME_TEST_STEER_CRASH"))
	if phase == noSteerCrash {
		return
	}
	home := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{}, 1)
	model := chat.ModelFunc(func(ctx context.Context, _ *chat.Request) (*chat.Response, error) {
		if phase != steerCommitCrash {
			t.Error("original command query dispatched model work")
		}
		entered <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	if phase == steerCommitCrash {
		tx := stores.Transactor
		stores.Transactor = func(ctx context.Context, apply func(context.Context) error) error {
			if err := tx(ctx, apply); err != nil {
				return err
			}
			record, err := stores.CommandAcceptances.Lookup(ctx, steerCrashKey)
			if err != nil {
				return err
			}
			if acceptance, recorded := record.Accepted(); recorded {
				root := (scoperun.StartID{Scope: acceptance.SessionID.String(), Key: acceptance.RunID.String()}).Root()
				checkpoint, err := stores.ExecutorCheckpoints.LoadCheckpoint(ctx, root.String())
				if err != nil || len(checkpoint.Payload) == 0 {
					t.Fatalf("accepted steer lost context: %v", err)
				}
				if _, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(ctx, acceptance.SessionID, checkpoint.RootMemberID); err != nil || !found {
					t.Fatalf("accepted steer lost head: %t,%v", found, err)
				}
				os.Exit(commandCrashExit)
			}
			return nil
		}
	}
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model))
	endpoint := host.Endpoint()
	options := runCommandOptions(endpoint, steerCrashKey)
	requestPath := filepath.Join(home, "steer-request.json")
	if phase == steerCommitCrash {
		client := connectRuntimeHTTP(t, host, 1<<20)
		upload, err := client.StageContent(t.Context(), protocol.Upload{Key: fixtureCommandKey("steer-image"), Scope: endpoint.Scope(t.Context()), Purpose: "attachment", MediaType: "image/png", Data: []byte("f")})
		if err != nil {
			t.Fatal(err)
		}
		input := []protocol.InputBlock{
			{Kind: protocol.InputText, Text: steerCrashText},
			{Kind: protocol.InputImage, Ref: upload.Value.Ref, SHA256: upload.Value.SHA256, Alt: "captured reference"},
		}
		session, err := api.command[*protocol.SessionInfo](t.Context(), "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
		if err != nil {
			t.Fatal(err)
		}
		started, events, err := api.startObserved(t.Context(), session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "wait"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer events.cancel()
		select {
		case <-entered:
		case <-time.After(10 * time.Second):
			t.Fatal("model did not begin")
		}
		request := steerRequest(t, t.Context(), api, session.Key(), started.RunID, input)
		encoded, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(requestPath, encoded, 0o600); err != nil {
			t.Fatal(err)
		}
		result := endpoint.Invoke(t.Context(), delivery.RunsSteer, request, options)
		t.Fatalf("steer crash cut not reached: %v", result.Failure)
	}
	receipt := recordedCommand[protocol.Delivery](t, t.Context(), endpoint, delivery.RunsSteer, steerCrashKey)
	encoded, err := os.ReadFile(requestPath)
	if err != nil {
		t.Fatal(err)
	}
	var request protocol.SteerRunRequest
	if err := json.Unmarshal(encoded, &request); err != nil {
		t.Fatal(err)
	}
	query := protocol.GetInputRequest{SessionKey: request.SessionKey, UserItemID: receipt.UserItemID}
	saved, err := api.query[*protocol.InputRecord](t.Context(), "inputs.get", query)
	if err != nil || saved.Delivery.RootRunID != request.RootRunID || saved.Delivery.Disposition != protocol.InputNotApplied || saved.Delivery.Reason == "" || len(saved.Blocks) != 2 || saved.Blocks[0].Text != request.Input[0].Text || saved.Blocks[1].Kind != protocol.BlockImage || saved.Blocks[1].Label != request.Input[1].Alt || saved.Blocks[1].Content == nil || saved.Blocks[1].Content.SHA256 != request.Input[1].SHA256 {
		t.Fatalf("cold input=%+v,%v", saved, err)
	}
	snapshot, err := api.query[*protocol.SessionView](t.Context(), "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: request.SessionID})
	if err != nil || snapshot.Info.ActiveRootID != "" || snapshot.Info.LastRootID != request.RootRunID || len(snapshot.Items.Inputs) != 1 || snapshot.Items.Inputs[0].Delivery.UserItemID != receipt.UserItemID || snapshot.Items.Inputs[0].Delivery.Disposition != protocol.InputNotApplied {
		t.Fatalf("unapplied input left its original Run live: %+v, %v", snapshot, err)
	}
	if slices.ContainsFunc(snapshot.Items.Data, func(item protocol.Item) bool { return item.ID == receipt.UserItemID }) {
		t.Fatal("input pending at the crash acquired a committed Item")
	}
	for range 2 {
		replay := endpoint.Invoke(t.Context(), delivery.RunsSteer, request, options)
		if replay.Failure != nil || replay.Value.(*protocol.Delivery).UserItemID != receipt.UserItemID {
			t.Fatalf("cold original replay=%+v,%v", replay.Value, replay.Failure)
		}
	}
	request.Input[0].Text = "changed draft"
	if err := endpoint.Invoke(t.Context(), delivery.RunsSteer, request, options).Failure; !errors.Is(err, protocol.ErrKeyConflict) {
		t.Fatalf("changed original command=%v", err)
	}
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	changed, err := db.ExecContext(t.Context(), `UPDATE session_inputs
		SET blocks = json_set(blocks, '$[1].bytes', 'damaged')
		WHERE item_id=? AND blocks ->> '$[1].bytes'='Zg=='`, receipt.UserItemID)
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := changed.RowsAffected(); err != nil || rows != 1 {
		t.Fatalf("damaged input rows=%d, %v", rows, err)
	}
	if received, err := api.query[*protocol.InputRecord](t.Context(), "inputs.get", query); err == nil {
		t.Fatalf("corrupt original input was reported as readable: %+v", received)
	}
	if _, err := api.command[*protocol.Removed](t.Context(), "sessions.delete", deletionRequest(t, api, request.SessionID)); err != nil {
		t.Fatal(err)
	}
	lookup, err := endpoint.Call[protocol.GetCommandRequest, *protocol.CommandLookup](t.Context(), delivery.CommandsGet, protocol.GetCommandRequest{Key: steerCrashKey}, protocol.CommandOptions{})
	if err != nil || lookup.State != protocol.LookupAccepted || lookup.Receipt == nil || lookup.Body == nil || lookup.Body.State != protocol.BodyExpired || lookup.Decision != nil {
		t.Fatalf("deleted input receipt: %+v, %v", lookup, err)
	}
	// A compacted copy contains live records, without bytes left on freed pages.
	live := filepath.Join(t.TempDir(), "live.sqlite")
	if _, err := db.ExecContext(t.Context(), "VACUUM INTO ?", live); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(live)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(steerCrashText)) {
		t.Fatal("deleting the session left the private steer text in the database")
	}
}

func TestSteerAcceptanceSurvivesCommitBeforeResponseCrash(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	requireCrash(t, "TestSteerAcceptanceCrashHelper", "FLAME_TEST_STEER_CRASH="+string(steerCommitCrash))
	if output, err := runCrashHelper(t, "TestSteerAcceptanceCrashHelper", "FLAME_TEST_STEER_CRASH="+string(steerColdQuery)); err != nil {
		t.Fatalf("cold query: %v\n%s", err, output)
	}
}
