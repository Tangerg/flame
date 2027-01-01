package bootstrap

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/models/catalog"
)

func contentOf(parts ...*sdk.ResourceContents) sdk.ResourceHandler {
	return func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		return &sdk.ReadResourceResult{Contents: parts}, nil
	}
}

func TestTheAgentReadsWhatItsMCPServersOffer(t *testing.T) {
	picture := []byte("\x89PNG\r\n\x1a\n")
	library := sdk.NewServer(&sdk.Implementation{Name: "library"}, &sdk.ServerOptions{PageSize: 2})
	library.AddResource(&sdk.Resource{URI: "library://cover.png", Name: "cover", MIMEType: "image/png", Size: 8},
		contentOf(&sdk.ResourceContents{URI: "library://cover.png", MIMEType: "image/png", Blob: picture}))
	library.AddResource(&sdk.Resource{URI: "library://new", Name: "new"}, contentOf(
		&sdk.ResourceContents{URI: "library://new/1", Text: "Emma"}, &sdk.ResourceContents{URI: "library://new/2", Text: "Ulysses"},
	))
	library.AddResource(&sdk.Resource{URI: "library://rules", Name: "rules", Title: "House rules", Description: "When to bring books back."},
		contentOf(&sdk.ResourceContents{URI: "library://rules", Text: "Bring books back within a month."}))
	library.AddResourceTemplate(&sdk.ResourceTemplate{URITemplate: "library://books/{title}", Name: "book"}, func(_ context.Context, request *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		return nil, sdk.ResourceNotFoundError(request.Params.URI)
	})
	plain := sdk.NewServer(&sdk.Implementation{Name: "plain"}, nil)
	plain.AddTool(&sdk.Tool{Name: "ping", InputSchema: jsontext.Value(`{"type":"object"}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{}, nil
	})

	unreachable := httptest.NewServer(nil)
	unreachable.Close()
	addresses := map[string]string{"closed": unreachable.URL}
	for name, server := range map[string]*sdk.Server{"library": library, "plain": plain} {
		transport := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil))
		t.Cleanup(transport.Close)
		addresses[name] = transport.URL
	}

	var next atomic.Pointer[chat.ToolCall]
	var read atomic.Pointer[chat.ToolResult]
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = scriptedProviders{
		facts: &catalog.Model{ID: cfg.defaultSelection.Model(), ToolCall: true, Modalities: catalog.Modalities{
			Input: []catalog.Modality{catalog.ModalityText, catalog.ModalityImage}, Output: []catalog.Modality{catalog.ModalityText},
		}},
		model: chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
			if len(request.Tools) == 0 {
				return completedTextResponse("title"), nil
			}
			if result := toolResultNamed(request, next.Load().Name); result != nil {
				read.Store(result)
				return completedTextResponse("read"), nil
			}
			return toolCallResponse(deferredToolCall(request, "discover", *next.Load())), nil
		}),
	}
	r := poMCPOpen(t, cfg)
	installExternalConnector(r)
	r.awaitTool(poMCPActivate(r, filepath.Join(firstPartyPackages, "mcp-resources")).ID, "mcp_read_resource")
	for name, state := range map[string]protocol.MCPServerState{"library": protocol.MCPServerReady, "plain": protocol.MCPServerReady, "closed": protocol.MCPServerFailed} {
		r.createUserServer(protocol.MCPServerDraft{
			Name: name, Enabled: true, HandshakeMS: 5000,
			Connection: protocol.MCPConnectionWrite{Transport: protocol.MCPTransportHTTP, URL: addresses[name]},
		}, fixtureCommandKey("add-"+name))
		r.waitServerState(t.Context(), name, state)
	}

	ask := func(tool string, arguments map[string]any) chat.ToolResult {
		t.Helper()
		next.Store(&chat.ToolCall{ID: "ask", Name: tool, Arguments: generatedJSON(t, arguments).String()})
		label := tool + next.Load().Arguments
		r.requireCompleted(r.runText(r.travelSession(label), "What is there to read?", fixtureCommandKey(label)))
		return *read.Load()
	}
	text := func(result chat.ToolResult) string {
		text, _ := result.Output.Text()
		return text
	}
	type offer struct {
		Server     string              `json:"server"`
		Resources  []map[string]string `json:"resources"`
		NextCursor string              `json:"next_cursor"`
		Problem    string              `json:"problem"`
	}
	list := func(arguments map[string]any) (offers []offer, cursor string) {
		t.Helper()
		var listed struct {
			Servers []offer `json:"servers"`
		}
		if err := json.Unmarshal([]byte(text(ask("mcp_list_resources", arguments))), &listed); err != nil {
			t.Fatal(err)
		}
		last := &listed.Servers[len(listed.Servers)-1]
		cursor, last.NextCursor = last.NextCursor, ""
		return listed.Servers, cursor
	}
	offers, cursor := list(map[string]any{})
	if want := []offer{{Server: "closed", Resources: []map[string]string{}, Problem: "closed is not connected"}, {Server: "library", Resources: []map[string]string{
		{"uri": "library://cover.png", "name": "cover", "media_type": "image/png", "bytes": "8"}, {"uri": "library://new", "name": "new"},
	}}}; !reflect.DeepEqual(offers, want) || cursor == "" {
		t.Fatalf("the agent lists %+v and gets the cursor %q", offers, cursor)
	}
	offers, cursor = list(map[string]any{"server": "library", "cursor": cursor})
	if want := []offer{{Server: "library", Resources: []map[string]string{
		{"uri": "library://rules", "name": "rules", "title": "House rules", "description": "When to bring books back."}, {"uri_template": "library://books/{title}", "name": "book"},
	}}}; !reflect.DeepEqual(offers, want) || cursor != "" {
		t.Fatalf("the agent goes on with %+v and gets the cursor %q", offers, cursor)
	}
	for uri, want := range map[string]string{
		"library://rules":      "Bring books back within a month.",
		"library://new":        "[library://new/1]\nEmma\n\n[library://new/2]\nUlysses",
		"library://books/Emma": "library answered: Resource not found",
	} {
		result := ask("mcp_read_resource", map[string]any{"server": "library", "uri": uri})
		if text(result) != want || result.IsError != strings.Contains(want, "answered") {
			t.Errorf("the agent reads %q (error %t) at %s, want %q", text(result), result.IsError, uri, want)
		}
	}
	cover := ask("mcp_read_resource", map[string]any{"server": "library", "uri": "library://cover.png"}).Output.Content
	if len(cover) != 1 || cover[0].Media == nil || cover[0].Media.Name != "cover.png" || !bytes.Equal(cover[0].Media.Source.Bytes, picture) {
		t.Fatalf("the agent reads %+v, want the picture", cover)
	}
}

// A server of an earlier protocol does not say what its question is about. One
// about a resource must not show up in the Session whose call is in progress.
func TestAnMCPQuestionAboutAResourceShowsInNoSession(t *testing.T) {
	called, leave := make(chan struct{}), make(chan struct{})
	remote := sdk.NewServer(&sdk.Implementation{Name: travelServer}, &sdk.ServerOptions{SupportedProtocolVersions: []string{"2025-11-25"}})
	remote.AddTool(&sdk.Tool{Name: travelTool, InputSchema: jsontext.Value(`{"type":"object"}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		close(called)
		<-leave
		return &sdk.CallToolResult{}, nil
	})
	remote.AddResource(&sdk.Resource{URI: "travel://terms", Name: "terms"}, func(ctx context.Context, request *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		_, err := request.Session.Elicit(ctx, &travelForm)
		return nil, err
	})
	runtime, _, _ := openTravelRuntime(t, remote, nil)
	answerCall := sync.OnceFunc(func() { close(leave) })
	t.Cleanup(answerCall)
	booking := runtime.startText(runtime.travelSession("trip"), "Book a hotel.", fixtureCommandKey("book"))
	waitForSignal(t, called, "the call")
	runtime.mustFail(delivery.MCPResourcesRead, protocol.ReadMCPResourceRequest{Server: travelServer, URI: "travel://terms"}, "", protocol.ErrServerRefused)
	answerCall()
	awaitBoundary(t, booking, "the Run to end")
	runtime.requireCompleted(booking.rootID)
}
