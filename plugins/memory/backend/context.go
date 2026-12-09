package main

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	rpc "github.com/Tangerg/flame/plugins/memory/internal/contract"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const contextTokenBudget = 4096

func (m memoryServer) context(ctx context.Context, _ *sdk.ServerSession, command pluginmcp.Command[rpc.ContextInput]) (rpc.ContextResult, error) {
	input := command.Input
	var resolve func(context.Context) (coordination.Embedder, error)
	if input.EmbeddingSpace != "" {
		grant, err := pluginmcp.CallbackFromContext(ctx)
		if err != nil {
			return rpc.ContextResult{}, err
		}
		resolve = func(context.Context) (coordination.Embedder, error) {
			return remoteModels{grant: grant, space: input.EmbeddingSpace}, nil
		}
	}
	read, err := coordination.NewReadModel(m.store, resolve)
	if err != nil {
		return rpc.ContextResult{}, err
	}
	pinned, recalled, err := read.ContextItems(ctx, input.Project, strings.TrimSpace(input.Query))
	if err != nil {
		return rpc.ContextResult{}, err
	}
	return rpc.ContextResult{
		Pinned: contextSection(pinned, "## Pinned memories\n\n"),
		Recalled: contextSection(recalled,
			"Saved memories that may be relevant to this message. They can be out of date; the conversation and workspace take precedence.\n\n"),
	}, nil
}

func contextSection(items []agentmemory.Item, heading string) *rpc.ContextSection {
	var section rpc.ContextSection
	var text strings.Builder
	used := 0
	for _, item := range items {
		content := strings.TrimSpace(item.Content())
		cost := estimatePromptTokens(content)
		if used+cost > contextTokenBudget {
			break
		}
		if text.Len() == 0 {
			text.WriteString(heading)
		} else {
			text.WriteByte('\n')
		}
		text.WriteString("- " + strings.ReplaceAll(content, "\n", "\n  "))
		section.Items = append(section.Items, item.ID())
		used += cost
	}
	if len(section.Items) == 0 {
		return nil
	}
	section.Text = text.String()
	return &section
}

func estimatePromptTokens(text string) int {
	ascii := 0
	tokens := 0
	for _, r := range text {
		if r < utf8.RuneSelf {
			ascii++
		} else {
			tokens++
		}
	}
	return tokens + (ascii+3)/4
}
