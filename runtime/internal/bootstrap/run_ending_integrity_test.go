package bootstrap

import (
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func TestRunReadRefusesMismatchedEndingEvidence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	host, api, _ := openProtocolRuntime(t, newReplyStub("completed"))
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	started, stream, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "complete this run"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, stream, "terminal Run")
	query := protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID}
	before, err := api.query[*protocol.RunDetail](ctx, "runs.get", query)
	if err != nil || before.Run.Outcome == nil || before.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("original Run = %+v, %v", before, err)
	}

	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, "UPDATE runs SET outcome = ?, ending = ? WHERE run_id = ?",
		runoutcome.Canceled, `{"detail":"canceled","loss":{"reason":"restart"}}`, started.RunID)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}

	result := host.Endpoint().Invoke(ctx, delivery.RunsGet, query, protocol.CommandOptions{})
	if result.Value != nil || !errors.Is(result.Failure, protocol.ErrInternal) {
		t.Fatalf("Run with mismatched durable ending = %+v, %v", result.Value, result.Failure)
	}
}
