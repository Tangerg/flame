package main

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func renderSessionMarkdown(archive protocol.Archive) (string, error) {
	session := archive.Session
	results := make(map[string]protocol.ArchiveResult, len(archive.ToolResults))
	for _, record := range archive.ToolResults {
		if _, ok := results[record.ItemID]; ok {
			return "", fmt.Errorf("trajectory: duplicate tool result for item %q", record.ItemID)
		}
		results[record.ItemID] = record
	}
	blobs := make(map[string][]byte, len(archive.Blobs))
	for _, blob := range archive.Blobs {
		blobs[blob.SHA256] = blob.Data
	}
	var b strings.Builder
	title := session.Title
	if title == "" {
		title = session.ID
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if session.WorkspaceLabel != "" {
		fmt.Fprintf(&b, "- workspace: `%s`\n", session.WorkspaceLabel)
	}
	if session.Model != nil {
		fmt.Fprintf(&b, "- model: `%s`\n", session.Model.Model)
	}
	b.WriteString("\n")
	for _, item := range archive.Items {
		switch item.Kind {
		case protocol.ItemUser:
			fmt.Fprintf(&b, "## User\n\n%s\n\n", contentText(item.Body.Blocks))
		case protocol.ItemAssistant:
			fmt.Fprintf(&b, "## Assistant\n\n%s\n\n", contentText(item.Body.Blocks))
		case protocol.ItemTool:
			result, ok := results[item.ID]
			if !ok {
				return "", fmt.Errorf("trajectory: missing tool record for item %q", item.ID)
			}
			if err := renderToolMarkdown(&b, item, result, blobs); err != nil {
				return "", fmt.Errorf("trajectory: render tool item %q: %w", item.ID, err)
			}
			delete(results, item.ID)
		case protocol.ItemPlanReview:
			fmt.Fprintf(&b, "## Plan review\n\n%s\n\n", item.Body.Prompt)
			if item.Proposal != nil {
				for _, step := range item.Proposal.Steps {
					fmt.Fprintf(&b, "- %s\n", step.Description)
				}
			}
			b.WriteString("\n")
		case protocol.ItemQuestion:
			b.WriteString("## Question\n\n")
			for _, field := range item.Fields {
				fmt.Fprintf(&b, "- %s\n", field.Prompt)
			}
			fmt.Fprintf(&b, "\n%s\n\n", contentText(item.Body.Result))
		case protocol.ItemNotice:
			fmt.Fprintf(&b, "## Notice\n\n%s\n\n", item.Body.Message)
		case protocol.ItemCompaction:
			fmt.Fprintf(&b, "## Context compacted\n\n- dropped messages: %d\n\n%s\n\n", item.DroppedMessages, item.Body.Summary)
		}
	}
	if len(results) != 0 {
		return "", fmt.Errorf("trajectory: unmatched tool record")
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

func contentText(blocks []protocol.Block) string {
	var parts []string
	for _, block := range blocks {
		switch block.Kind {
		case protocol.BlockText, protocol.BlockExcerpt:
			parts = append(parts, block.Text)
		case protocol.BlockImage:
			parts = append(parts, "[image] "+block.Label)
		case protocol.BlockAttachment:
			parts = append(parts, "[attachment] "+block.Label)
		case protocol.BlockLink:
			parts = append(parts, block.Label+" · "+block.URL)
		case protocol.BlockRestricted:
			parts = append(parts, "["+block.Reason+"]")
		}
	}
	return strings.Join(parts, "\n")
}
