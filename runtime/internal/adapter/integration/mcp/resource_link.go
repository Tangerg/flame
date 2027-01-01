package mcp

import (
	"cmp"
	"context"
	"strconv"
	"strings"

	sdk "github.com/Tangerg/go-sdk/mcp"
)

// spellLinks turns the links to resources in the result of a Tool into text. What
// they lead to stays on the server, so there is no media for a model to read.
func spellLinks(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
		result, err := next(ctx, method, request)
		called, ok := result.(*sdk.CallToolResult)
		if err != nil || !ok {
			return result, err
		}
		for at, block := range called.Content {
			link, ok := block.(*sdk.ResourceLink)
			if !ok {
				continue
			}
			text := linkText(link)
			// The texts of a result are joined without anything between them.
			if isText(called.Content, at-1) {
				text = "\n" + text
			}
			if isText(called.Content, at+1) {
				text += "\n"
			}
			called.Content[at] = &sdk.TextContent{Text: text}
		}
		return called, nil
	}
}

func isText(blocks []sdk.Content, at int) bool {
	if at < 0 || at >= len(blocks) {
		return false
	}
	_, ok := blocks[at].(*sdk.TextContent)
	return ok
}

func linkText(link *sdk.ResourceLink) string {
	var text strings.Builder
	text.WriteString("[resource ")
	if name := cmp.Or(link.Title, link.Name); name != "" {
		text.WriteString(strconv.Quote(name) + " ")
	}
	text.WriteString("at " + link.URI)
	if link.MIMEType != "" {
		text.WriteString(", " + link.MIMEType)
	}
	text.WriteString("]")
	if link.Description != "" {
		text.WriteString(" " + link.Description)
	}
	return text.String()
}
