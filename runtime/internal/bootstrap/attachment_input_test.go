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
	picture, _, err := r.Endpoint().StageContent(t.Context(), image, image.Key, protocol.ContentDigest(image.Data))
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
	if _, err := first.Endpoint().ReadContent(delegated, upload.Value.Ref); !errors.Is(err, delivery.ErrContentGone) {
		t.Fatalf("another principal could resolve the uploaded input: %v", err)
	}
	independent := protocol.Upload{Scope: first.Endpoint().Scope(t.Context()), Key: upload.Receipt.Key, Purpose: "attachment", MediaType: "text/plain", Data: []byte("private")}
	if _, _, err := first.Endpoint().StageContent(delegated, independent, "wrong-scope", protocol.ContentDigest(independent.Data)); !errors.Is(err, protocol.ErrScopeMismatch) {
		t.Fatalf("accepted the owner's scope for a delegated upload: %v", err)
	}
	independent.Scope = first.Endpoint().Scope(delegated)
	other, created, err := first.Endpoint().StageContent(delegated, independent, "delegated-upload", protocol.ContentDigest(independent.Data))
	if err != nil || !created || other.Receipt.Scope != independent.Scope || other.Value.Ref == upload.Value.Ref {
		t.Fatalf("delegated upload shared owner's idempotency key: %+v, %v", other, err)
	}
	if _, err := first.Endpoint().ReadContent(ctx, other.Value.Ref); !errors.Is(err, delivery.ErrContentGone) {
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
	data, err := reopened.ReadContent(ctx, ref.Ref)
	if err != nil || string(data) != payload {
		t.Fatalf("download after restart: %q,%v", data, err)
	}
}
