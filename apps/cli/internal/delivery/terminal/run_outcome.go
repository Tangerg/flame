package terminal

import (
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// outcomeBlock ends a turn that stopped without its answer. The status row
// describes only the latest Run, so the conversation has to keep this itself.
type outcomeBlock struct {
	kit.Stack
	mark  text.Line
	run   conversation.Run
	lines []string
}

func newOutcomeBlock(presentation blockPresentation, run conversation.Run, sealed bool) *outcomeBlock {
	theme := presentation.Theme
	block := &outcomeBlock{run: run, mark: text.Of("! ", theme.Warning)}
	style := theme.Text
	switch run.Outcome.Kind {
	case runoutcome.Failed, runoutcome.Lost:
		block.mark = text.Of("! ", theme.Danger)
	case runoutcome.Canceled, runoutcome.TimedOut:
		block.mark = text.Of(presentation.Glyphs.Free+" ", theme.Warning)
		style = theme.Muted
	}
	add := func(line string, style grid.Style) {
		if line == "" {
			return
		}
		paragraph := kit.NewParagraph(line, style)
		paragraph.Indent = block.mark.Width()
		block.Stack, block.lines = append(block.Stack, paragraph), append(block.lines, line)
	}
	add(outcomeSummary(run.Outcome), style)
	if sealed {
		add("This session can't take new messages. Use /new to continue in another one.", theme.Muted)
	}
	if len(block.lines) == 0 {
		return nil
	}
	return block
}

func (b *outcomeBlock) Draw(view grid.View) {
	b.mark.Draw(view, 0, 0)
	b.Stack.Draw(view)
}

func (b *outcomeBlock) readerDocument() readerDocument {
	outcome := b.run.Outcome
	document := readerDocument{Title: "Run " + string(outcome.Kind), Detail: b.run.Model}
	document.Sections = append(document.Sections, toolSection{Style: toolSectionParagraph, Text: strings.Join(b.lines, "\n")})
	if detail := outcome.Explanation(); detail != "" {
		document.Sections = append(document.Sections, toolSection{Title: "Diagnostic", Style: toolSectionCode, Text: detail})
	}
	document.Sections = append(document.Sections, toolSection{Title: "Run", Style: toolSectionCode, Text: b.run.ID})
	return document
}

// outcomeSummary says what ended a turn and what to do about it. The words of
// the provider and the Runtime stay in Outcome.Explanation.
func outcomeSummary(outcome conversation.Outcome) string {
	var summary string
	switch outcome.Kind {
	case runoutcome.Canceled:
		summary = "Canceled"
	case runoutcome.TimedOut:
		summary = "Timed out"
	case runoutcome.Lost:
		summary = "Lost: " + outcome.Cause()
	case runoutcome.Failed:
		summary = failureSummary(outcome)
	}
	for _, effect := range outcome.Unresolved {
		// A model call changes nothing outside the session.
		if effect.Subject == nil || effect.Subject.Type != "Invocation" {
			return strings.TrimSpace(summary + " An action is unconfirmed. Check it before you send this again.")
		}
	}
	return summary
}

func failureSummary(outcome conversation.Outcome) string {
	problem := outcome.Problem
	if problem == nil {
		return "Failed: " + outcome.Cause()
	}
	switch problem.Code {
	case protocol.ProblemRateLimited:
		if problem.RetryAfterMS > 0 {
			return "Too many requests. Try again in " + (time.Duration(problem.RetryAfterMS) * time.Millisecond).Round(time.Second).String() + "."
		}
		return "Too many requests. Wait before you try again."
	case protocol.ProblemInvalidCredentials:
		return "The API key was rejected. Set a new one with /provider-config."
	case protocol.ProblemTimeout:
		return "The request to the model service timed out. Check your connection and try again."
	case protocol.ProblemProviderUnavailable:
		return "The model service is temporarily unavailable."
	case protocol.ProblemProviderRejected:
		return "The model service did not accept this request. Check your account balance and the model's settings."
	case protocol.ProblemIncompleteOutput:
		return "The model returned an empty or incomplete answer. Try asking for a shorter reply."
	case protocol.ProblemModelCallLimit:
		return "This run reached its model call limit."
	case protocol.ProblemAgentStuck:
		return "The agent stopped making progress. Try rephrasing or narrowing the task."
	case protocol.ProblemInternalError:
		return "The Runtime hit an internal error."
	default:
		return "Failed: " + outcome.Cause()
	}
}
