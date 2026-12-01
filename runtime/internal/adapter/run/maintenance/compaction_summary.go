package maintenance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/scope/core/chat"
)

const (
	maxModelInputBytes                   = 512 * 1024
	compactionTranscriptChunkBytes       = 384 * 1024
	compactionSummaryOutputTokens  int64 = 4096
	compactionModelPrefix                = "[Earlier conversation summary]\n"
)

func (c *Compactor) summarize(ctx context.Context, msgs []chat.Message) (string, error) {
	instructions, err := c.instructions(ctx)
	if err != nil {
		return "", err
	}
	transcript := modeladapter.RenderCompactionTranscript(msgs)
	for {
		chunks := compactionChunks(transcript, compactionTranscriptChunkBytes)
		if len(chunks) == 0 {
			return "", errors.New("maintenance: cannot summarize an empty transcript")
		}
		var summaries strings.Builder
		for index, chunk := range chunks {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			input := chunk
			if len(chunks) > 1 {
				input = fmt.Sprintf("[Consecutive transcript portion %d of %d; a message may continue across portions. Preserve exact facts from this portion for the combined summary.]\n", index+1, len(chunks)) + chunk
			}
			text, err := c.client.Complete(ctx, modeladapter.AuxiliaryPrompt{
				Operation:    modeladapter.AuxiliaryCompaction,
				SystemPrompt: instructions, UserPrompt: input,
				Budget: modeladapter.AuxiliaryBudget{MaxInputBytes: maxModelInputBytes, MaxOutputTokens: compactionSummaryOutputTokens},
			})
			if err != nil {
				return "", err
			}
			if len(chunks) == 1 {
				return strings.TrimSpace(text), nil
			}
			fmt.Fprintf(&summaries, "[Summary of consecutive portion %d of %d]\n%s\n", index+1, len(chunks), strings.TrimSpace(text))
		}
		if summaries.Len() >= len(transcript) {
			return "", errors.New("maintenance: partial summaries did not reduce the transcript")
		}
		transcript = summaries.String()
	}
}

func compactionChunks(text string, limit int) []string {
	var chunks []string
	for len(text) > limit {
		end := limit
		if newline := strings.LastIndexByte(text[limit/2:limit], '\n'); newline >= 0 {
			end = limit/2 + newline + 1
		}
		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}
		chunks = append(chunks, text[:end])
		text = text[end:]
	}
	if text != "" {
		chunks = append(chunks, text)
	}
	return chunks
}
