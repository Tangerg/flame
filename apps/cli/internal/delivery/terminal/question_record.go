package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// newQuestionRecord sets what the user answered below each question, behind the
// mark of a prompt.
func newQuestionRecord(theme kit.Theme, record conversation.QuestionRecord) *noteBlock {
	note := &noteBlock{label: record.Heading()}
	mark := text.Of(theme.Glyphs.Marker+" ", theme.Accent)
	beside := func(words string, style grid.Style) {
		paragraph := kit.NewParagraph(words, style)
		paragraph.Indent = mark.Width()
		note.Stack = append(note.Stack, paragraph)
	}
	if asker := record.Asker; asker != nil && asker.Message != "" {
		beside(asker.Message, theme.Muted)
	}
	for i, field := range record.Fields {
		if len(note.Stack) > 0 {
			note.Stack = append(note.Stack, kit.Gap(1))
		}
		beside(field.Prompt, theme.Muted)
		if record.Decision != protocol.DecisionAnswer {
			continue
		}
		if answer := format.Answer(record.Values[i]); answer != "" {
			note.Stack = append(note.Stack, reading.NewMarked(mark, answer, theme.Text))
		} else {
			beside("Skipped", theme.Subtle)
		}
	}
	if verdict := record.Verdict(); record.Decision == "" {
		beside(verdict, theme.Subtle)
	} else if verdict != "" {
		note.Stack = append(note.Stack, reading.NewMarked(mark, verdict, theme.Text))
	}
	return note
}
