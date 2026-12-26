package bootstrap

import (
	"errors"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestRunOpeningConflictReportsTheActiveRoot(t *testing.T) {
	cfg := testRuntimeConfig(t)
	instance := poMCPOpen(t, cfg)
	ctx := t.Context()
	session, err := instance.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Run conflict"}})
	if err != nil {
		t.Fatal(err)
	}
	sessionID := testsupport.MustSessionID(session.ID)
	rootID := testsupport.MustRunID("run_z_root")
	childID := testsupport.MustRunID("run_a_child")
	itemID := testsupport.MustItemID("item_spawned_delegate")
	openedAt := time.Now().UTC()
	if err := cfg.stores.Runs.Admit(ctx, run.Draft{
		RunID: rootID, SessionID: sessionID,
		SegmentID: testsupport.MustSegmentID("seg_root"), CreatedAt: openedAt, ModelSelection: cfg.defaultSelection,
	}); err != nil {
		t.Fatal(err)
	}
	source, err := tool.BuiltIn(builtin.DelegateTask)
	if err != nil {
		t.Fatal(err)
	}
	spawnItem := testsupport.Must(transcript.NewToolCall(
		transcript.ItemIdentity{ItemID: itemID, SessionID: sessionID, RunID: rootID, OccurredAt: openedAt},
		transcript.ToolInvocation{Tool: tool.Identity{Ref: source}, Name: string(builtin.DelegateTask)},
	))
	if err := cfg.stores.Transcript.AppendItem(ctx, spawnItem); err != nil {
		t.Fatal(err)
	}
	if err := cfg.stores.Runs.Admit(ctx, run.Draft{
		RunID: childID, SessionID: sessionID, SpawnedByItemID: itemID, ParentRunID: rootID, RootRunID: rootID,
		SegmentID: testsupport.MustSegmentID("seg_child"), CreatedAt: openedAt, ModelSelection: cfg.defaultSelection,
	}); err != nil {
		t.Fatal(err)
	}

	result := instance.Endpoint().Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(session),
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: "Start new root work"}},
	}, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("competing-root-start")})
	if !errors.Is(result.Failure, protocol.ErrSessionBusy) {
		t.Fatalf("opening did not report a conflicting Run: %+v", result)
	}
	current, err := instance.api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	active := current.Current.Active
	if current.Current.Start.Allowed() || active == nil || active.ID != rootID.String() || active.Status != protocol.RunStatusRunning {
		t.Fatalf("opening conflict points to %+v, want the original root %s", active, rootID)
	}
}
