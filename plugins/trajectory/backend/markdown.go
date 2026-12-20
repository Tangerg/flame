package main

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func renderSessionMarkdown(session protocol.ArtifactSession, items []protocol.ArtifactItem, toolResults []protocol.ArtifactToolResult) (string, error) {
	offloads, err := offloadsByItem(items, toolResults)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	title := session.Title
	if title == "" {
		title = session.ID
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if session.Workspace.Path != "" {
		fmt.Fprintf(&b, "- workspace: `%s`\n", session.Workspace.Path)
	}
	if session.Model != "" {
		fmt.Fprintf(&b, "- model: `%s`\n", session.Model)
	}
	b.WriteString("\n")
	if err := renderSessionItems(&b, items, offloads); err != nil {
		return "", err
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

func renderSessionItems(b *strings.Builder, items []protocol.ArtifactItem, offloads map[string]*protocol.ArtifactToolResult) error {
	for _, item := range items {
		switch item.Type {
		case protocol.ItemTypeUserMessage:
			parts := make([]protocol.ContentBlock, len(item.Input))
			for i, block := range item.Input {
				parts[i].ArtifactInput = block
			}
			fmt.Fprintf(b, "## User\n\n%s\n\n", contentText(parts))
		case protocol.ItemTypeAgentMessage:
			fmt.Fprintf(b, "## Assistant\n\n%s\n\n", contentText(item.Content))
		case protocol.ItemTypeToolCall:
			if err := renderToolMarkdown(b, item, offloads[item.ID]); err != nil {
				return fmt.Errorf("trajectory: render tool item %q: %w", item.ID, err)
			}
		case protocol.ItemTypeQuestion:
			if item.Question != nil && item.Question.Review != nil {
				review := item.Question.Review
				fmt.Fprintf(b, "## Plan review\n\n%s\n\n", review.Prompt)
				for _, step := range review.Steps {
					fmt.Fprintf(b, "- %s\n", step.Description)
				}
				b.WriteString("\n")
			} else if item.Question != nil {
				b.WriteString("## Question\n\n")
				for _, field := range item.Question.Fields {
					fmt.Fprintf(b, "- %s\n", field.Prompt)
				}
				b.WriteString("\n")
			}
		case protocol.ItemTypeCompaction:
			fmt.Fprintf(
				b,
				"## Context compacted\n\n- dropped messages: %d\n\n%s\n\n",
				item.DroppedMessages,
				item.Summary,
			)
		}
	}
	return nil
}

func contentText(blocks []protocol.ContentBlock) string {
	var parts []string
	for _, block := range blocks {
		switch block.Type {
		case protocol.ContentBlockText:
			parts = append(parts, block.Text)
			for _, citation := range block.Citations {
				source := citation.Source.Value
				if citation.Title != "" {
					source = citation.Title + " · " + source
				}
				parts = append(parts, source)
				if citation.Quote != "" {
					parts = append(parts, "> "+strings.ReplaceAll(citation.Quote, "\n", "\n> "))
				}
			}
		case protocol.ContentBlockImage:
			parts = append(parts, "[image]")
		case protocol.ContentBlockAttachment:
			parts = append(parts, "[attachment] "+block.Name)
		case protocol.ContentBlockReference:
			parts = append(parts, block.Label+" · "+block.Text)
		}
	}
	return strings.Join(parts, "\n")
}
