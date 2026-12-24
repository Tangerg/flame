package terminal

import (
	"fmt"
	"strings"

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
	otherAnswer      keymap.Action = "other"
)

func numberedLabel(index int, label string) string {
	if index >= 9 {
		return label
	}
	return fmt.Sprintf("%d. %s", index+1, label)
}

func reviewListKeys(keys *keymap.Map) *keymap.Map {
	keys.Bind(base.SelectNext, input.Chord{Rune: 'j'})
	keys.Bind(base.SelectPrev, input.Chord{Rune: 'k'})
	return keys
}

// approvalKey reads the keys that act on an approval before its form does.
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
	if key.Typed() == "e" && !choice.rows.takesWords() {
		p.openApprovalArgumentEditor()
		return true
	}
	return false
}

// approvalHints names the keys that act on the verdict in force.
func (p *interruptPrompts) approvalHints() []keyHint {
	var hints []keyHint
	if choice := p.approvalPane.choice; choice.Element().Focused() {
		if choice.switchable() {
			hints = append(hints, keyHint{key: "left/right", label: "scope", action: switchScope})
		}
		if p.approvalOverride != nil {
			hints = append(hints, keyHint{key: "ctrl+r", label: "restore original", action: restoreArguments})
		}
	}
	if p.approvalPane.scrolls {
		hints = append(hints, scrollHint)
	}
	return append(hints, p.detailsHint())
}

func (p *interruptPrompts) detailsHint() keyHint {
	return keyHint{key: firstKey(p.keys, reviewDetails), label: "details", action: reviewDetails}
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
		switch {
		case !choosing:
		case action == base.Submit && question.lacksWords(), action == otherAnswer && question.worded == customQuestionChoice():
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

func (p *interruptPrompts) questionHints(question *questionForm) []keyHint {
	var hints []keyHint
	if question.multiple != nil && question.choosing() {
		hints = append(hints, keyHint{key: "space", label: "toggle"})
	}
	return append(append(hints, question.pane.hints()...), p.detailsHint())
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

func chooseNumber(options choiceRows, index int) {
	if index < options.Len() {
		options.Select(index)
		// The user may have scrolled the option already chosen out of sight.
		options.Scroll().Reveal(index, index)
	}
}

func (p *interruptPrompts) focusWords(words *base.Editor) bool {
	if err := words.Element().RequestFocusFirst(); err != nil {
		p.run.message("could not focus the answer: " + err.Error())
		return false
	}
	return true
}

// write puts text typed or pasted at the choices into the words of the current
// one. Text that a request has no place for goes on in the draft: the request
// can come up while the user writes one message after another, and the Enter
// that ends a message must not decide it.
func (p *interruptPrompts) write(dialog *base.Dialog, choices *wordedChoices, event input.Event) bool {
	key, typed := event.(input.Key)
	paste, pasted := event.(input.Paste)
	if !pasted && (!typed || !key.Down() || strings.TrimSpace(key.Typed()) == "") {
		return false
	}
	draft := p.shell.prompt
	switch {
	case choices != nil && choices.takesWords():
		if !p.focusWords(choices.words) {
			return false
		}
		if pasted {
			choices.words.Insert(paste.Text)
			return true
		}
		return choices.words.Bindings().Handle(key)
	case p.leaveReview != nil:
		return false
	}
	dialog.Pause()
	if err := p.shell.FocusPrompt(); err != nil {
		p.run.message("could not focus the prompt: " + err.Error())
		return true
	}
	if pasted {
		draft.insertPaste(paste.Text)
		return true
	}
	return draft.composer.Controller().Bindings().Handle(key)
}

// leaveWords lets the arrows go on through the choices from the words of one.
func (p *interruptPrompts) leaveWords(choices *wordedChoices, key input.Key) bool {
	step := 0
	switch {
	case choices == nil || choices.words == nil || !choices.words.Element().Focused():
		return false
	case key.Is(input.Up, 0):
		step = -1
	case key.Is(input.Down, 0):
		step = 1
	default:
		return false
	}
	if err := choices.choiceRows.Element().RequestFocus(); err != nil {
		p.run.message("could not focus the choices: " + err.Error())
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
			Title:    p.approvalPane.title,
			Detail:   "Pending · " + p.approvalPane.decision().String(),
			Sections: append([]toolSection{summary}, p.approvalPane.preview.sections...),
		})
		return
	}
	if p.questionnaire == nil {
		return
	}
	review := p.questionnaire
	body := p.questionContent(review)
	for index, option := range review.options() {
		if index == 0 {
			body = append(body, kit.Gap(1))
		}
		number := text.Of(numberedLabel(index, ""), p.theme.Muted)
		body = append(body, newMarkedText(number, option.label, p.theme.Text))
		if option.description != "" {
			body = append(body, kit.Indent{Body: kit.NewParagraph(option.description, p.theme.Muted), Left: number.Width()})
		}
	}
	p.reader.open(&p.details, readerDocument{Title: review.Title(), body: body, prose: true})
}
