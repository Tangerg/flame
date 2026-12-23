package terminal

import (
	"cmp"
	"context"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func (a *app) showSavedRunTranscript(run conversation.Run) {
	presentation := a.transcript.blockPresentation()
	width := a.transcript.readerWidth()
	a.reader.show(&readerQuery{
		status: "loading saved run transcript",
		read: func(ctx context.Context) (readerDocument, error) {
			blocks, err := a.runtime.ReadRunTranscript(ctx, protocol.SessionKey{SessionID: run.SessionID, HistoryID: run.HistoryID}, run.ID)
			if err != nil {
				return readerDocument{}, err
			}
			return savedRunDocument(run, blocks, presentation, width)
		},
	})
}

// A saved Run opens the way the conversation showed it. Its arguments, times
// and complete results stay one key away.
func savedRunDocument(run conversation.Run, blocks []conversation.Block, presentation blockPresentation, width int) (readerDocument, error) {
	document := readerDocument{
		Title:  "Run " + shortIdentity(run.ID),
		Detail: joinStatusLabels(cmp.Or(string(run.Outcome.Kind), string(run.Status)), run.Model),
		prose:  true, alternate: "details",
	}
	details := readerDocument{Title: document.Title, Detail: document.Detail, alternate: "conversation"}
	history := newTranscriptHistory()
	history.Observe(run)
	theme := presentation.Theme
	// Nothing unfolds here, so a row must not look as if it did.
	presentation.Glyphs.Collapsed = presentation.Glyphs.Bullet
	presentation.Image = func(image conversation.InlineImage) grid.Drawable {
		return newNoteBlock(theme, "image", inlineImageLabel(image), theme.Text)
	}
	for _, block := range blocks {
		presentation.Speaker = history.Speaker(block)
		rendered, err := presentation.present(block)
		if err != nil {
			return readerDocument{}, err
		}
		for _, content := range rendered {
			details.Sections = append(details.Sections, savedRunDetails(content, width)...)
			entry := &transcriptEntry{content: content}
			if block.Kind == conversation.BlockUser {
				entry.setDisclosure(disclosureExpanded)
			}
			if last := len(document.entries) - 1; last >= 0 {
				entry.gap = entryGap(document.entries[last], entry)
			}
			document.entries = append(document.entries, entry)
		}
	}
	document.details = &details
	return document, nil
}

func savedRunDetails(content grid.Drawable, width int) []toolSection {
	target := readerTargetForBlock(content, width)
	if target == nil {
		return nil
	}
	part := target.readerDocument()
	var sections []toolSection
	if part.Detail != "" {
		sections = append(sections, toolSection{Title: part.Title, Style: toolSectionParagraph, Text: part.Detail})
	}
	for _, section := range part.Sections {
		section.Title = cmp.Or(section.Title, part.Title)
		sections = append(sections, section)
	}
	return sections
}
