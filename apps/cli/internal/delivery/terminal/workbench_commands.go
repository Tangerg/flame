package terminal

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	insertPromptText keymap.Action = "insert prompt text"
	deleteStash      keymap.Action = "delete stash"
)

func (c *promptComposer) moveDraftToHistory(message authoring.Message) error {
	sessionID := c.session.Info.ID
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
	draft, err := editorDraft(c.stashEditor())
	if err != nil {
		return err
	}
	if draft.IsEmpty() {
		return errors.New("the composer has no prompt to stash")
	}
	sessionID := c.session.Info.ID
	err = c.commitAuthoring(func() error { return c.workbench.StashDraft(sessionID, draft) })
	c.report(workbenchDraft, err)
	if err != nil {
		return fmt.Errorf("stash session draft: %w", err)
	}
	c.replaceDraft(authoring.Message{})
	c.flash(countedNoun(c.workbench.StashCount(), "stashed prompt"))
	return nil
}

func (c *promptComposer) toggleStash() error {
	if !c.Controller().Empty() {
		return c.stashPrompt()
	}
	var draft workbench.Draft
	var found bool
	sessionID := c.session.Info.ID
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
		c.notices.Tell("there are no stashed drafts")
		return nil
	}
	c.restoreDraft(draft)
	c.flash("restored stashed prompt")
	return nil
}

