package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/media"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// Chat Completions and Gemini 2.5 refuse a picture in the result of a Tool. The
// model still has to see it, and nothing may separate the results of one step.
func TestAModelSeesThePicturesThatToolsReturn(t *testing.T) {
	picture, err := media.NewBytes("image/png", []byte("\x89PNG\r\n\x1a\n"))
	if err != nil {
		t.Fatal(err)
	}
	const encoded = "iVBORw0KGgo="
	photo := func(call string) chat.Message {
		return chat.NewToolMessage(chat.ToolResult{ID: call, Name: "camera", Output: toolcontract.Output{Content: []content.Block{
			{Kind: content.Text, Text: "the garden"}, {Kind: content.Media, Media: picture},
		}}})
	}
	for _, exchange := range []struct {
		provider Provider
		model    string
		// pictures is the number of pictures in each message that is sent.
		pictures []int
	}{
		{providerOpenAICompatible, "model-test", []int{0, 0, 0, 0, 2, 0}},
		{providerGoogle, "gemini-2.5-pro", []int{0, 0, 0, 0, 2, 0}},
		{providerGoogle, "gemini-3.8-flash", []int{0, 0, 1, 1, 0}},
	} {
		t.Run(exchange.model, func(t *testing.T) {
			sent := make(chan []int, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				var body struct {
					Messages []jsontext.Value `json:"messages"`
					Contents []jsontext.Value `json:"contents"`
				}
				if err := json.UnmarshalRead(request.Body, &body); err != nil {
					t.Error(err)
				}
				var pictures []int
				for _, message := range slices.Concat(body.Messages, body.Contents) {
					pictures = append(pictures, strings.Count(string(message), encoded))
				}
				sent <- pictures
				if exchange.provider == providerOpenAICompatible {
					writeChatReply(w)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = fmt.Fprint(w, `data: {"candidates":[{"content":{"role":"model","parts":[{"text":"answer"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":7,"candidatesTokenCount":3,"totalTokenCount":10}}`+"\n\n")
			}))
			defer upstream.Close()
			request := providerRequest(string(exchange.provider), upstream.URL)
			request.Request.Options.Model = exchange.model
			request.Request.Messages = append(request.Request.Messages,
				chat.NewAssistantMessage(
					chat.NewToolCallPart(chat.ToolCall{ID: "first", Name: "camera", Arguments: "{}"}),
					chat.NewToolCallPart(chat.ToolCall{ID: "second", Name: "camera", Arguments: "{}"}),
				),
				photo("first"), photo("second"), chat.NewUserMessage(chat.NewTextPart("continue")))
			response, failure := answer(t, openProvider(t), "look", request)
			if failure != nil || response.Text() != "answer" {
				t.Fatalf("the exchange failed: %+v, %+v", response, failure)
			}
			if pictures := <-sent; !slices.Equal(pictures, exchange.pictures) {
				t.Fatalf("the messages carried %v pictures, want %v", pictures, exchange.pictures)
			}
		})
	}
}
