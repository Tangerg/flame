package terminal

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	reviewDetails    keymap.Action = "details"
	switchScope      keymap.Action = "switch-scope"
	restoreArguments keymap.Action = "restore-arguments"
)

func numberedLabel(index int, label string) string {
	if index >= 9 {
		return label
	}
	return fmt.Sprintf("%d. %s", index+1, label)
}

// approvalKey reads the keys that act on an approval before its form does. No
// letter is among them, because the request can come up under a message that is
// being typed.
func (p *interruptPrompts) approvalKey(key input.Key) bool {
	pane := &p.approvalPane
	if key.Transition != input.Press || pane.form == nil {
		return false
	}
	scroll := pane.view.Controller().Scroll()
	switch {
	case key.Is(input.PageUp, 0):
		scroll.Pages(-1)
		return true
	case key.Is(input.PageDown, 0):
		scroll.Pages(1)
		return true
	case key.Is(input.Home, input.Ctrl):
		scroll.ToTop()
		return true
	case key.Is(input.End, input.Ctrl):
		scroll.ToBottom()
		return true
	}
	if _, handled := runBound(p.keys, key, p.openReviewDetails); handled {
		return true
	}
	choice := pane.choice
	if p.leaveWords(choice.rows, key) {
		return true
	}
	if !choice.Element().Focused() {
		return false
	}
	if key.IsRune('r', input.Ctrl) && p.approvalOverride != nil {
		p.reviewArguments(nil)
		return true
	}
	if index, numbered := optionNumber(key); numbered {
		chooseNumber(choice, index)
		return true
	}
	if key.Mods == 0 && (key.Code == input.Left || key.Code == input.Right) {
		if choice.switchable() {
			step := 1
			if key.Code == input.Left {
				step = -1
			}
			choice.setScope(choice.scope + step)
		}
		return true
	}
	return false
}

// approvalHints names the keys that act on the verdict in force.
func (p *interruptPrompts) approvalHints() []control.Hint {
	var hints []control.Hint
	if choice := p.approvalPane.choice; choice.Element().Focused() {
		if choice.switchable() {
			hints = append(hints, control.Hint{Key: "left/right", Label: "scope", Action: switchScope})
		}
		if p.approvalOverride != nil {
			hints = append(hints, control.Hint{Key: "ctrl+r", Label: "restore original", Action: restoreArguments})
		}
	}
	if p.approvalPane.scrolls {
		hints = append(hints, control.ScrollHint)
	}
	return append(hints, p.detailsHint())
}

func (p *interruptPrompts) detailsHint() control.Hint {
	return control.Hint{Key: control.FirstKey(p.keys, reviewDetails), Label: "details", Action: reviewDetails}
}

// act does what a clicked key hint names.
func (p *interruptPrompts) act(action keymap.Action) {
	switch action {
	case reviewDetails:
		p.showReviewDetails()
	case switchScope:
		choice := p.approvalPane.choice
		choice.setScope((choice.scope + 1) % len(p.approval.Remember))
	case restoreArguments:
		p.reviewArguments(nil)
	case cancelRun:
		p.decline()
	}
}

// questionKey reads the keys that act on a question before its form does.
func (p *interruptPrompts) questionKey(question *questionForm, key input.Key) bool {
	if key.Transition != input.Press {
		return false
	}
	if p.leaveWords(question.choices, key) {
		return true
	}
	choosing := question.choosing()
	if _, handled := runBound(p.keys, key, func(action keymap.Action) bool {
		if choosing && action == base.Submit && question.lacksWords() {
			return p.focusWords(question.words)
		}
		return p.openReviewDetails(action)
	}); handled {
		return true
	}
	if !choosing {
		return false
	}
	if index, numbered := optionNumber(key); numbered {
		question.chooseNumber(index)
		return true
	}
	return false
}

