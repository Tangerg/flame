package bootstrap

import (
	"context"
	"database/sql/driver"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

func TestRootCancellationWhileAChildReservesItsStart(t *testing.T) {
	if !runCancellationFixture(t) {
		return
	}

	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	model := delegateRestartModel{chat.ModelFunc(cancelTreeScript{childEntered: make(chan string, 2)}.Call)}
	stores, reserving, releaseReservation := holdChildCommitReply(t, home, "AFTER INSERT ON child_run_start_reservations")
	_, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model), home)
	defer releaseReservation()
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "cancel the root during child reservation",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both children"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collected := events
	waitForSignal(t, reserving, "the committed reservation before the child is admitted")

	const reason = "stop the tree before a child starts"
	if _, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, api, started.RunID, reason)); !errors.Is(err, protocol.ErrCommandProcessing) {
		t.Fatalf("cancellation should reach its settlement deadline while the reservation reply is withheld: %v", err)
	}
	waitForRunOutcomeAfter(t, ctx, api, started.RunID, runoutcome.Canceled, releaseReservation)
	awaitBoundary(t, collected, "the canceled root stream")
	root, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if root.Run.Outcome == nil || root.Run.Outcome.Detail != reason {
		t.Fatalf("the root did not settle the original cancellation: %+v", root.Run.Outcome)
	}
}

func TestListedChildAcceptsCancellationBeforeItsStartReply(t *testing.T) {
	if !runCancellationFixture(t) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	stores, committed, release := holdChildCommitReply(t, home, "AFTER INSERT ON runs WHEN NEW.parent_run_id != ''")
	_, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, cancelableActiveChildModel(make(chan struct{}))), home)
	defer release()
	ctx := t.Context()
	child := startCancelableActiveChild(t, ctx, api, committed, home)
	const reason = "cancel the delegate just listed"
	if _, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, api, child.ID, reason)); !errors.Is(err, protocol.ErrCommandProcessing) {
		t.Fatalf("cancel during the withheld acknowledgement: %v", err)
	}
	waitForRunOutcomeAfter(t, ctx, api, child.ID, runoutcome.Canceled, release)
	result, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, child.ID))
	if err != nil || result.Run.Outcome == nil || result.Run.Outcome.Detail != reason {
		t.Fatalf("original command did not settle the listed child: %+v, %v", result, err)
	}
}

func holdChildCommitReply(t *testing.T, home, trigger string) (*persistence.Bundle, <-chan struct{}, func()) {
	t.Helper()
	var written atomic.Bool
	if err := modernsqlite.RegisterScalarFunction("test_note_child_write", 0,
		func(*modernsqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			written.Store(true)
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	stores, err := persistence.Open(t.Context(), persistence.Config{
		DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory,
	})
	if err != nil {
		t.Fatal(err)
	}
	questionCrashDatabase(t, home, "CREATE TRIGGER gate_child_write "+trigger+" BEGIN SELECT test_note_child_write(); END")
	committed, release := make(chan struct{}), make(chan struct{})
	hold := sync.OnceFunc(func() { close(committed); <-release })
	transact := stores.Transactor
	stores.Transactor = func(ctx context.Context, write func(context.Context) error) error {
		var observed bool
		err := transact(ctx, func(ctx context.Context) error {
			err := write(ctx)
			observed = written.Swap(false)
			return err
		})
		// Readers can observe the commit while its writer is awaiting acknowledgement.
		if observed && err == nil {
			hold()
		}
		return err
	}
	return stores, committed, sync.OnceFunc(func() { close(release) })
}
