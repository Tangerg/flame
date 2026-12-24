package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// newQuestionRecord sets what the user answered below each question, behind the
// mark of a prompt.
func newQuestionRecord(theme kit.Theme, record conversation.QuestionRecord) *noteBlock {
	note := &noteBlock{label: "Question"}
	if record.Kind == protocol.RequestPlanReview {
		note.label = "Plan review"
	}
	mark := text.Of(theme.Glyphs.Marker+" ", theme.Accent)
	beside := func(words string, style grid.Style) {
		paragraph := kit.NewParagraph(words, style)
		paragraph.Indent = mark.Width()
		note.Stack = append(note.Stack, paragraph)
	}
	for i, answer := range record.Answers {
		if i > 0 {
			note.Stack = append(note.Stack, kit.Gap(1))
		}
		beside(answer.Question, theme.Muted)
		if answer.Answer != "" {
			note.Stack = append(note.Stack, newMarkedText(mark, answer.Answer, theme.Text))
		} else if record.Decision == protocol.DecisionAnswer {
			beside("Skipped", theme.Subtle)
		}
	}
	if verdict := record.Verdict(); record.Decision == "" {
		beside(verdict, theme.Subtle)
	} else if verdict != "" {
		note.Stack = append(note.Stack, newMarkedText(mark, verdict, theme.Text))
	}
	return note
}
