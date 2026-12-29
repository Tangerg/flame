package main

import (
	"errors"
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
			if item.Body.Plan == nil {
				return "", fmt.Errorf("trajectory: missing plan of review %q", item.ID)
			}
			renderPlanReviewMarkdown(&b, *item.Body.Plan, item.Body.Resolution)
		case protocol.ItemQuestion:
			renderQuestionMarkdown(&b, item.Body)
		case protocol.ItemCompaction:
			if item.Compaction == nil {
				return "", fmt.Errorf("trajectory: missing context boundary for item %q", item.ID)
			}
			fmt.Fprintf(&b, "## Context compacted\n\n- original messages covered: %d\n\n%s\n\n", item.Compaction.CoveredMessages, item.Body.Summary)
		}
	}
	if len(results) != 0 {
		return "", errors.New("trajectory: unmatched tool record")
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

func renderPlanReviewMarkdown(b *strings.Builder, plan protocol.Plan, resolution *protocol.Resolution) {
	b.WriteString("## Plan review\n\n")
	for _, step := range plan.Steps {
		mark := " "
		if step.Status == protocol.PlanStatusCompleted {
			mark = "x"
		}
		fmt.Fprintf(b, "- [%s] %s\n", mark, listed(step.Description, "  "))
	}
	verdict := "Not reviewed"
	if resolution != nil {
		switch resolution.Decision {
		case protocol.DecisionApprovePlan:
			verdict = "Approved"
		case protocol.DecisionRequestChanges:
			verdict = "Changes requested"
		case protocol.DecisionRejectPlan:
			verdict = "Rejected"
		}
		if resolution.Reason != "" {
			verdict += ": " + resolution.Reason
		}
	}
	fmt.Fprintf(b, "\n%s\n\n", verdict)
}

func renderQuestionMarkdown(b *strings.Builder, body protocol.ItemBody) {
	b.WriteString("## Question\n\n")
	for index, field := range body.Fields {
		fmt.Fprintf(b, "- %s\n", listed(field.Prompt, "  "))
		var words []string
		if resolution := body.Resolution; resolution != nil && index < len(resolution.Values) {
			words = resolution.Values[index].Words()
		}
		if len(words) == 0 {
			words = []string{"_No answer_"}
		}
		for _, word := range words {
			fmt.Fprintf(b, "  - %s\n", listed(word, "    "))
		}
	}
	b.WriteString("\n")
}

// listed keeps every line of text inside its list entry.
func listed(text, indent string) string { return strings.ReplaceAll(text, "\n", "\n"+indent) }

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
			parts = append(parts, "[source unavailable]")
		}
	}
	return strings.Join(parts, "\n")
}
