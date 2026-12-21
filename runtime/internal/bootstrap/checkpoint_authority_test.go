package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestLiveResumeRequiresItsEntireCheckpoint(t *testing.T) {
	cfg := testRuntimeConfig(t)
	home := cfg.stores.DataDirectory
	model, err := chatclient.New(acceptedCrashModel(t, home))
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(model)
	cfg.approvalMode = approval.ModeSafe
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	server := new(installedServerKey(installed.ID, "memory"))
	r.poMCPTools(server, memoryToolsReady)

	ctx := acceptedCrashContext(t)
	session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		Title: "Keep the live approval tied to its complete checkpoint", WorkspaceID: testWorkspaceID(t, r.api, home),
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Wait before writing."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "the original approval")
	pendingRequest := protocol.ListRequestsRequest{RootRunID: started.RunID}
	pending, err := r.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", pendingRequest)
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("Run did not park at its approval: %+v, %v", pending, err)
	}
	item := pending.Data[0].ItemID

	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	var member string
	if err := db.QueryRowContext(ctx, `SELECT checkpoint.root_member_id FROM executor_checkpoints checkpoint
		JOIN executor_checkpoint_bindings binding USING (root_member_id)
		WHERE checkpoint.session_id=?`, session.ID).Scan(&member); err != nil {
		t.Fatal(err)
	}
	release := installed.Selected.Digest
	if _, err := db.ExecContext(ctx, `INSERT INTO executor_checkpoint_resource_references(root_member_id,installation_id,digest)
		VALUES(?,?,?)`, member, installed.ID, release); err != nil {
		t.Fatal(err)
	}

	options := runCommandOptions(r.Endpoint(), acceptedCommandKey)
	request := acceptedResumeRequest(t, ctx, r.api, pending.Data[0])
	refused := r.Endpoint().Invoke(ctx, delivery.RunsRespond, request, options)
	if refused.Failure == nil {
		effect, err := os.ReadFile(filepath.Join(home, "effect.txt"))
		t.Fatalf("Resume accepted a different checkpoint and produced %q, %v", effect, err)
	}
	if !errors.Is(refused.Failure, runs.ErrInvalidExecutorCheckpoint) {
		t.Fatalf("different checkpoint returned %v (%v)", refused.Failure, errors.Unwrap(refused.Failure))
	}
	where := protocol.GetCommandRequest{Key: options.IdempotencyKey}
	receipt, err := r.Endpoint().Call[protocol.GetCommandRequest, *protocol.CommandLookup](ctx, delivery.CommandsGet, where, protocol.CommandOptions{})
	if err != nil || receipt.State != "absent" {
		t.Fatalf("different checkpoint consumed the original command: %+v, %v", receipt, err)
	}
	pending, err = r.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", pendingRequest)
	if err != nil || len(pending.Data) != 1 || pending.Data[0].ItemID != item {
		t.Fatalf("different checkpoint consumed the approval: %+v, %v", pending, err)
	}

	if _, err := db.ExecContext(ctx, `DELETE FROM executor_checkpoint_resource_references
		WHERE root_member_id=? AND installation_id=? AND digest=?`, member, installed.ID, release); err != nil {
		t.Fatal(err)
	}
	resumed := r.Endpoint().Invoke(ctx, delivery.RunsRespond, request, options)
	if resumed.Failure != nil {
		t.Fatalf("Resume with the original checkpoint: %v", resumed.Failure)
	}
	waitForProtocolRunTerminal(t, ctx, r.api, request.RootRunID)
	effect, err := os.ReadFile(filepath.Join(home, "effect.txt"))
	if err != nil || string(effect) != "executed" {
		t.Fatalf("approval produced %q, %v", effect, err)
	}
}
