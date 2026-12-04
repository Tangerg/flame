package terminal

import (
	"context"
	"github.com/Tangerg/oolong/ui/core/grid"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/kit"
)

func (a *app) showSavedRunTranscript(run conversation.Run) {
	presentation := a.transcript.blockPresentation()
	width := a.transcript.readerWidth()
	a.reader.show(&readerQuery{
		status: "loading saved run transcript",
		read: func(ctx context.Context) (readerDocument, error) {
			blocks, err := a.runtime.ReadRunTranscript(ctx, run.ID)
			if err != nil {
				return readerDocument{}, err
			}
			return savedRunDocument(run, blocks, presentation, width)
		},
	})
}

func savedRunDocument(run conversation.Run, blocks []conversation.Block, presentation blockPresentation, width int) (readerDocument, error) {
	document := readerDocument{Title: "Run " + shortIdentity(run.ID)}
	history := newTranscriptHistory()
	history.Observe(run)
	theme := presentation.Theme
	presentation.Image = func(image conversation.InlineImage) grid.Drawable {
		return &kit.Entry{Theme: theme, Body: kit.NewParagraph(inlineImageLabel(image), theme.Text)}
	}
	for _, block := range blocks {
		presentation.Speaker = history.Speaker(block)
		rendered, err := presentation.present(block)
		if err != nil {
			return readerDocument{}, err
		}
		for _, entry := range rendered {
			target, ok := readerTargetForBlock(entry, width)
			if !ok {
				continue
			}
			if target.document.Detail != "" {
				document.Sections = append(document.Sections, toolSection{
					Title: target.document.Title, Style: toolSectionParagraph, Text: target.document.Detail,
				})
			}
			document.Sections = append(document.Sections, target.document.Sections...)
		}
	}
	return document, nil
}
