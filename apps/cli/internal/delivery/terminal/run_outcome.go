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
	run conversation.Run
}

func newOutcomeBlock(presentation blockPresentation, run conversation.Run, sealed bool) *outcomeBlock {
	theme := presentation.theme
	mark, style := text.Of("! ", theme.Warning), theme.Text
	switch kind := run.Outcome.Kind; kind {
	case runoutcome.Failed, runoutcome.Lost:
		mark = text.Of("! ", outcomeStyle(theme, kind))
	case runoutcome.Canceled, runoutcome.TimedOut:
		mark, style = text.Of(theme.Glyphs.Free+" ", outcomeStyle(theme, kind)), theme.Muted
	}
	block := &outcomeBlock{run: run}
	if summary := outcomeSummary(run.Outcome); summary != "" {
		block.Stack = append(block.Stack, newMarkedText(mark, summary, style))
	}
	if sealed {
		const notice = "This session can't take new messages. Use /new to continue in another one."
		if len(block.Stack) == 0 {
			block.Stack = append(block.Stack, newMarkedText(mark, notice, theme.Text))
		} else {
			block.Stack = append(block.Stack, newMarkedText(text.Of("  ", grid.Style{}), notice, theme.Muted))
		}
	}
	if len(block.Stack) == 0 {
		return nil
	}
	return block
}

func (b *outcomeBlock) readerDocument() readerDocument {
	outcome := b.run.Outcome
	document := readerDocument{Title: "Run " + string(outcome.Kind), Detail: b.run.Model}
	document.Sections = append(document.Sections, toolSection{Style: toolSectionParagraph, Text: text.JoinRows(b.Rows(readingColumns))})
	if detail := outcome.Explanation(); detail != "" {
		document.Sections = append(document.Sections, toolSection{Title: "Diagnostic", Style: toolSectionCode, Text: detail})
	}
	document.Sections = append(document.Sections, toolSection{Title: "Run", Style: toolSectionCode, Text: b.run.ID})
	return document
}

// unanswered reports a turn that ended without its answer.
func unanswered(outcome conversation.Outcome) bool {
	return outcome.Kind != "" && outcome.Kind != runoutcome.Completed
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
		summary = "This run was lost: " + outcome.Cause() + "."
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
	case protocol.ProblemInsufficientBalance:
		return "The account has run out of credit. Add credit, then send this again."
	case protocol.ProblemTimeout:
		return "The request to the model service timed out. Check your connection and try again."
	case protocol.ProblemProviderUnavailable:
		return "The model service is temporarily unavailable. Try again in a moment."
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
