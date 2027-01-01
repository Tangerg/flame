package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
)

type commandReservationGate struct {
	delivery.CommandStore
	key      string
	reserved chan<- struct{}
	proceed  <-chan struct{}
}

func (g commandReservationGate) Claim(ctx context.Context, claim operation.ReplayClaim, owner operation.SettlementOwner, settlement []byte) (operation.ReplayRecord, bool, error) {
	record, claimed, err := g.CommandStore.Claim(ctx, claim, owner, settlement)
	if err == nil && claimed && claim.Key == g.key {
		close(g.reserved)
		<-g.proceed
	}
	return record, claimed, err
}

func TestContendedUploadTimesOutWithoutDecidingTheOriginalCommand(t *testing.T) {
	cfg := testRuntimeConfig(t)
	host := assembleTestRuntime(t, cfg)
	key := fixtureCommandKey("slow-upload")
	claimed, proceed := make(chan struct{}), make(chan struct{})
	host.application.delivery.Store = commandReservationGate{cfg.stores.Idempotency, key, claimed, proceed}
	serveProtocolRuntime(t, host)
	client := connectRuntimeHTTP(t, host, 1<<20)
	release := sync.OnceFunc(func() { close(proceed) })
	defer release()
	budget := protocol.CommandOptions{}.WaitBudget()
	ctx, cancel := context.WithTimeout(t.Context(), budget+lifecycleWaitBudget(t))
	defer cancel()
	upload := protocol.Upload{Scope: host.Endpoint().Scope(ctx), Key: key, Purpose: protocol.ContentAttachment, MediaType: "text/plain", Data: []byte("once")}
	type response struct {
		decision *protocol.ContentDecision
		err      error
	}
	submitted := make(chan response, 1)
	go func() {
		decision, err := client.StageContent(ctx, upload)
		submitted <- response{decision, err}
	}()
	select {
	case <-claimed:
	case result := <-submitted:
		t.Fatalf("upload ended before reservation: %+v", result)
	case <-ctx.Done():
		t.Fatal("original upload did not reserve the key")
	}
	started := time.Now()
	duplicate, err := client.StageContent(ctx, upload)
	elapsed := time.Since(started)
	release()
	problem, ok := errors.AsType[*runtimeclient.TransportError](err)
	if elapsed < budget || duplicate != nil || !errors.Is(err, protocol.ErrCommandProcessing) ||
		!errors.Is(err, runtimeclient.ErrAcknowledgementUnknown) || !ok || problem.StatusCode != http.StatusServiceUnavailable ||
		problem.Problem == nil || problem.Problem.Failure.Recorded != nil || problem.Problem.Failure.Recovery != protocol.RecoverLookup {
		t.Fatalf("duplicate after %s = %+v, %v, problem %+v", elapsed, duplicate, err, problem)
	}
	original := <-submitted
	if original.err != nil || original.decision == nil {
		t.Fatalf("first upload did not commit: %v", original.err)
	}
	proof, err := client.GetCommand(ctx, protocol.GetCommandRequest{Key: key})
	if err != nil || proof.Outcome != protocol.DecisionDone || !reflect.DeepEqual(proof.Receipt, &original.decision.Receipt) {
		t.Fatalf("lost original upload receipt: %+v, %v", proof, err)
	}
}

