package terminal

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/core/layout"
)

func (c *promptComposer) moveDraftToHistory(message authoring.Message) error {
	sessionID := c.session.current.ID
	err := c.commitAuthoring(func() error { return c.workbench.MoveDraftToHistory(sessionID, message) })
	c.report(workbenchDraft, err)
	if err == nil {
		c.replaceDraft(authoring.Message{})
	}
	return err
}

func (c *promptComposer) stashPrompt() error {
	message, err := c.message()
	if err != nil {
		return err
	}
	if message.IsEmpty() {
		return errors.New("the composer has no prompt to stash")
	}
	sessionID := c.session.current.ID
	var stash workbench.Stash
	err = c.commitAuthoring(func() error {
		var err error
		stash, err = c.workbench.StashDraft(sessionID, message)
		return err
	})
	c.report(workbenchDraft, err)
	if err != nil {
		return fmt.Errorf("stash session draft: %w", err)
	}
	c.replaceDraft(authoring.Message{})
	c.notify("stashed prompt · " + stash.ID)
	return nil
}

func (c *promptComposer) toggleStash() error {
	if !c.Controller().Empty() {
		return c.stashPrompt()
	}
	var draft authoring.Message
	var found bool
	sessionID := c.session.current.ID
	err := c.commitAuthoring(func() error {
		var err error
		draft, found, err = c.workbench.PopStash(sessionID)
		return err
	})
	c.report(workbenchDraft, err)
	if err != nil {
		return fmt.Errorf("restore prompt stash: %w", err)
	}
	if !found {
		c.scheduleDraftPersistence()
		return errors.New("there are no prompt stashes")
	}
	c.replaceDraft(draft)
	c.notify("restored stashed prompt")
	return nil
}

func (a *app) newPromptHistory(choose func(authoring.Message)) *pickerDialog[authoring.Message] {
	return newPickerDialog(pickerDialogConfig[authoring.Message]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs, title: "Prompt history", search: "search prompts",
		where: layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label: func(message authoring.Message) string { return statusLineText(message.Text) },
		detail: func(message authoring.Message) string {
			if len(message.Attachments) == 0 {
				return ""
			}
			return "@" + message.Attachments[0].Name + format.Separator + countedNoun(len(message.Attachments), attachmentNoun)
		},
		choose: choose,
	})
}

func (a *app) showPromptHistory() {
	if !a.composer.Controller().Empty() {
		a.message("stash the current draft before opening prompt history")
		return
	}
	if err := a.openPromptHistory(a.history); err != nil {
		a.message(err.Error())
	}
}

func (a *app) openPromptHistory(picker *pickerDialog[authoring.Message]) error {
	entries := a.workbench.History()
	if len(entries) == 0 {
		return errors.New("prompt history is empty")
	}
	slices.Reverse(entries)
	picker.show(entries)
	return nil
}

func (a *app) newStashPicker() *pickerDialog[workbench.Stash] {
	return newPickerDialog(pickerDialogConfig[workbench.Stash]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs, title: "Stashed drafts", search: "search drafts or IDs",
		where: layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label: func(stash workbench.Stash) string {
			if stash.Message.HasTextInput() {
				return statusLineText(stash.Message.Text)
			}
			return promptSummary(stash.Message)
		},
		detail: func(stash workbench.Stash) string {
			label := compactRelativeAge(stash.CreatedAt) + format.Separator + stash.ID
			if n := len(stash.Message.Attachments); n > 0 {
				label = countedNoun(n, attachmentNoun) + format.Separator + label
			}
			return label
		},
		choose: func(item workbench.Stash) {
			if err := a.composer.applyPromptStash(item.ID); err != nil {
				a.message(err.Error())
				return
			}
			a.focusPrompt()
		},
	})
}

func (a *app) showPromptStashes() {
	stashes := a.workbench.Stashes()
	if len(stashes) == 0 {
		a.message("there are no prompt stashes")
		return
	}
	a.stashes.show(stashes)
}

func (c *promptComposer) applyPromptStash(identity string) error {
	if draft, err := c.message(); err != nil {
		return err
	} else if !draft.IsEmpty() {
		return errors.New("the composer is not empty; stash or clear it before applying another prompt")
	}
	stash, err := c.findPromptStash(identity)
	if err != nil {
		return err
	}
	if err := c.commitDraft(stash.Message); err != nil {
		return fmt.Errorf("apply prompt stash: save session draft: %w", err)
	}
	c.notify("applied prompt stash · " + stash.ID)
	return nil
}

func (c *promptComposer) deletePromptStash(identity string) error {
	stash, err := c.findPromptStash(identity)
	if err != nil {
		return err
	}
	deleted, err := c.workbench.DeleteStash(stash.ID)
	if err != nil {
		return err
	}
	if !deleted {
		return errors.New("prompt stash disappeared before it could be deleted")
	}
	c.notify("deleted prompt stash · " + stash.ID)
	return nil
}

func (c *promptComposer) findPromptStash(identity string) (workbench.Stash, error) {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return workbench.Stash{}, errors.New("a prompt stash id or unique prefix is required")
	}
	var matches []workbench.Stash
	for _, stash := range c.workbench.Stashes() {
		if strings.HasPrefix(stash.ID, identity) {
			matches = append(matches, stash)
		}
	}
	switch len(matches) {
	case 0:
		return workbench.Stash{}, fmt.Errorf("prompt stash %q was not found", identity)
	case 1:
		return matches[0], nil
	default:
		return workbench.Stash{}, fmt.Errorf("prompt stash prefix %q is ambiguous", identity)
	}
}

func promptSummary(message authoring.Message) string {
	text := strings.TrimSpace(message.Text)
	if line, _, ok := strings.Cut(text, "\n"); ok {
		text = strings.TrimSpace(line)
	}
	if text == "" && len(message.Attachments) > 0 {
		text = "@" + message.Attachments[0].Name
	}
	if text == "" {
		text = "empty prompt"
	}
	if len(message.Attachments) > 0 {
		text += format.Separator + countedNoun(len(message.Attachments), attachmentNoun)
	}
	return text
}