func (a *app) showPromptHistory() {
	c := a.composer
	editor := c.Controller()
	target := editor.Target()
	ready := func() bool {
		if !target.Current(editor) {
			a.status.Warn("the draft has changed, open the history again")
			return false
		}
		return a.focusPrompt()
	}
	dialog, err := a.promptHistoryDialog(a.prompt.currentDraft(), func(entry historyEntry) {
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
		a.status.Tell(err.Error())
		return
	}
	a.inputDialog = dialog
}

func (a *app) promptHistoryDialog(draft promptDraft, choose func(historyEntry), insert func(string)) (modal, error) {
	history := a.workbench.History()
	if len(history) == 0 {
		return nil, errors.New("the prompt history is empty")
	}
	cursor := base.BrowseHistory(history, draft)
	entries := make([]historyEntry, 0, len(history))
	for message, ok := cursor.Back(); ok; message, ok = cursor.Back() {
		entries = append(entries, historyEntry{cursor, message})
	}
	// A printable or multi-key binding for opening history must not capture
	// characters from the search field.
	var keys keymap.Map
	for _, chords := range a.keys.application.KeysAfter(promptHistory, a.keys.global) {
		if len(chords) == 1 && chords[0].Mods&(input.Alt|input.Ctrl|input.Super) != 0 {
			keys.Bind(promptHistory, chords[0])
		}
	}
	if insert != nil {
		keys.Bind(insertPromptText, input.Chord{Code: input.Tab})
		keys.SetPressOnly(insertPromptText, true)
	}
	var picker *control.PickerDialog[historyEntry]
	picker = control.NewPickerDialog(control.PickerDialogConfig[historyEntry]{
		Stack: a.stack, Title: "Prompt history", Verb: control.Always[historyEntry]("recall"),
		PickerConfig: control.PickerConfig[historyEntry]{
			Placeholder: "search prompts",
			Label:       func(entry historyEntry) string { return promptSearchLabel(entry.message) },
			Detail:      func(entry historyEntry) string { return promptDetails(entry.message) },
			Preview: func(entry historyEntry, width int) kit.Stack {
				return a.prompt.previewPrompt(entry.message, picker.Picker.List().Pattern(), width, width-control.PreviewInset(a.stack.Theme.Glyphs))
			},
			Choose: choose,
		},
		Hints: func() []control.Hint {
			if entry, ok := picker.Picker.Visible(); !ok || !entry.message.HasTextInput() {
				return nil
			}
			return []control.Hint{{Key: control.FirstKey(&keys, insertPromptText), Label: "insert text", Action: insertPromptText}}
		},
		Keys: &keys,
		Do: func(action keymap.Action) bool {
			list := picker.Picker.List()
			if action == promptHistory {
				if n := list.Shown(); n > 0 {
					list.Select((list.Selected() + 1) % n)
				}
			} else if entry, ok := list.PresentedCurrent(); ok && entry.message.HasTextInput() {
				picker.Dialog.Dismiss()
				insert(entry.message.Text)
			}
			return true
		},
	})
	picker.Show(entries)
	return picker.Dialog, nil
}

func (a *app) newStashPicker() *control.PickerDialog[workbench.Stash] {
	var keys keymap.Map
	keys.Bind(deleteStash, input.Alt.Rune('d'))
	keys.SetPressOnly(deleteStash, true)
	var picker *control.PickerDialog[workbench.Stash]
	picker = control.NewPickerDialog(control.PickerDialogConfig[workbench.Stash]{
		Stack: a.stack, Title: "Stashed drafts", Verb: control.Always[workbench.Stash]("restore a copy"),
		PickerConfig: control.PickerConfig[workbench.Stash]{
			Placeholder: "search drafts",
			Label:       func(stash workbench.Stash) string { return promptSearchLabel(stash.Message) },
			Preview: func(stash workbench.Stash, width int) kit.Stack {
				return a.prompt.previewPrompt(stash.Message, picker.Picker.List().Pattern(), width, width/3)
			},
			Detail: func(stash workbench.Stash) string {
				return control.JoinLabels(promptDetails(stash.Message), compactRelativeAge(stash.CreatedAt))
			},
			Key: func(stash workbench.Stash) string { return stash.ID },
			Choose: func(stash workbench.Stash) {
				if err := a.composer.applyStash(stash); err != nil {
					a.status.Warn(err.Error())
					return
				}
				a.focusPrompt()
			},
		},
		Hints: func() []control.Hint {
			if _, ok := picker.Picker.Visible(); !ok {
				return nil
			}
			return []control.Hint{{Key: control.FirstKey(&keys, deleteStash), Label: "delete", Action: deleteStash}}
		},
		Keys: &keys,
		Do: func(keymap.Action) bool {
			stash, ok := picker.Picker.List().PresentedCurrent()
			if !ok {
				return true
			}
			a.confirm.ask("Delete this draft?", "Delete permanently", promptSummary(stash.Message), func() {
				if err := a.composer.deleteStash(stash); err != nil {
					a.status.Warn(err.Error())
				}
				stashes := a.workbench.Stashes()
				picker.Picker.List().SetItems(stashes)
				if len(stashes) == 0 {
					picker.Dialog.Dismiss()
				}
			})
			return true
		},
	})
	return picker
}

func (a *app) showPromptStashes() {
	stashes := a.workbench.Stashes()
	if len(stashes) == 0 {
		a.status.Tell("there are no stashed drafts")
		return
	}
	a.stashes.Show(stashes)
}

func (c *promptComposer) applyStash(stash workbench.Stash) error {
	if draft, err := c.message(); err != nil {
		return err
	} else if !draft.IsEmpty() {
		return errors.New("the composer is not empty. Stash or clear it first")
	}
	if err := c.saveDraft(stash.Draft); err != nil {
		return fmt.Errorf("restore stashed prompt: save session draft: %w", err)
	}
	c.restoreDraft(stash.Draft)
	c.flash("restored a copy of the stashed prompt")
	return nil
}

func (c *promptComposer) deleteStash(stash workbench.Stash) error {
	deleted, err := c.workbench.DeleteStash(stash.ID)
	if err != nil {
		return err
	}
	if !deleted {
		return errors.New("the stashed prompt was already gone")
	}
	return nil
}

// promptLabel is the start of a message, which names what has no title yet.
func promptLabel(message authoring.Message) string {
	if message.IsEmpty() {
		return ""
	}
	label := text.Of(reading.OneLine(promptSummary(message)), grid.Style{}).Truncate(control.DialogColumns, "…")
	return strings.Clone(label.String())
}

func promptSummary(message authoring.Message) string {
	typed := strings.TrimSpace(message.Text)
	if line, _, ok := strings.Cut(typed, "\n"); ok {
		typed = strings.TrimSpace(line)
	}
	if typed == "" && len(message.Attachments) > 0 {
		typed = "@" + message.Attachments[0].Name
	}
	if typed == "" {
		typed = "empty prompt"
	}
	if len(message.Attachments) > 0 {
		typed += format.Separator + countedNoun(len(message.Attachments), attachmentNoun)
	}
	return typed
}
