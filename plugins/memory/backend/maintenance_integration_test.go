package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/sdk/go/filesystem"

	"github.com/Tangerg/scope/core/chat"
)

func textResponseModel(call func(context.Context, *chat.Request) (string, error)) chat.Model {
	return chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		text, err := call(ctx, request)
		if err != nil {
			return nil, err
		}
		message := chat.NewAssistantMessage(chat.NewTextPart(text))
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonStop}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})
}

func TestBackendMinesAndPublishesOnlyItsPrivateMemoryThroughCapturedModels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.db")
	project, err := (filesystem.DirectoryResolver{}).ResolveExistingDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	owner := openMemoryBackend(t, path, textResponseModel(func(_ context.Context, request *chat.Request) (string, error) {
		if len(request.Messages) != 2 {
			return "", errors.New("expected system and user messages")
		}
		switch calls.Add(1) {
		case 1:
			if request.Messages[1].Text() != "captured conversation" {
				return "", errors.New("extraction did not receive the captured conversation")
			}
		case 2, 3:
			if !strings.Contains(request.Messages[1].Text(), "use local workspace mode") {
				return "", errors.New("curation did not receive the extracted facts")
			}
		default:
			return "", errors.New("unexpected model call")
		}
		return `["use local workspace mode", "verify backend restart"]`, nil
	}))
	store, maintain := owner.store, owner.contracts.Maintain
	input := rpc.MaintenanceInput{SessionID: "ses_mining", Project: project, Compacted: true, Conversation: rpc.Conversation{MessageCount: 4, Transcript: "captured conversation"}}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "CREATE UNIQUE INDEX refuse_second_proposal ON agent_memory_items(project)"); err != nil {
		t.Fatal(err)
	}
	if result, err := callMemory(t.Context(), owner, maintain, "mine", input); err == nil || result.Published {
		t.Fatalf("partially stored proposals acknowledged publication: %+v, %v", result, err)
	}
	before, err := store.State(t.Context(), project)
	if err != nil || before.Watermark != 0 {
		t.Fatalf("failed publication advanced the watermark: %+v, %v", before, err)
	}
	if items, err := store.GenerationItems(t.Context(), project); err != nil || len(items) != 0 {
		t.Fatalf("failed publication retained partial items: %+v, %v", items, err)
	}
	if _, err := db.ExecContext(t.Context(), "DROP INDEX refuse_second_proposal"); err != nil {
		t.Fatal(err)
	}
	input.Conversation = rpc.Conversation{}
	if result, err := callMemory(t.Context(), owner, maintain, "publish-pending", input); err != nil || !result.Published {
		t.Fatalf("pending ledger publication = %+v, %v", result, err)
	}
	if calls.Load() != 3 {
		t.Fatalf("model calls=%d", calls.Load())
	}
	state, err := store.State(t.Context(), project)
	if err != nil || state.Watermark != 2 {
		t.Fatalf("private generation=%+v %v", state, err)
	}
	page, err := callMemory(t.Context(), owner, owner.contracts.List, "", rpc.ListInput{Scope: agentmemory.ScopeProject, CWD: project})
	if err != nil || len(page.Rows) != 2 {
		t.Fatalf("published proposals=%+v %v", page, err)
	}
	for _, item := range page.Rows {
		if item.Status != agentmemory.StatusPending || item.Origin != agentmemory.OriginAuto {
			t.Fatalf("proposal skipped human review=%+v", item)
		}
	}

	if _, err := callMemory(t.Context(), owner, maintain, "no-compaction", rpc.MaintenanceInput{SessionID: "ses_mining", Project: project, Compacted: false, Conversation: rpc.Conversation{MessageCount: 4}}); err != nil {
		t.Fatal(err)
	}
	unchanged, err := store.State(t.Context(), project)
	if err != nil || unchanged != state {
		t.Fatalf("non-compaction advanced memory=%+v %v", unchanged, err)
	}
}