func (p *interruptPrompts) questionHints(review *questionnaire, form *questionForm) []control.Hint {
	var hints []control.Hint
	if form.multiple != nil && form.choosing() {
		hints = append(hints, control.Hint{Key: "space", Label: "toggle"})
	}
	if asked, ok := review.request.(conversation.Question); ok && !review.asksConsent() {
		hints = append(hints, control.Hint{Key: control.FirstKey(p.shell.prompt.keys, cancelRun), Label: "decline", Action: cancelRun, Optional: asked.Asker == nil})
	}
	return append(append(hints, form.pane.Hints()...), p.detailsHint())
}

// optionNumber is the option a digit names, counting from zero. Naming one only
// changes the field. Submission still goes through the form.
func optionNumber(key input.Key) (int, bool) {
	typed := key.Typed()
	if len(typed) != 1 || typed[0] < '1' || typed[0] > '9' {
		return 0, false
	}
	return int(typed[0] - '1'), true
}

func chooseNumber(options control.Options, index int) {
	if index < options.Len() {
		options.Select(index)
		// The user may have scrolled the option already chosen out of sight.
		options.Scroll().Reveal(index, index)
	}
}

func (p *interruptPrompts) focusWords(words *base.Editor) bool {
	if err := words.Element().RequestFocusFirst(); err != nil {
		warnFailed(p.notices, "focus the answer", err)
		return false
	}
	return true
}

// write puts text typed or pasted at the choices into the words of the current
// one. Text that a request has no place for goes on in the draft: the request
// can come up while the user writes one message after another, and the Enter
// that ends a message must not decide it.
func (p *interruptPrompts) write(dialog *control.Sheet, choices *control.Choices, event input.Event) bool {
	key, typed := event.(input.Key)
	paste, pasted := event.(input.Paste)
	if !pasted && (!typed || !key.Down() || strings.TrimSpace(key.Typed()) == "") {
		return false
	}
	draft := p.shell.prompt
	switch {
	case choices != nil && choices.TakesWords():
		if !p.focusWords(choices.Words) {
			return false
		}
		if pasted {
			choices.Words.Insert(text.SingleLine(paste.Text))
			return true
		}
		return choices.Words.Bindings().Handle(key)
	case p.leaveReview != nil:
		return false
	}
	dialog.Pause()
	if err := p.shell.FocusPrompt(); err != nil {
		warnFailed(p.notices, "focus the prompt", err)
		return true
	}
	if pasted {
		draft.insertPaste(paste.Text)
		return true
	}
	return draft.composer.Controller().Bindings().Handle(key)
}

// leaveWords lets the arrows go on through the choices from the words of one.
func (p *interruptPrompts) leaveWords(choices *control.Choices, key input.Key) bool {
	step := 0
	switch {
	case choices == nil || choices.Words == nil || !choices.Words.Element().Focused():
		return false
	case key.Is(input.Up, 0):
		step = -1
	case key.Is(input.Down, 0):
		step = 1
	default:
		return false
	}
	if err := choices.Options.Element().RequestFocus(); err != nil {
		warnFailed(p.notices, "focus the choices", err)
		return true
	}
	choices.Move(step)
	return true
}

func (p *interruptPrompts) openReviewDetails(action keymap.Action) bool {
	if action != reviewDetails {
		return false
	}
	p.showReviewDetails()
	return true
}

func (p *interruptPrompts) showReviewDetails() {
	if p.approval != nil {
		summary := toolSection{Title: approvalRisk(p.approval.Risk), Style: toolSectionParagraph, Text: p.approvalSummary()}
		p.reader.open(&p.details, readerDocument{
			Title:      p.approvalPane.title,
			Detail:     "Pending · " + p.approvalPane.decision().String(),
			detailRows: 3,
			Sections:   append([]toolSection{summary}, p.approvalPane.preview.sections...),
		})
		return
	}
	if p.questionnaire == nil {
		return
	}
	review := p.questionnaire
	body := p.questionContent(review)
	if options := offeredOptions(p.Theme, review.options()); len(options) > 0 {
		body = append(append(body, kit.Gap(1)), options...)
	}
	p.reader.open(&p.details, readerDocument{Title: review.Title(), body: body, prose: true})
}
