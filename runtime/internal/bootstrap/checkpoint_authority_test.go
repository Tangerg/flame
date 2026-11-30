package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestLiveResumeRequiresItsEntireCheckpoint(t *testing.T) {
	cfg := poMCPConfig(t)
	home := cfg.stores.DataDirectory
	model, err := chatclient.New(acceptedCrashModel(t, home))
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(model)
	cfg.approvalMode = approval.ModeSafe
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	server := &protocol.MCPServerID{
		Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "memory",
	}
	r.poMCPTools(server, memoryToolsReady)

	ctx := acceptedCrashContext(t)
	session, err := r.api.CreateSession(ctx, protocol.CreateSessionRequest{
		Title: "Keep the live approval tied to its complete checkpoint", Workspace: &protocol.WorkspaceRef{Path: home},
	})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := r.api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Wait before writing."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForRunEvents(t, collectRunEvents(events), "the original approval")
	pendingRequest := protocol.ListInterruptsRequest{RootRunID: started.RunID}
	pending, err := r.api.ListInterrupts(ctx, pendingRequest)
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
		t.Fatalf("Run did not park at its approval: %+v, %v", pending, err)
	}
	item := pending.Data[0].Interrupts[0].ItemID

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

	discovery, err := r.api.Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	options := acceptedCommandOptions()
	options.IdempotencyNamespace = discovery.Capabilities.Limits.Idempotency.Namespace
	request := acceptedResumeRequest(started.RunID, item)
	refused := r.endpoint.Invoke(ctx, delivery.RunsResume, request, options)
	if refused.Failure == nil {
		for _, err := range refused.Events {
			if err != nil {
				t.Fatal(err)
			}
		}
		effect, err := os.ReadFile(filepath.Join(home, "effect.txt"))
		t.Fatalf("Resume accepted a different checkpoint and produced %q, %v", effect, err)
	}
	if !errors.Is(refused.Failure, runs.ErrInvalidExecutorCheckpoint) {
		t.Fatalf("different checkpoint returned %v (%v)", refused.Failure, errors.Unwrap(refused.Failure))
	}
	where := protocol.GetRunAcceptanceRequest{
		Namespace: options.IdempotencyNamespace, Key: options.IdempotencyKey, Operation: protocol.RunCommandResume,
	}
	receipt, err := r.endpoint.Call[protocol.GetRunAcceptanceRequest, *protocol.RunAcceptance](ctx, delivery.RunsGetAcceptance, where, protocol.CallMetadata{})
	if err != nil || receipt.Type != protocol.RunAcceptanceNotRecorded {
		t.Fatalf("different checkpoint consumed the original command: %+v, %v", receipt, err)
	}
	pending, err = r.api.ListInterrupts(ctx, pendingRequest)
	if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 || pending.Data[0].Interrupts[0].ItemID != item {
		t.Fatalf("different checkpoint consumed the approval: %+v, %v", pending, err)
	}

	if _, err := db.ExecContext(ctx, `DELETE FROM executor_checkpoint_resource_references
		WHERE root_member_id=? AND installation_id=? AND digest=?`, member, installed.ID, release); err != nil {
		t.Fatal(err)
	}
	resumed := r.endpoint.Invoke(ctx, delivery.RunsResume, request, options)
	if resumed.Failure != nil {
		t.Fatalf("Resume with the original checkpoint: %v", resumed.Failure)
	}
	for _, err := range resumed.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	effect, err := os.ReadFile(filepath.Join(home, "effect.txt"))
	if err != nil || string(effect) != "executed" {
		t.Fatalf("approval produced %q, %v", effect, err)
	}
}
