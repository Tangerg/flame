package terminal

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const reviewDetails keymap.Action = "details"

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
	if !pane.choice.Element().FocusedWithin() {
		return false
	}
	if key.IsRune('r', input.Ctrl) && p.approvalOverride != nil {
		p.reviewArguments(nil)
		return true
	}
	if index, numbered := optionNumber(key); numbered {
		chooseNumber(pane.choice, index)
		return true
	}
	verdict := pane.choice.action()
	if key.Mods == 0 && (key.Code == input.Left || key.Code == input.Right) {
		if pane.choice.switchable(verdict) {
			step := 1
			if key.Code == input.Left {
				step = -1
			}
			pane.choice.setScope(pane.choice.scope + step)
		}
		return true
	}
	switch key.Typed() {
	case "e":
		p.openApprovalArgumentEditor()
		return true
	case "", "j", "k":
		return false
	}
	return verdict.decision == protocol.DecisionDeny && p.write(pane.reason, key)
}

// questionKey reads the keys that act on a question before its form does.
func (p *interruptPrompts) questionKey(question *questionForm, key input.Key) bool {
	if key.Transition != input.Press {
		return false
	}
	choosing := question.choosing()
	if _, handled := runBound(p.keys, key, func(action keymap.Action) bool {
		switch {
		case !choosing:
		case action == base.Submit && question.lacksWords():
			return p.focusWords(question.words)
		case action == otherAnswer && question.worded == customQuestionChoice():
			question.choose(question.worded)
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
	switch key.Typed() {
	case "", " ", "j", "k":
		return false
	}
	return question.takesWords() && p.write(question.words, key)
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

func chooseNumber(options numberedRows, index int) {
	if index < options.Len() {
		options.Select(index)
		// The user may have scrolled the option already chosen out of sight.
		options.Scroll().Reveal(index, index)
	}
}

// numberedRows are options that move the answer with the cursor.
type numberedRows interface {
	Len() int
	Select(row int)
	Scroll() *base.Scroll
}

// write starts the words of an answer with a key typed at its choices.
func (p *interruptPrompts) write(words *base.Editor, key input.Key) bool {
	return p.focusWords(words) && words.Bindings().Handle(key)
}

func (p *interruptPrompts) focusWords(words *base.Editor) bool {
	if err := words.Element().RequestFocusFirst(); err != nil {
		p.run.message("could not focus the answer: " + err.Error())
		return false
	}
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