func TestCanceledCurationRestoresPendingLedgerWithoutOverwritingHumanFacts(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "memory.db")
	project, err := (filesystem.DirectoryResolver{}).ResolveExistingDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	curating := make(chan struct{})
	joined := make(chan struct{})
	revoked := &curationRevocationModel{curating: curating, joined: joined}
	owner := openMemoryBackend(t, path, textResponseModel(revoked.reply))
	originalInput := rpc.MaintenanceInput{SessionID: "ses_revoked", Project: project, Compacted: true, Conversation: rpc.Conversation{MessageCount: 4, Transcript: "captured conversation"}}
	callCtx, endCall := context.WithCancel(ctx)
	defer endCall()
	result := make(chan error, 1)
	go func() {
		_, err := callMemory(callCtx, owner, owner.contracts.Maintain, "maintenance", originalInput)
		result <- err
	}()
	select {
	case <-curating:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	added, err := callMemory(ctx, owner, owner.contracts.Add, "human-add", rpc.AddInput{Scope: agentmemory.ScopeProject, CWD: project, Content: "human fact"})
	if err != nil {
		t.Fatal(err)
	}
	content, pinned := "human edit during curation", true
	human, err := callMemory(ctx, owner, owner.contracts.Update, "human-edit", rpc.UpdateInput{ID: added.Item.ID.String(), ExpectedRevision: added.Item.Revision, Content: &content, Pinned: &pinned})
	if err != nil {
		t.Fatal(err)
	}
	endCall()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("canceled curation published success")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-joined:
	default:
		t.Fatal("canceled maintenance returned before joining model work")
	}
	state, err := owner.store.State(ctx, project)
	if err != nil || state.Watermark != 0 {
		t.Fatalf("canceled generation=%+v err=%v", state, err)
	}
	pending, err := owner.store.PendingLedger(ctx, project, state.Watermark, agentmemory.MaxLedgerFoldFacts)
	if err != nil || len(pending) != 1 {
		t.Fatalf("cancellation lost committed extraction: %+v %v", pending, err)
	}
	owner.close()
	recovery := &ledgerRecoveryModel{}
	owner = openMemoryBackend(t, path, textResponseModel(recovery.reply))
	if _, found, err := memoryReceipt(ctx, owner, owner.contracts.Maintain, "maintenance", originalInput); err != nil || found {
		t.Fatalf("canceled model work became known receipt: %t, %v", found, err)
	}
	if _, err := callMemory(ctx, owner, owner.contracts.Maintain, "maintenance", originalInput); err == nil {
		t.Fatal("pending original maintenance restarted model work")
	}
	input := rpc.MaintenanceInput{SessionID: "ses_revoked", Project: project, Compacted: true}
	published, err := callMemory(ctx, owner, owner.contracts.Maintain, "recover-pending-ledger", input)
	if err != nil || !published.Published {
		t.Fatalf("pending recovery=%+v %v", published, err)
	}
	if recovery.calls.Load() != 1 {
		t.Fatalf("pending recovery model calls=%d", recovery.calls.Load())
	}
	recovered, err := owner.store.State(ctx, project)
	if err != nil || recovered.Watermark != pending[0].Sequence {
		t.Fatalf("recovery watermark=%+v %v", recovered, err)
	}
	page, err := callMemory(ctx, owner, owner.contracts.List, "", rpc.ListInput{Scope: agentmemory.ScopeProject, CWD: project})
	if err != nil || len(page.Rows) != 2 {
		t.Fatalf("recovered private facts=%+v %v", page, err)
	}
	foundHuman, foundProposal := false, false
	for _, item := range page.Rows {
		if item.ID == human.ID {
			foundHuman = item.Content == human.Content && item.Pinned && item.Origin == agentmemory.OriginUser && item.Status == agentmemory.StatusActive
		} else {
			foundProposal = item.Content == "automatic proposal" && item.Status == agentmemory.StatusPending && item.Origin == agentmemory.OriginAuto
		}
	}
	if !foundHuman || !foundProposal {
		t.Fatalf("curation replaced human authority: %+v", page.Rows)
	}
	repeated, err := callMemory(ctx, owner, owner.contracts.Maintain, "recover-pending-ledger", input)
	if err != nil || repeated != published {
		t.Fatalf("settled recovery repeated publication: %+v %v", repeated, err)
	}
	final, err := owner.store.State(ctx, project)
	if err != nil || final != recovered {
		t.Fatalf("settled recovery advanced generation: %+v %v", final, err)
	}
}

// curationRevocationModel extracts one proposal, then parks the curation call
// until its caller cancels it and records that the call was joined.
type curationRevocationModel struct {
	calls            atomic.Int32
	curating, joined chan struct{}
}

func (m *curationRevocationModel) reply(ctx context.Context, _ *chat.Request) (string, error) {
	switch m.calls.Add(1) {
	case 1:
		return `["automatic proposal"]`, nil
	case 2:
		close(m.curating)
		<-ctx.Done()
		close(m.joined)
		return "", ctx.Err()
	default:
		return "", errors.New("unexpected model call")
	}
}

// ledgerRecoveryModel accepts exactly one curation of the original pending ledger.
type ledgerRecoveryModel struct{ calls atomic.Int32 }

func (m *ledgerRecoveryModel) reply(_ context.Context, request *chat.Request) (string, error) {
	if m.calls.Add(1) != 1 || len(request.Messages) != 2 || !strings.Contains(request.Messages[1].Text(), "automatic proposal") {
		return "", errors.New("pending recovery did not curate the original ledger")
	}
	return `["automatic proposal"]`, nil
}
