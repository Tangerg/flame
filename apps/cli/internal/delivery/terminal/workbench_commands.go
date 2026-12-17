package terminal

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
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

func (c *promptComposer) stashEditor() *base.Editor {
	if draft := c.draftEditor().Controller(); !draft.Empty() {
		return draft
	}
	return c.Controller()
}

func (c *promptComposer) stashPrompt() error {
	editor := c.stashEditor()
	message, err := contentMessage(editor.Snapshot().Content)
	if err != nil {
		return err
	}
	if message.IsEmpty() {
		return errors.New("the composer has no prompt to stash")
	}
	cursor := editor.Cursor()
	anchor := cursor
	if start, end, selected := editor.Selection(); selected {
		anchor = start
		if cursor == start {
			anchor = end
		}
	}
	selection := &workbench.DraftSelection{Anchor: workbench.DraftPoint(anchor), Cursor: workbench.DraftPoint(cursor)}
	sessionID := c.session.current.ID
	var stash workbench.Stash
	err = c.commitAuthoring(func() error {
		var err error
		stash, err = c.workbench.StashDraft(sessionID, message, selection)
		return err
	})
	c.report(workbenchDraft, err)
	if err != nil {
		return fmt.Errorf("stash session draft: %w", err)
	}
	c.replaceDraft(authoring.Message{})
	c.flash(countedNoun(c.workbench.StashCount(), "stashed prompt") + " · " + stash.ID)
	return nil
}

func (c *promptComposer) toggleStash() error {
	if !c.Controller().Empty() {
		return c.stashPrompt()
	}
	var stash workbench.Stash
	var found bool
	sessionID := c.session.current.ID
	err := c.commitAuthoring(func() error {
		var err error
		stash, found, err = c.workbench.PopStash(sessionID)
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
	c.restoreStash(stash)
	c.flash("restored stashed prompt")
	return nil
}

func (c *promptComposer) restoreStash(stash workbench.Stash) {
	c.replaceDraft(stash.Message)
	if selection := stash.Selection; selection != nil {
		editor := c.Controller()
		if selection.Anchor != selection.Cursor {
			editor.SetCursor(base.Caret(selection.Anchor))
			editor.Anchor()
		}
		editor.SetCursor(base.Caret(selection.Cursor))
	}
}

func (a *app) showPromptHistory() {
	c := a.composer
	editor := c.Controller()
	target := editor.Target()
	ready := func() bool {
		if !target.Current(editor) {
			a.message("draft changed · reopen history")
			return false
		}
		return a.focusPrompt()
	}
	dialog, err := a.promptHistoryDialog(a.prompt.historyDraft(), func(entry historyEntry) {
		if !ready() {
			return
		}
		if editor.Empty() && c.recall == nil {
			c.replaceDraft(entry.message)
			return
		}
		c.recall = &entry.cursor
		a.prompt.recallMessage(entry.message)
	}, func(value string) {
		if ready() {
			editor.Insert(value)
		}
	})
	if err != nil {
		a.message(err.Error())
		return
	}
	a.inputDialog = dialog
}

func (a *app) promptHistoryDialog(draft historyDraft, choose func(historyEntry), insert func(string)) (*base.Dialog, error) {
	history := a.workbench.History()
	if len(history) == 0 {
		return nil, errors.New("prompt history is empty")
	}
	cursor := base.BrowseHistory(history, draft)
	entries := make([]historyEntry, 0, len(history))
	for message, ok := cursor.Back(); ok; message, ok = cursor.Back() {
		entries = append(entries, historyEntry{cursor, message})
	}
	// A printable or multi-key binding for opening history must not capture
	// characters from the search field.
	var cycle keymap.Map
	for _, keys := range a.keys.application.KeysAfter(promptHistory, a.keys.global) {
		if len(keys) == 1 && keys[0].Mods&(input.Alt|input.Ctrl|input.Super) != 0 {
			cycle.Bind(promptHistory, keys[0])
		}
	}
	var picker *pickerDialog[historyEntry]
	picker = newPickerDialog(pickerDialogConfig[historyEntry]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs, title: "Prompt history", search: "search prompts",
		where:  layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label:  func(entry historyEntry) string { return promptSearchLabel(entry.message) },
		detail: func(entry historyEntry) string { return promptDetails(entry.message) },
		preview: func(entry historyEntry, width int) []text.Line {
			return a.prompt.previewPrompt(entry.message, picker.picker.Filter().Pattern(), width)
		},
		key: func(key input.Key) bool {
			filter := picker.picker.Filter()
			if _, ok := cycle.ActionFor(key); ok {
				if n := filter.Matched(); n > 0 {
					filter.Select((filter.Selected() + 1) % n)
				}
				return true
			}
			if insert == nil || !key.Is(input.Tab, 0) {
				return false
			}
			if entry, ok := filter.PresentedCurrent(); ok && key.Transition == input.Press && entry.message.HasTextInput() {
				picker.dialog.Dismiss()
				insert(entry.message.Text)
			}
			return true
		},
		choose: choose,
	})
	hint := "· enter recall"
	if insert != nil {
		hint += " · tab insert text"
	}
	hint += " · esc close"
	if key := firstKey(&cycle, promptHistory); key != "" {
		hint += " · " + key + " next"
	}
	picker.picker.hint = hint
	picker.show(entries)
	return picker.dialog, nil
}

func (a *app) newStashPicker() *pickerDialog[workbench.Stash] {
	var picker *pickerDialog[workbench.Stash]
	picker = newPickerDialog(pickerDialogConfig[workbench.Stash]{
		stack: &a.stack, theme: a.prompt.theme, glyphs: a.transcript.glyphs, title: "Stashed drafts", search: "search drafts or IDs",
		where: layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		label: func(stash workbench.Stash) string { return promptSearchLabel(stash.Message) },
		preview: func(stash workbench.Stash, width int) []text.Line {
			return a.prompt.previewPrompt(stash.Message, picker.picker.Filter().Pattern(), width)
		},
		detail: func(stash workbench.Stash) string {
			label := compactRelativeAge(stash.CreatedAt) + format.Separator + stash.ID
			if details := promptDetails(stash.Message); details != "" {
				label = details + format.Separator + label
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
	return picker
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
	err = c.saveDraft(stash.Message)
	c.report(workbenchDraft, err)
	if err != nil {
		return fmt.Errorf("apply prompt stash: save session draft: %w", err)
	}
	c.restoreStash(stash)
	c.flash("applied prompt stash · " + stash.ID)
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
	c.flash("deleted prompt stash · " + stash.ID)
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
