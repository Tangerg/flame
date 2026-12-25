package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	frame "github.com/Tangerg/frame/sdk/go"

	rpc "github.com/Tangerg/flame/plugins/knowledgebase/internal/contract"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/wire"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func TestImportPublishesItsOnlyReceiptAndAFailedEmbeddingChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knowledge.db")
	store, err := openStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.db.Close() })
	var calls atomic.Int32
	var lost atomic.Bool
	library, err := newLibrary(store, func(context.Context) (embed, error) {
		return func(_ context.Context, texts []string) (pluginsdk.TextEmbeddings, error) {
			calls.Add(1)
			if lost.Load() {
				return pluginsdk.TextEmbeddings{}, errors.New("embedding response lost")
			}
			vectors := make([][]float32, len(texts))
			for i := range vectors {
				vectors[i] = []float32{1, 0}
			}
			return pluginsdk.TextEmbeddings{Space: "space-a", Vectors: vectors}, nil
		}, nil
	}, artifactSources{})
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	command := func(id string, input wire.ImportInput) frame.Invocation {
		encoded, err := framevalue.EncodeJSON(input)
		if err != nil {
			t.Fatal(err)
		}
		invocation, err := frame.NewCommandInvocation(id, contracts.Import.Method().Name(), encoded)
		if err != nil {
			t.Fatal(err)
		}
		return invocation
	}
	imported := func(id string, input wire.ImportInput) (knowledge.Header, error) {
		return library.importDocument(t.Context(), command(id, input), input)
	}
	input := wire.ImportInput{Content: knowledge.Content{ID: "guide", Title: "Guide", Source: "docs/guide.md", Text: "A source-owned document."}}
	resolver := library.resolve
	unavailable := errors.New("callback unavailable")
	library.resolve = func(context.Context) (embed, error) { return nil, unavailable }
	if _, err := imported("original", input); !errors.Is(err, unavailable) || calls.Load() != 0 {
		t.Fatalf("unavailable callback: %v", err)
	}
	library.resolve = resolver
	first, err := imported("original", input)
	if err != nil || first.Revision != 1 {
		t.Fatalf("import = %+v, %v", first, err)
	}
	if err := store.db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.db.Close() })
	library.store = reopened
	for range 2 {
		replayed, err := imported("original", input)
		if err != nil || replayed != first || calls.Load() != 1 {
			t.Fatalf("receipt replay changed ownership: %+v, calls=%d, %v", replayed, calls.Load(), err)
		}
	}
	changed := input
	changed.Content.Text = "Another intent."
	if _, err := imported("original", changed); !errors.Is(err, frame.ErrConflict) {
		t.Fatalf("changed intent = %v", err)
	}
	staleCalls := calls.Load()
	if _, err := imported("stale", input); !refusedAs(err, "revision_conflict") || calls.Load() != staleCalls {
		t.Fatalf("stale import dispatched embedding: calls=%d %v", calls.Load(), err)
	}
	if _, err := imported("stale", input); err == nil || calls.Load() != staleCalls {
		t.Fatalf("known refusal was re-executed: %v", err)
	}
	input.ExpectedRevision = 1
	lost.Store(true)
	if _, err := imported("lost", input); !refusedAs(err, "embedding_failed") {
		t.Fatalf("lost embedding = %v", err)
	}
	if _, err := library.search(t.Context(), wire.SearchInput{Query: "guide", Limit: 1}); err == nil {
		t.Fatal("a search without its embedding found something")
	} else if code, refused := classify(err); !refused || code != "embedding_failed" {
		t.Fatalf("search without its embedding = %v", err)
	}
	_, admitted, err := pluginstorage.Receipts(reopened.db).Read(t.Context(), pluginsdk.ReceiptRequest{ID: "lost", Method: contracts.Import.Method().Name(), InputDigest: command("lost", input).Input().Digest()})
	if err != nil || admitted {
		t.Fatalf("an import without its embeddings left a receipt: %t, %v", admitted, err)
	}
	if summaries, err := reopened.summaries(t.Context(), ""); err != nil || len(summaries) != 1 || summaries[0].Header != first {
		t.Fatalf("failed publication changed the document: %+v, %v", summaries, err)
	}
	if err := reopened.db.RunInTx(t.Context(), func(ctx context.Context) error {
		_, err := reopened.db.Executor(ctx).ExecContext(ctx, `UPDATE documents SET source='{"content":{}}'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_, err = reopened.summaries(t.Context(), "")
	if _, refused := classify(err); err == nil || refused {
		t.Fatalf("corruption became a business refusal: %v", err)
	}
}

func refusedAs(err error, code string) bool {
	refusal, ok := frame.RefusalOf(err)
	return ok && refusal.Code == code
}
