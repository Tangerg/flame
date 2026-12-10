package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/plugins/web/internal/capture"
	rpc "github.com/Tangerg/flame/plugins/web/internal/contract"
	"github.com/Tangerg/flame/plugins/web/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/tools/web"
)

func TestMain(tests *testing.M) {
	if os.Getenv("FLAME_TEST_WEB_PROCESS") == "1" {
		main()
		return
	}
	os.Exit(tests.Run())
}

func TestBrowseChecksTheArchiveAfterServingAPage(t *testing.T) {
	data := t.TempDir()
	store, err := openStore(t.Context(), filepath.Join(data, "web.db"))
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

	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = append(os.Environ(), "FLAME_TEST_WEB_PROCESS=1", "PLUGIN_DATA="+data)
	client := sdk.NewClient(&sdk.Implementation{Name: "web-archive-test"}, nil)
	if err := pluginmcp.RegisterClient(client); err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(t.Context(), &sdk.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := pluginmcp.SetUp(t.Context(), session, []pluginmcp.SetupContribution{}, sdk.ParamsBase{}); err != nil {
		t.Fatal(err)
	}
	if err := pluginmcp.Activate(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	contracts, err := rpc.NewContracts()
	if err != nil {
		t.Fatal(err)
	}
	capability, err := pluginmcp.ResolveCapability(t.Context(), session, capabilityExport, contracts.Capability)
	if err != nil {
		t.Fatal(err)
	}
	browse, err := contracts.Browse.Bind(capability)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := pluginmcp.WithInvocation(t.Context(), framecall.Invocation{ID: "browse-archive", Origin: extension.Human, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: "web"}})
	if err != nil {
		t.Fatal(err)
	}
	query := wire.BrowseInput{SnapshotID: doc.ID(), Offset: capture.MaxPageRunes - 1, Limit: 2}
	page, err := browse.Call(ctx, query)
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
	if _, err := browse.Call(ctx, query); err == nil {
		t.Fatal("served a page after the archive changed under its content ID")
	}
	if _, err := store.capture(t.Context(), content); !errors.Is(err, errStoredSnapshot) {
		t.Fatalf("capture over a damaged row: %v", err)
	}
	change("DELETE FROM snapshots WHERE id=?")
	_, err = browse.Call(ctx, query)
	if refusal, ok := errors.AsType[*frame.Refusal](err); !ok || refusal.Code != "snapshot_not_found" {
		t.Fatalf("browse after eviction: %v", err)
	}
}
