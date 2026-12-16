package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

const minimumMarkdownFenceLength = 3

func offloadsByItem(items []protocol.ArtifactItem, results []protocol.ArtifactToolResult) (map[string]*protocol.ArtifactToolResult, error) {
	if len(results) == 0 {
		return nil, nil
	}
	byItem := make(map[string]*protocol.ArtifactToolResult)
	for _, item := range items {
		if item.Type == protocol.ItemTypeToolCall {
			byItem[item.ID] = nil
		}
	}
	for i := range results {
		result := &results[i]
		prior, found := byItem[result.ItemID]
		if !found {
			return nil, fmt.Errorf("trajectory: tool result %q has no matching tool item", result.ID)
		}
		if prior != nil {
			return nil, fmt.Errorf("trajectory: tool item %q has duplicate tool results", result.ItemID)
		}
		byItem[result.ItemID] = result
	}
	return byItem, nil
}

func renderToolMarkdown(b *strings.Builder, item protocol.ArtifactItem, offload *protocol.ArtifactToolResult) error {
	if item.Tool == nil {
		return errors.New("tool invocation is absent")
	}
	invocation := *item.Tool
	result := invocation.Result
	invocation.Result = nil
	item.Tool = &invocation
	record, err := json.Marshal(item, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("encode call record: %w", err)
	}
	b.WriteString("## Tool call\n\n### Call record\n\n")
	writeMarkdownCode(b, fenceJSON, string(record))
	if offload != nil && !offload.ModelOnly {
		b.WriteString("### Result (text)\n\n")
		writeMarkdownCode(b, fenceText, offload.Body)
		return nil
	}
	if err := renderRecordedResult(b, result); err != nil {
		return err
	}
	if offload != nil {
		b.WriteString("### Model-visible text evidence\n\n")
		writeMarkdownCode(b, fenceText, offload.Body)
	}
	return nil
}

func renderRecordedResult(b *strings.Builder, result jsontext.Value) error {
	if len(result) == 0 {
		b.WriteString("### Result\n\nNo result was recorded.\n\n")
		return nil
	}
	if result.Kind() == '"' {
		var text string
		if err := json.Unmarshal(result, &text); err != nil {
			return fmt.Errorf("decode text result: %w", err)
		}
		b.WriteString("### Result (text)\n\n")
		writeMarkdownCode(b, fenceText, text)
		return nil
	}
	encoded := result.Clone()
	if err := encoded.Format(jsontext.ReorderRawObjects(true), jsontext.WithIndent("  ")); err != nil {
		return fmt.Errorf("encode result: %w", err)
	}
	b.WriteString("### Result (JSON)\n\n")
	writeMarkdownCode(b, fenceJSON, string(encoded))
	return nil
}

// A delimiter longer than any fence in the captured text keeps tool values
// literal.
const (
	fenceJSON = "json"
	fenceText = "text"
)

func writeMarkdownCode(b *strings.Builder, language, text string) {
	longest, consecutive := minimumMarkdownFenceLength-1, 0
	for index := range len(text) {
		if text[index] == '`' {
			consecutive++
			longest = max(longest, consecutive)
		} else {
			consecutive = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	fmt.Fprintf(b, "%s%s\n%s", fence, language, text)
	if !strings.HasSuffix(text, "\n") {
		b.WriteByte('\n')
	}
	fmt.Fprintf(b, "%s\n\n", fence)
}
