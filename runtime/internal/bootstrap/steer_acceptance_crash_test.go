package bootstrap

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

const steerCrashKey = "original-steer-crash"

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
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, _ *chat.Request) (*chat.Response, error) {
		if phase != steerCommitCrash {
			t.Error("original command query dispatched model work")
		}
		entered <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})}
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
	host, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model), home)
	defer host.Close()
	endpoint := host.Endpoint()
	options := runCommandOptions(endpoint, steerCrashKey, protocol.InterruptApproval)
	input := []protocol.InputBlock{
		{Type: protocol.ContentBlockText, Text: "retain this original steer"},
		{Type: protocol.ContentBlockImage, Mime: "image/png", Data: "Zg=="},
		{Type: protocol.ContentBlockReference, Label: "page", Text: "captured reference"},
	}
	if phase == steerCommitCrash {
		session, err := api.CreateSession(t.Context(), protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: home}})
		if err != nil {
			t.Fatal(err)
		}
		started, events, err := api.StartRun(t.Context(), protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "wait"}}})
		if err != nil {
			t.Fatal(err)
		}
		_ = collectRunEvents(events)
		select {
		case <-entered:
		case <-time.After(10 * time.Second):
			t.Fatal("model did not begin")
		}
		result := endpoint.Invoke(t.Context(), delivery.RunsSteer, protocol.SteerRunRequest{RunID: started.RunID, ExpectedSegmentID: started.SegmentID, Input: input}, options)
		t.Fatalf("steer crash cut not reached: %v", result.Failure)
	}
	query := protocol.GetRunAcceptanceRequest{Namespace: endpoint.StoreNamespace(), Key: steerCrashKey, Operation: protocol.RunCommandSteer}
	receipt, err := endpoint.Call[protocol.GetRunAcceptanceRequest, *protocol.RunAcceptance](t.Context(), delivery.RunsGetAcceptance, query, protocol.CallMetadata{})
	if err != nil || receipt.Type != protocol.RunAcceptanceAccepted || !slices.Equal(receipt.Input, input) {
		t.Fatalf("cold receipt=%+v,%v", receipt, err)
	}
	snapshot, err := api.GetSessionSnapshot(t.Context(), protocol.GetSessionSnapshotRequest{SessionID: receipt.SessionID})
	if err != nil || len(snapshot.UnappliedSteerInputs) != 1 || snapshot.UnappliedSteerInputs[0].UserItemID != receipt.UserItemID {
		t.Fatalf("cold pending snapshot=%+v,%v", snapshot, err)
	}
	if len(snapshot.Runs) != 1 || snapshot.Runs[0].ID != receipt.RunID || snapshot.Runs[0].Status != protocol.RunStatusFinished {
		t.Fatalf("unapplied input left its original Run live: %+v", snapshot.Runs)
	}
	for _, item := range snapshot.Items {
		if item.ID == receipt.UserItemID {
			t.Fatalf("input pending at the crash acquired a committed Item: %+v", item)
		}
	}
	for range 2 {
		replay := endpoint.Invoke(t.Context(), delivery.RunsSteer, protocol.SteerRunRequest{RunID: receipt.RunID, ExpectedSegmentID: receipt.SegmentID, Input: input}, options)
		if replay.Failure != nil || replay.Value.(*protocol.SteerRunResponse).UserItemID != receipt.UserItemID {
			t.Fatalf("cold original replay=%+v,%v", replay.Value, replay.Failure)
		}
	}
	input[0].Text = "changed draft"
	if err := endpoint.Invoke(t.Context(), delivery.RunsSteer, protocol.SteerRunRequest{RunID: receipt.RunID, ExpectedSegmentID: receipt.SegmentID, Input: input}, options).Failure; !errors.Is(err, protocol.ErrIdempotencyConflict) {
		t.Fatalf("changed original command=%v", err)
	}
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	changed, err := db.ExecContext(t.Context(), `UPDATE idempotency_records
		SET steer_input = CAST(json_set(steer_input, '$[1].data', 'Zh==') AS BLOB)
		WHERE key=? AND json_extract(steer_input, '$[1].data')='Zg=='`, steerCrashKey)
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := changed.RowsAffected(); err != nil || rows != 1 {
		t.Fatalf("damaged receipt rows=%d, %v", rows, err)
	}
	if received, err := endpoint.Call[protocol.GetRunAcceptanceRequest, *protocol.RunAcceptance](t.Context(), delivery.RunsGetAcceptance, query, protocol.CallMetadata{}); err == nil {
		t.Fatalf("corrupt original receipt was reported as accepted: %+v", received)
	}
}

func TestSteerAcceptanceSurvivesCommitBeforeResponseCrash(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	for _, phase := range []steerCrashStep{steerCommitCrash, steerColdQuery} {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSteerAcceptanceCrashHelper$")
		command.Env = testsupport.CrashHelperEnvironment(t, "FLAME_TEST_STEER_CRASH="+string(phase))
		output, err := command.CombinedOutput()
		cancel()
		if phase == steerCommitCrash {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != commandCrashExit {
				t.Fatalf("crash: %v\n%s", err, output)
			}
		} else if err != nil {
			t.Fatalf("cold query: %v\n%s", err, output)
		}
	}
}
