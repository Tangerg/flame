package main

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/plugins/memory/internal/agentmemory"
	"github.com/Tangerg/flame/plugins/memory/internal/coordination"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
)

// sectionTokens bounds the memories of one kind that enter a Run unasked.
const sectionTokens = 4096

const (
	pinnedHeading   = "## Pinned memories"
	recalledHeading = "Saved memories that may be relevant to this message. They can be out of date; the conversation and workspace take precedence."
)

type recaller struct {
	read  *coordination.ReadModel
	roots coordination.RootResolver
}

func (r recaller) contribute(ctx context.Context, request pluginsdk.RunContextRequest) (pluginsdk.RunContext, error) {
	project, err := coordination.ProjectTarget(r.roots, coordination.Location{CWD: request.Workspace, Project: request.Project})
	if err != nil {
		return pluginsdk.RunContext{}, pluginsdk.Refuse(err, classify)
	}
	pinned, recalled, err := r.read.ContextItems(ctx, project, strings.TrimSpace(request.Message))
	if err != nil {
		return pluginsdk.RunContext{}, err
	}
	return pluginsdk.RunContext{Standing: contextSection(pinnedHeading, pinned), Relevant: contextSection(recalledHeading, recalled)}, nil
}

func contextSection(heading string, items []agentmemory.Item) string {
	var listed strings.Builder
	used := 0
	for _, item := range items {
		content := strings.TrimSpace(item.Content())
		if used += estimatePromptTokens(content); used > sectionTokens {
			break
		}
		listed.WriteString("\n- " + strings.ReplaceAll(content, "\n", "\n  "))
	}
	if listed.Len() == 0 {
		return ""
	}
	return heading + "\n" + listed.String()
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
