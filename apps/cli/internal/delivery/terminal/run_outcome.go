package terminal

import (
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// outcomeBlock links an unanswered turn to its Run for the reader.
type outcomeBlock struct {
	kit.Stack
	run *protocol.Run
}

func newOutcomeBlock(presentation blockPresentation, run *protocol.Run) *outcomeBlock {
	summary := outcomeSummary(conversation.OutcomeOf(*run))
	if summary == "" {
		return nil
	}
	theme := presentation.Theme
	mark, style := text.Of("! ", theme.Warning), theme.Text
	switch kind := run.Outcome.Kind; kind {
	case runoutcome.Failed, runoutcome.Lost:
		mark = text.Of("! ", outcomeStyle(theme, kind))
	case runoutcome.Canceled, runoutcome.TimedOut:
		mark, style = text.Of(theme.Glyphs.Free+" ", outcomeStyle(theme, kind)), theme.Muted
	}
	return &outcomeBlock{Stack: kit.Stack{reading.NewMarked(mark, summary, style)}, run: run}
}

func (b *outcomeBlock) readerDocument() readerDocument {
	outcome := conversation.OutcomeOf(*b.run)
	document := readerDocument{Title: "Run " + conversation.Ending(outcome.Kind), Detail: b.run.Model.Model}
	document.Sections = append(document.Sections, toolSection{Style: toolSectionParagraph, Text: text.JoinRows(b.Rows(readingColumns))})
	if diagnostic := outcome.Diagnostic(); diagnostic != "" {
		document.Sections = append(document.Sections, toolSection{Title: "Diagnostic", Style: toolSectionCode, Text: diagnostic})
	}
	document.Sections = append(document.Sections, toolSection{Title: "Run", Style: toolSectionCode, Text: b.run.ID})
	return document
}

// outcomeSummary says what ended a turn and what to do about it. The words of
// the provider and the Runtime stay in Outcome.Diagnostic.
func outcomeSummary(outcome conversation.Outcome) string {
	switch outcome.Kind {
	case "", runoutcome.Completed:
		return ""
	case runoutcome.Canceled, runoutcome.TimedOut:
		return sentence(conversation.Ending(outcome.Kind))
	case runoutcome.Lost:
		return "This run was lost: " + outcome.Explanation() + "."
	default:
		return failureSummary(outcome)
	}
}

func failureSummary(outcome conversation.Outcome) string {
	problem := outcome.Problem
	if problem == nil || problem.Code == protocol.ProblemInternalError {
		return "Failed: " + outcome.Explanation()
	}
	summary := sentence(outcome.Explanation()) + "."
	if remedy := remedies[problem.Code]; remedy != "" && problem.RetryAfterMS == 0 {
		summary += " " + remedy
	}
	return summary
}

var remedies = map[string]string{
	protocol.ProblemRateLimited:         "Wait before you try again.",
	protocol.ProblemInvalidCredentials:  "Set a new one with /providers.",
	protocol.ProblemInsufficientBalance: "Add credit, then send this again.",
	protocol.ProblemTimeout:             "Check your connection and try again.",
	protocol.ProblemModelUnavailable:    "Choose another one with /model.",
	protocol.ProblemProviderUnavailable: "Try again in a moment.",
	protocol.ProblemProviderRejected:    "Check your account balance and the model's settings.",
	protocol.ProblemIncompleteOutput:    "Try asking for a shorter reply.",
	protocol.ProblemAgentStuck:          "Try rephrasing or narrowing the task.",
}

func sentence(clause string) string {
	first, size := utf8.DecodeRuneInString(clause)
	return string(unicode.ToUpper(first)) + clause[size:]
}
