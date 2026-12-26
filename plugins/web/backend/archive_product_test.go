package main

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/flame/plugins/web/internal/capture"
	rpc "github.com/Tangerg/flame/plugins/web/internal/contract"
	"github.com/Tangerg/flame/plugins/web/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/tools/httpreq"
	"github.com/Tangerg/scope/tools/web"
)

func TestBrowseChecksTheArchiveAfterServingAPage(t *testing.T) {
	data := t.TempDir()
	store, err := openStore(t.Context(), filepath.Join(data, "pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.db.Close(); err != nil {
			t.Error(err)
		}
	})
	content := capture.Content{URL: "https://example.org/report", Format: web.FormatText, Text: strings.Repeat("山", capture.MaxPageRunes-1) + "\x00🙂x"}
	doc, err := store.capture(t.Context(), content)
	if err != nil {
		t.Fatal(err)
	}

	unused := errors.New("browse never reaches the network")
	research, err := newResearch(store, func(context.Context, *web.FetchRequest) (string, error) { return "", unused }, func(context.Context, *web.SearchRequest) ([]*web.SearchResult, error) { return nil, unused })
	if err != nil {
		t.Fatal(err)
	}
	requests, err := newRequests(httpreq.ClientConfig{})
	if err != nil {
		t.Fatal(err)
	}
	unit, err := newUnit(research, requests)
	if err != nil {
		t.Fatal(err)
	}
	lifetime := frame.NewLifetime(t.Context())
	t.Cleanup(func() {
		if _, err := lifetime.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	prepared, err := unit.Open(t.Context(), backend.Setup{Lifetime: lifetime})
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	browse := func(ctx context.Context, query wire.BrowseInput) (capture.Page, error) {
		return contracts.Browse.Query(ctx, prepared.Exports[contribution], query)
	}
	ctx, err := framecall.WithInvocation(t.Context(), framecall.Invocation{ID: "browse-archive", Origin: extension.Human, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "web"}})
	if err != nil {
		t.Fatal(err)
	}
	query := wire.BrowseInput{SnapshotID: doc.ID(), Offset: capture.MaxPageRunes - 1, Limit: 2}
	page, err := browse(ctx, query)
	if err != nil || page.Content != "\x00🙂" || page.TotalRunes != capture.MaxPageRunes+2 || page.NextOffset == nil || *page.NextOffset != capture.MaxPageRunes+1 {
		t.Fatalf("Unicode page across the index boundary: %+v, %v", page, err)
	}
	change := func(query string) {
		t.Helper()
		if err := store.db.RunInTx(t.Context(), func(ctx context.Context) error {
			_, err := store.db.Executor(ctx).ExecContext(ctx, query, doc.ID())
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	change("UPDATE snapshots SET content=json_set(content, '$.text', 'changed') WHERE id=?")
	if _, err := browse(ctx, query); err == nil {
		t.Fatal("served a page after the archive changed under its content ID")
	}
	if _, err := store.capture(t.Context(), content); err != nil {
		t.Fatal(err)
	}
	if repaired, err := browse(ctx, query); err != nil || repaired.Content != page.Content {
		t.Fatalf("the page after it was fetched again: %+v, %v", repaired, err)
	}
	change("DELETE FROM snapshots WHERE id=?")
	_, err = browse(ctx, query)
	if refusal, ok := frame.RefusalOf(err); !ok || refusal.Code != "snapshot_not_found" {
		t.Fatalf("browse after eviction: %v", err)
	}
}

func TestAPageFetchedAgainIsTheLastToBeEvicted(t *testing.T) {
	store, err := openStore(t.Context(), filepath.Join(t.TempDir(), "pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	fetch := func(name string) string {
		t.Helper()
		document, err := store.capture(t.Context(), capture.Content{URL: "https://example.org/" + name, Format: web.FormatText, Text: name})
		if err != nil {
			t.Fatal(err)
		}
		return document.ID()
	}
	again, once := fetch("again"), fetch("once")
	for page := range capture.MaxDocuments - 2 {
		fetch(strconv.Itoa(page))
	}
	fetch("again")
	fetch("one more")
	if _, err := store.read(t.Context(), again); err != nil {
		t.Fatalf("the page that was fetched again: %v", err)
	}
	if _, err := store.read(t.Context(), once); !errors.Is(err, capture.ErrNotFound) {
		t.Fatalf("the oldest page of a full archive: %v", err)
	}
}
