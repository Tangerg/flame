package bootstrap

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

func TestRecoveryKeepsEachConversationWithItsRunTree(t *testing.T) {
	cfg := testRuntimeConfig(t)
	ctx := t.Context()
	openedAt := time.Now().UTC()
	ahead := openedAt.Add(24 * time.Hour)
	type abandonedTree struct {
		sessionID identity.SessionID
		rootID    identity.RunID
		callID    string
		opened    time.Time
	}
	trees := []abandonedTree{
		{testsupport.MustSessionID("ses_recovery_first"), testsupport.MustRunID("run_recovery_first"), "call-first", ahead},
		{testsupport.MustSessionID("ses_recovery_second"), testsupport.MustRunID("run_recovery_second"), "call-second", openedAt},
	}
	for _, tree := range trees {
		owner := testsupport.Must(session.New(session.Draft{
			ID: tree.sessionID, Workspace: testsupport.Must((workspaceadapter.Resolver{}).Bind(cfg.defaultWorkspacePath)),
			Selection: cfg.defaultSelection, CreatedAt: openedAt,
		}))
		if err := cfg.stores.Sessions.Insert(ctx, owner); err != nil {
			t.Fatal(err)
		}
		if err := cfg.stores.Runs.Admit(ctx, testsupport.Must(run.Admit(run.Draft{
			RunID: tree.rootID, SessionID: tree.sessionID,
			SegmentID:      testsupport.MustSegmentID("seg_" + tree.callID),
			ModelSelection: owner.Defaults().Selection, CreatedAt: tree.opened,
		}))); err != nil {
			t.Fatal(err)
		}
		call := chat.ToolCall{ID: tree.callID, Name: "read", Arguments: `{"path":"notes.txt"}`}
		if err := cfg.stores.Conversations.Write(ctx, tree.sessionID,
			chat.NewUserMessage(chat.NewTextPart("Read the notes")),
			chat.NewAssistantMessage(chat.NewToolCallPart(call)),
		); err != nil {
			t.Fatal(err)
		}
	}

	host := assembleTestRuntime(t, cfg)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	const refusal = "refuse the second tree"
	execRuntimeSQL(t, cfg.stores.DataDirectory, `CREATE TRIGGER refuse_second_tree
		BEFORE UPDATE OF ending ON runs
		WHEN NEW.outcome <> '' AND EXISTS (SELECT 1 FROM runs WHERE outcome <> '')
		BEGIN SELECT RAISE(ABORT, '`+refusal+`'); END`)
	if err := host.application.recoverUncertainExecutions(ctx); err == nil || !strings.Contains(err.Error(), refusal) {
		t.Fatalf("recovery did not reach the second tree: %v", err)
	}

	read := func(tree abandonedTree) (run.Run, []chat.Message) {
		t.Helper()
		stored, err := cfg.stores.Runs.History(ctx, tree.sessionID)
		if err != nil || len(stored) != 1 || stored[0].ID() != tree.rootID {
			t.Fatalf("read original Run %q: %+v, %v", tree.rootID, stored, err)
		}
		messages, err := cfg.stores.Conversations.Read(ctx, tree.sessionID)
		if err != nil {
			t.Fatal(err)
		}
		return stored[0].Run, messages
	}
	const openMessageCount = 2
	for _, tree := range trees {
		root, messages := read(tree)
		if root.State() != run.Running || len(messages) != openMessageCount {
			t.Fatalf("failed recovery changed Session %q: %s with %d messages", tree.sessionID, root.State(), len(messages))
		}
	}

	execRuntimeSQL(t, cfg.stores.DataDirectory, "DROP TRIGGER refuse_second_tree")
	if err := host.application.recoverUncertainExecutions(ctx); err != nil {
		t.Fatal(err)
	}
	for _, tree := range trees {
		root, messages := read(tree)
		_, lost := root.Loss()
		mark, known := root.MessageMark().Count()
		if !lost || len(messages) != openMessageCount+1 || !known || mark != len(messages) {
			t.Fatalf("recovery left inconsistent Run %q: %s, mark %s, messages %d", root.ID(), root.State(), root.MessageMark(), len(messages))
		}
		if root.FinishedAt().Before(tree.opened) {
			t.Errorf("Run %s ended at %s before it opened at %s", tree.rootID, root.FinishedAt(), tree.opened)
		}
		if tree.opened.Equal(openedAt) && !root.FinishedAt().Before(ahead) {
			t.Errorf("Run %s inherited the other tree's future clock: %s", tree.rootID, root.FinishedAt())
		}
		closure := messages[openMessageCount]
		if closure.Role != chat.RoleTool || len(closure.Parts) != 1 ||
			closure.Parts[0].ToolResult == nil || closure.Parts[0].ToolResult.ID != tree.callID {
			t.Fatalf("Run %q closed a different ToolCall: %+v", root.ID(), closure)
		}
	}
}

func TestRollbackAndRecoveryKeepTheEarlierExecution(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()
	model := chat.ModelFunc(func(ctx context.Context, req *chat.Request) (*chat.Response, error) {
		for _, msg := range req.Messages {
			if msg.Role == chat.RoleUser && msg.Text() == "Ask first." {
				return questionContractScript(ctx, req)
			}
		}
		return completedTextResponse("Done."), nil
	})
	host, api, stores := openProtocolRuntime(t, model)
	info, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{
		SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)},
	})
	if err != nil {
		t.Fatal(err)
	}
	keep := runContextTurn(t, api, info.ID, "First turn.")
	discard := runContextTurn(t, api, info.ID, "Private follow-up.")
	first, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(ctx, testsupport.MustRunID(keep))
	if err != nil || !found {
		t.Fatalf("first execution: %v, %v", found, err)
	}
	second, found, err := stores.ExecutorCheckpoints.LoadExecutionTree(ctx, testsupport.MustRunID(discard))
	if err != nil || !found {
		t.Fatalf("follow-up execution: %v, %v", found, err)
	}
	review := reviewRollback(t, host.Endpoint(), info.ID, keep, protocol.RollbackHistory)
	if _, err := callSessionRollback(ctx, host.Endpoint(), review, fixtureCommandKey("discard-followup")); err != nil {
		t.Fatal(err)
	}
	if entries, err := stores.ExecutorCheckpoints.ReadExecutionEntries(ctx, second, 0); len(entries) != 0 || !errors.Is(err, scoperun.ErrInvalidLog) {
		t.Fatalf("discarded execution still readable: %d entries, %v", len(entries), err)
	}

	waiting, events, err := api.startObserved(ctx, info.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Ask first."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(awaitBoundary(t, events, "waiting for a question").Requests) != 1 {
		t.Fatal("follow-up did not park")
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	if err := stores.Close(); err != nil {
		t.Fatal(err)
	}
	execRuntimeSQL(t, home, "DELETE FROM executor_checkpoints")
	_, restarted, reopened := openProtocolRuntime(t, model)
	lost := waitForProtocolRunTerminal(t, ctx, restarted, waiting.RunID)
	if lost.Run.Outcome == nil || lost.Run.Outcome.Kind != runoutcome.Lost {
		t.Fatalf("expected abandoned run, got %+v", lost.Run.Outcome)
	}
	current, found, err := reopened.ExecutorCheckpoints.LoadExecutionTree(ctx, first.RunID)
	if err != nil || !found || current != first {
		t.Fatalf("abandoning the follow-up changed the first execution: %+v, %v, %v", current, found, err)
	}
}