func TestRunNamesTheContentThatItsModelDoesNotRead(t *testing.T) {
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = scriptedProviders{model: newReplyStub("I see a slide."), facts: &catalog.Model{
		ID: cfg.defaultSelection.Model(), ToolCall: true,
		Modalities: catalog.Modalities{Input: []catalog.Modality{catalog.ModalityText}, Output: []catalog.Modality{catalog.ModalityText}},
	}}
	r := poMCPOpen(t, cfg)
	image := protocol.Upload{Scope: r.Endpoint().Scope(t.Context()), Key: fixtureCommandKey("picture"), Purpose: protocol.ContentAttachment, MediaType: "image/png", Data: []byte("a slide")}
	picture, _, err := r.Endpoint().StageContent(t.Context(), image, image.Key, nil)
	if err != nil {
		t.Fatal(err)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "A picture for a model that reads text"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	started, events, err := r.api.startObserved(t.Context(), session.ID, []protocol.InputBlock{
		{Kind: protocol.InputText, Text: "What does this slide say?"},
		{Kind: protocol.InputImage, Ref: picture.Value.Ref, SHA256: picture.Value.SHA256},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "Run with a picture")
	ended := r.must(delivery.RunsGet, getRunRequest(t, r.api, started.RunID), "").(*protocol.RunDetail).Run
	if ended.Outcome == nil || ended.Outcome.Problem == nil || ended.Outcome.Problem.Code != protocol.ProblemModelUnavailable ||
		ended.Outcome.Problem.Message != "model anthropic/claude-test is not usable: claude-test does not accept image input" {
		t.Fatalf("Run with a picture = %+v, problem = %+v", ended, ended.Outcome.Problem)
	}
}

func TestDamagedAttachmentCannotStartARun(t *testing.T) {
	cfg := testRuntimeConfig(t)
	ctx := t.Context()
	r := poMCPOpen(t, cfg)
	upload := protocol.Upload{
		Scope: r.Endpoint().Scope(ctx), Key: fixtureCommandKey("archived-attachment"), Purpose: protocol.ContentAttachment,
		MediaType: "text/plain", Name: "note.txt", Data: []byte("original"),
	}
	sent, _, err := r.Endpoint().StageContent(ctx, upload, upload.Key, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.close()
	execRuntimeSQL(t, cfg.stores.DataDirectory, `UPDATE staged_content SET data=CAST('modified' AS BLOB) WHERE name='note.txt'`)
	reopenTestStores(t, &cfg)
	r = poMCPOpen(t, cfg)
	if got, err := r.Endpoint().ReadContent(ctx, sent.Value.Ref); !errors.Is(err, protocol.ErrInternal) || len(got.Data) != 0 {
		t.Errorf("read damaged attachment: %d bytes, %v", len(got.Data), err)
	}
	_, err = r.api.command[*protocol.Started](ctx, "runs.start", protocol.StartRunRequest{
		Target: protocol.StartTarget{
			Kind:    protocol.StartNew,
			Opening: &protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Read an attachment"}},
		},
		Input: []protocol.InputBlock{
			{Kind: protocol.InputText, Text: "Read the note."},
			{Kind: protocol.InputAttachment, Ref: sent.Value.Ref, SHA256: sent.Value.SHA256},
		},
	})
	if !errors.Is(err, protocol.ErrInternal) {
		t.Errorf("start with damaged bytes: %v", err)
	}
	if page, err := r.api.query[*protocol.Page[protocol.SessionCard]](ctx, "sessions.list", protocol.ListSessionsRequest{}); err != nil || len(page.Data) != 0 {
		t.Fatalf("damaged input created a session: %+v %v", page, err)
	}
}

func TestUploadedInputReachesTheModelAndSurvivesRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	var mu sync.Mutex
	var seen []string
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		for _, message := range request.Messages {
			if message.Role != chat.RoleUser {
				continue
			}
			mu.Lock()
			for _, part := range message.Parts {
				if part.Media != nil {
					seen = append(seen, part.Media.Name, string(part.Media.Source.Bytes))
				} else {
					seen = append(seen, part.Text)
				}
			}
			mu.Unlock()
		}
		return completedTextResponse("done"), nil
	})
	const payload = "Deck d1 revision r12, slide s4, element 7."
	ctx := t.Context()
	first, api, _ := openProtocolRuntime(t, model)
	client := connectRuntimeHTTP(t, first, 1<<20)
	upload, err := client.StageContent(ctx, protocol.Upload{Scope: first.Endpoint().Scope(t.Context()), Key: fixtureCommandKey("slide-description"), Purpose: "attachment", Name: "slide.txt", MediaType: "text/plain", Data: []byte(payload)})
	if err != nil {
		t.Fatal(err)
	}
	actor := delegateActor("00000000-0000-0000-0000-000000000001")
	delegated := operation.WithActor(ctx, actor)
	if _, err := first.Endpoint().ReadContent(delegated, upload.Value.Ref); !errors.Is(err, protocol.ErrContentGone) {
		t.Fatalf("another principal could resolve the uploaded input: %v", err)
	}
	independent := protocol.Upload{Scope: first.Endpoint().Scope(t.Context()), Key: upload.Receipt.Key, Purpose: "attachment", MediaType: "text/plain", Data: []byte("private")}
	if _, _, err := first.Endpoint().StageContent(delegated, independent, "wrong-scope", nil); !errors.Is(err, protocol.ErrScopeMismatch) {
		t.Fatalf("accepted the owner's scope for a delegated upload: %v", err)
	}
	independent.Scope = first.Endpoint().Scope(delegated)
	other, created, err := first.Endpoint().StageContent(delegated, independent, "delegated-upload", nil)
	if err != nil || !created || other.Receipt.Scope != independent.Scope || other.Value.Ref == upload.Value.Ref {
		t.Fatalf("delegated upload shared owner's idempotency key: %+v, %v", other, err)
	}
	if _, err := first.Endpoint().ReadContent(ctx, other.Value.Ref); !errors.Is(err, protocol.ErrContentGone) {
		t.Fatalf("owner could read delegated upload: %v", err)
	}
	input := []protocol.InputBlock{
		{Kind: protocol.InputText, Text: "Shorten this title."},
		{Kind: protocol.InputAttachment, Ref: upload.Value.Ref, SHA256: upload.Value.SHA256},
	}
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home), Title: "reference"}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, input, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "referenced run")
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	want := []string{input[0].Text, "--- attached file: \"slide.txt\" ---\n" + payload + "\n--- end attached file ---"}
	mu.Lock()
	received := slices.Clone(seen)
	mu.Unlock()
	if len(received) < len(want) || !slices.Equal(received[:len(want)], want) {
		t.Fatalf("model received %q, want %q", received, want)
	}

	second, api, _ := openProtocolRuntime(t, model)
	items, err := api.query[*protocol.ItemPage](ctx, "items.list", protocol.ListItemsRequest{SessionKey: started.SessionKey, RunID: started.RunID, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(items.Data, func(item protocol.Item) bool { return item.Kind == protocol.ItemUser })
	if index < 0 || items.Data[index].ID != started.UserItemID {
		t.Fatalf("restored items = %+v", items.Data)
	}
	blocks := items.Data[index].Body.Blocks
	if len(blocks) != 2 || blocks[0].Text != input[0].Text || blocks[1].Kind != protocol.BlockAttachment || blocks[1].Content == nil {
		t.Fatalf("restored input=%+v", blocks)
	}
	ref := blocks[1].Content
	if ref.Ref == upload.Value.Ref || ref.SHA256 != upload.Value.SHA256 || ref.Name != "slide.txt" {
		t.Fatalf("attachment did not transfer to session history: %+v", ref)
	}
	reopened := connectRuntimeHTTP(t, second, 1<<20)
	data, err := reopened.ReadContent(ctx, *ref)
	if err != nil || string(data) != payload {
		t.Fatalf("download after restart: %q,%v", data, err)
	}
}

func TestHistoryBoundariesKeepTheSelectedTurnsAndTheirAttachments(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()
	host, api, _ := openProtocolRuntime(t, newReplyStub("saved"))
	e := host.Endpoint()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	turn := func(name string) *protocol.Started {
		t.Helper()
		input := []protocol.InputBlock{{Kind: protocol.InputText, Text: "read " + name}}
		upload := protocol.Upload{Scope: e.Scope(ctx), Key: fixtureCommandKey("input-" + name), Purpose: protocol.ContentAttachment, MediaType: "text/plain", Name: name + ".txt", Data: []byte(name)}
		staged, _, err := e.StageContent(ctx, upload, upload.Key, nil)
		if err != nil {
			t.Fatal(err)
		}
		input = append(input, protocol.InputBlock{Kind: protocol.InputAttachment, Ref: staged.Value.Ref, SHA256: staged.Value.SHA256})
		started, events, err := api.startObserved(ctx, session.ID, input, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, name)
		return started
	}
	first := turn("first")
	second := turn("second")
	third := turn("third")
	fork := historyProposal(t, e, session.ID, first.RunID, protocol.HistoryFork)
	fork.Boundary.Position = protocol.BoundaryBefore
	empty := reviewChange(t, e, fork)
	if empty.Retained != 0 || empty.Removed != 3 || empty.Attachments != 0 || len(empty.AffectedRoots) != 0 {
		t.Fatalf("before the first turn: %+v", empty)
	}
	fork.Boundary.RunID = second.RunID
	preview := reviewChange(t, e, fork)
	if preview.Retained != 1 || preview.Removed != 2 || preview.Attachments != 1 || preview.OpeningItemID != "" || !slices.Equal(preview.AffectedRoots, []string{first.RunID}) {
		t.Fatalf("fork preview: %+v", preview)
	}
	copied, err := e.Call[protocol.Confirmation, *protocol.Forked](ctx, "history.fork", protocol.Confirmation{Preview: preview.Preview}, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("copy-first-only")})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := api.exportArchive(ctx, copied.Session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if copied.ThroughRunID != first.RunID || len(saved.Runs) != 1 || len(saved.UnappliedInputs) != 0 || len(saved.Items) != 2 ||
		len(saved.Runs[0].Messages) != 2 || len(saved.Blobs) != 1 || string(saved.Blobs[0].Data) != "first" {
		t.Fatalf("copied prefix through %s: %d runs, %d unapplied inputs, %d items, blobs %v", copied.ThroughRunID, len(saved.Runs), len(saved.UnappliedInputs), len(saved.Items), saved.Blobs)
	}
	if input := saved.Items[0].Body.Delivery; input == nil || input.UserItemID != saved.Items[0].ID || input.RootRunID != saved.Runs[0].ID || input.Disposition != protocol.InputApplied {
		t.Fatalf("copied opening input: %+v", input)
	}
	fork.Boundary.RunID = saved.Runs[0].ID
	if _, err := api.query[*protocol.HistoryPreview](ctx, "history.preview", fork); !errors.Is(err, protocol.ErrBoundaryInvalid) {
		t.Fatalf("accepted a boundary from another session: %v", err)
	}

	drop := historyProposal(t, e, session.ID, first.RunID, protocol.HistoryRollback)
	drop.Scope = protocol.RollbackHistory
	preview = reviewChange(t, e, drop)
	if preview.Retained != 1 || preview.Removed != 2 || preview.Attachments != 2 || preview.OpeningItemID != second.UserItemID || !slices.Equal(preview.AffectedRoots, []string{second.RunID, third.RunID}) {
		t.Fatalf("rollback preview: %+v", preview)
	}
	result, err := callSessionRollback(ctx, e, protocol.Confirmation{Preview: preview.Preview}, fixtureCommandKey("remove-two-turns"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Draft == nil || result.Draft.RunID != second.RunID || result.Draft.OpeningItemID != second.UserItemID ||
		len(result.Draft.Blocks) != 2 || result.Draft.Blocks[1].Content == nil || result.Draft.Blocks[1].Content.Name != "second.txt" ||
		result.Draft.Blocks[1].Content.Purpose != protocol.ContentAttachment {
		t.Fatalf("restored draft: %+v", result.Draft)
	}
}
