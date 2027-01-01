package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

const minimumMarkdownFenceLength = 3

func renderToolMarkdown(b *strings.Builder, item protocol.ArchiveItem, blobs map[string][]byte) error {
	if item.Body.Tool == nil || item.Invocation == nil {
		return errors.New("tool invocation is absent")
	}
	record := item.Invocation
	invocation := *record
	invocation.Output, invocation.Offload = nil, nil
	item.Invocation = &invocation
	call, err := json.Marshal(item, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("encode call record: %w", err)
	}
	b.WriteString("## Tool call\n\n### Call record\n\n")
	writeMarkdownCode(b, fenceJSON, string(call))
	writeEvidence := func(header, sha string) error {
		data, ok := blobs[sha]
		if !ok || protocol.ContentDigest(data) != sha {
			return errors.New("missing or invalid tool evidence")
		}
		b.WriteString(header)
		writeMarkdownCode(b, fenceText, string(data))
		return nil
	}
	if record.Offload != nil && !record.Offload.ModelOnly {
		return writeEvidence("### Result (text)\n\n", record.Offload.SHA256)
	}
	if err := renderRecordedResult(b, record.Output); err != nil {
		return err
	}
	if record.Offload != nil {
		return writeEvidence("### Model-visible text evidence\n\n", record.Offload.SHA256)
	}
	return nil
}

func renderRecordedResult(b *strings.Builder, result jsontext.Value) error {
	if len(result) == 0 {
		b.WriteString("### Result\n\nNo result was recorded.\n\n")
		return nil
	}
	var output toolcontract.Output
	if err := json.Unmarshal(result, &output); err != nil {
		return fmt.Errorf("decode tool result: %w", err)
	}
	encoded := jsontext.Value(output.Details)
	if len(encoded) == 0 {
		if len(output.Content) == 0 {
			b.WriteString("### Result\n\nThe Tool returned no content.\n\n")
			return nil
		}
		if text, ok := output.Text(); ok {
			b.WriteString("### Result (text)\n\n")
			writeMarkdownCode(b, fenceText, text)
			return nil
		}
		encoded = result.Clone()
	}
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
