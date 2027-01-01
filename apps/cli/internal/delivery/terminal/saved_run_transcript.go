package terminal

import (
	"cmp"
	"context"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func (a *app) showSavedRunTranscript(run protocol.Run) {
	presentation := a.transcript.blockPresentation.passive()
	width := a.transcript.readerWidth()
	a.reader.show(&readerQuery{
		subject: "the saved run",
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
func savedRunDocument(run protocol.Run, blocks []conversation.Block, presentation blockPresentation, width int) (readerDocument, error) {
	facts := func(last string) string {
		state := cmp.Or(conversation.Ending(conversation.OutcomeOf(run).Kind), string(run.Status))
		return strings.Join(nonEmptyStrings([]string{state, run.Model.Model, last}), format.Separator)
	}
	history := transcriptHistory{run.ID: &run}
	document := readerDocument{
		Title:  cmp.Or(history.task(run.ID), "Saved run"),
		Detail: facts(compactRelativeAge(run.CreatedAt)),
		prose:  true, alternate: "details",
	}
	details := readerDocument{Title: document.Title, Detail: facts(run.ID), alternate: "conversation"}
	var previous *transcriptEntry
	for _, block := range conversation.Readable(blocks) {
		presentation.prompter = history.prompter(block.RunID)
		rendered, err := presentation.present(block)
		if err != nil {
			return readerDocument{}, err
		}
		for _, content := range rendered {
			details.Sections = append(details.Sections, savedRunDetails(content, width)...)
			entry := &transcriptEntry{content: content, origin: entryOrigin{run: block.RunID}}
			if previous != nil {
				entry.lead = leadAfter(previous, entry)
			}
			document.body = append(document.body, snapshotTranscriptEntry(entry))
			previous = entry
		}
	}
	if outcome := newOutcomeBlock(presentation, &run); outcome != nil {
		details.Sections = append(details.Sections, savedRunDetails(outcome, width)...)
		document.body = append(document.body, &transcriptEntry{content: outcome, lead: entryLead{gap: min(1, len(document.body))}})
	}
	document.details = &details
	return document, nil
}

// passive presents blocks outside the conversation. Nothing unfolds there, so
// a row must not look as if it did.
func (p blockPresentation) passive() blockPresentation {
	p.still, p.Theme.Glyphs.Collapsed = true, p.Theme.Glyphs.Bullet
	p.image = func(image conversation.InlineImage) grid.Drawable {
		return newNoteBlock(p.Theme, "image", inlineImageLabel(image), p.Theme.Text)
	}
	return p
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
