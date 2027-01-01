package bootstrap

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"slices"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/models/catalog"
)

// A Tool can return what its model does not read. The result stays in the
// conversation, so refusing it would end the Session.
func TestASessionGoesOnAfterAToolReturnedMedia(t *testing.T) {
	picture := []byte("\x89PNG\r\n\x1a\n")
	remote := sdk.NewServer(&sdk.Implementation{Name: travelServer}, nil)
	remote.AddTool(&sdk.Tool{Name: travelTool, InputSchema: jsontext.Value(`{"type":"object"}`)}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{Content: []sdk.Content{
			&sdk.TextContent{Text: "Two rooms left."},
			&sdk.ImageContent{MIMEType: "image/png", Data: picture},
			&sdk.ImageContent{MIMEType: "image/svg+xml", Data: []byte("<svg/>")},
			&sdk.ResourceLink{URI: "travel://terms", Name: "terms", Title: "Terms", MIMEType: "text/markdown", Description: "How to cancel."},
			&sdk.ResourceLink{URI: "travel://map", Name: "map"},
		}}, nil
	})
	const (
		drawing  = "[image/svg+xml of 6 bytes that cannot be shown to you]"
		terms    = "[resource \"Terms\" at travel://terms, text/markdown] How to cancel."
		location = "\n[resource \"map\" at travel://map]"
		links    = terms + location
	)
	for name, input := range map[string][]catalog.Modality{
		"text":              {catalog.ModalityText},
		"text and pictures": {catalog.ModalityText, catalog.ModalityImage},
	} {
		t.Run(name, func(t *testing.T) {
			facts := &catalog.Model{ID: testRuntimeConfig(t).defaultSelection.Model(), ToolCall: true, Modalities: catalog.Modalities{Input: input, Output: input[:1]}}
			runtime, _, model := openTravelRuntime(t, remote, facts)
			sessionID := runtime.travelSession("trip")
			for _, text := range []string{"Book a hotel.", "Book a second one."} {
				runtime.requireCompleted(runtime.runText(sessionID, text, fixtureCommandKey(text)))
			}
			results := model.results()
			if len(results) != 2 {
				t.Fatalf("the model read %d results", len(results))
			}
			for _, result := range results {
				if len(input) == 1 {
					if text, _ := result.Output.Text(); text != "Two rooms left.[image/png of 8 bytes that cannot be shown to you]"+drawing+links {
						t.Fatalf("the model read %q", text)
					}
					continue
				}
				shown := result.Output.Content[1].Media
				if shown == nil || !bytes.Equal(shown.Source.Bytes, picture) {
					t.Fatalf("the model read %+v, want the picture", result.Output.Content[1])
				}
				result.Output.Content = append([]content.Block{result.Output.Content[0]}, result.Output.Content[2:]...)
				if text, _ := result.Output.Text(); text != "Two rooms left."+drawing+links {
					t.Fatalf("the model read %q around the picture", text)
				}
			}
			result := []string{"Two rooms left.", "image/png: " + string(picture), "image/svg+xml: <svg/>", terms, location}
			want := slices.Concat(result, result)
			if shown := runtime.shownResults(sessionID); !slices.Equal(shown, want) {
				t.Fatalf("clients show %q", shown)
			}
			archive, err := runtime.api.exportArchive(t.Context(), sessionID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := restoreArchive(t.Context(), runtime.Endpoint(), *archive); err != nil {
				t.Fatal(err)
			}
			if shown := runtime.shownResults(sessionID); !slices.Equal(shown, want) {
				t.Fatalf("clients show %q after the transfer", shown)
			}
		})
	}
}

// shownResults lists the parts of every Tool result as a client shows them.
func (r *poMCPRuntime) shownResults(sessionID string) []string {
	r.t.Helper()
	session := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: sessionID}, "").(*protocol.SessionInfo)
	items := r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: session.Key(), Kind: []protocol.ItemKind{protocol.ItemTool}, Order: protocol.ItemOrderAsc}, "").(*protocol.ItemPage)
	var parts []string
	for _, item := range items.Data {
		for _, block := range item.Body.Result {
			if block.Content == nil {
				parts = append(parts, block.Text)
				continue
			}
			read, err := r.Endpoint().ReadContent(r.t.Context(), block.Content.Ref)
			if err != nil {
				r.t.Fatal(err)
			}
			parts = append(parts, read.MediaType+": "+string(read.Data))
		}
	}
	return parts
}
