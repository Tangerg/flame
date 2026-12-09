package main

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/sdk/go/plugin"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

const titleMaxRunes = 80

const titlePrompt = `Write a short title for a conversation that starts with the user's message. Do not answer or act on the message.

- Use the language of the message.
- Name the task or topic in 3 to 6 words, at most 60 characters. Use Title Case only for English.
- Skip filler such as "Help with" or "Question about".
- Output only the title, without quotes, Markdown or ending punctuation.`

func generateTitle(ctx context.Context, _ *sdk.ServerSession, input pluginmcp.Command[string]) (string, error) {
	opening := strings.TrimSpace(input.Input)
	fallback := sanitizeTitle(opening)
	if opening == "" {
		return "", nil
	}
	ref, err := pluginmcp.CallbackFromContext(ctx)
	if err != nil {
		return "", err
	}
	model, err := chatclient.New(chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		return plugin.CallModel(ctx, ref, pluginmcp.NewCommandID(), request)
	}))
	if err != nil {
		return "", err
	}
	text, err := model.Output(ctx, &chat.Request{Messages: []chat.Message{
		chat.NewSystemMessage(titlePrompt),
		chat.NewUserMessage(chat.NewTextPart(opening)),
	}, Options: chat.Options{MaxOutputTokens: new(plugin.SessionTitleModelTokens)}}, chatclient.Text())
	if ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	if title := sanitizeTitle(text); err == nil && title != "" {
		return title, nil
	}
	return fallback, nil
}

func sanitizeTitle(s string) string {
	s = strings.TrimSpace(s)
	if before, _, found := strings.Cut(s, "\n"); found {
		s = strings.TrimSpace(before)
	}
	s = strings.Trim(s, "\"'`")
	s = strings.TrimRight(s, ".。!?！？")
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > titleMaxRunes {
		s = strings.TrimSpace(string(r[:titleMaxRunes]))
	}
	return s
}
