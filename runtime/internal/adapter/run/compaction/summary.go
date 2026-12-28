package compaction

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/scope/core/chat"
)

const (
	summaryOutputTokens int64 = 4096
	summaryPrefix             = "[Earlier conversation summary]\n"
)

func (c *Compactor) summarize(ctx context.Context, msgs []chat.Message) (string, error) {
	instructions, err := c.instructions(ctx)
	if err != nil {
		return "", err
	}
	transcript := modeladapter.RenderCompactionTranscript(msgs)
	if transcript == "" {
		return "", errors.New("compaction: cannot summarize an empty transcript")
	}
	for {
		var summaries strings.Builder
		parts := []string{transcript}
		for index := 0; index < len(parts); {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			part := parts[index]
			input := part
			if len(parts) > 1 {
				input = fmt.Sprintf("[Transcript portion %d. A message may continue across portions. Preserve exact facts for the combined summary.]\n", index+1) + part
			}
			text, err := c.writer.Write(ctx, modeladapter.UtilityPrompt{
				Task: modeladapter.CompactionTask, Instructions: instructions,
				Input: input, MaxOutputTokens: summaryOutputTokens,
			})
			// Only admission knows the capacity after routing, input transforms
			// and output reservation. Never replay a dispatched model call.
			if errors.Is(err, modelref.ErrInputTooLarge) {
				if left, right := splitTranscript(part); right != "" {
					parts = slices.Replace(parts, index, index+1, left, right)
					continue
				}
			}
			if err != nil {
				return "", err
			}
			if len(parts) == 1 {
				return strings.TrimSpace(text), nil
			}
			fmt.Fprintf(&summaries, "[Summary of consecutive portion %d]\n%s\n", index+1, strings.TrimSpace(text))
			index++
		}
		if summaries.Len() >= len(transcript) {
			return "", errors.New("compaction: partial summaries did not reduce the transcript")
		}
		transcript = summaries.String()
	}
}

func splitTranscript(text string) (string, string) {
	at := len(text) / 2
	if newline := strings.LastIndexByte(text[at/2:at], '\n'); newline >= 0 {
		at = at/2 + newline + 1
	} else {
		for at > 0 && !utf8.RuneStart(text[at]) {
			at--
		}
		if at == 0 {
			_, at = utf8.DecodeRuneInString(text)
		}
	}
	return text[:at], text[at:]
}
