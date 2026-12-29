package terminal

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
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
		c.notices.tell("there are no stashed drafts")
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
			a.status.warn("the draft has changed, open the history again")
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
		a.status.tell(err.Error())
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
	var picker *pickerDialog[historyEntry]
	picker = newPickerDialog(pickerDialogConfig[historyEntry]{
		stack: a.stack, title: "Prompt history", verb: always[historyEntry]("recall"),
		pickerConfig: pickerConfig[historyEntry]{
			placeholder: "search prompts",
			label:       func(entry historyEntry) string { return promptSearchLabel(entry.message) },
			detail:      func(entry historyEntry) string { return promptDetails(entry.message) },
			preview: func(entry historyEntry, width int) kit.Stack {
				return a.prompt.previewPrompt(entry.message, picker.picker.List().Pattern(), width, width-previewInset(a.stack.theme.Glyphs))
			},
			choose: choose,
		},
		hints: func() []keyHint {
			if entry, ok := picker.picker.visibleChoice(); !ok || !entry.message.HasTextInput() {
				return nil
			}
			return []keyHint{{key: firstKey(&keys, insertPromptText), label: "insert text", action: insertPromptText}}
		},
		keys: &keys,
		do: func(action keymap.Action) bool {
			list := picker.picker.List()
			if action == promptHistory {
				if n := list.Shown(); n > 0 {
					list.Select((list.Selected() + 1) % n)
				}
			} else if entry, ok := list.PresentedCurrent(); ok && entry.message.HasTextInput() {
				picker.dialog.Dismiss()
				insert(entry.message.Text)
			}
			return true
		},
	})
	picker.show(entries)
	return picker.dialog, nil
}

func (a *app) newStashPicker() *pickerDialog[workbench.Stash] {
	var keys keymap.Map
	keys.Bind(deleteStash, input.Alt.Rune('d'))
	keys.SetPressOnly(deleteStash, true)
	var picker *pickerDialog[workbench.Stash]
	picker = newPickerDialog(pickerDialogConfig[workbench.Stash]{
		stack: a.stack, title: "Stashed drafts", verb: always[workbench.Stash]("restore a copy"),
		pickerConfig: pickerConfig[workbench.Stash]{
			placeholder: "search drafts",
			label:       func(stash workbench.Stash) string { return promptSearchLabel(stash.Message) },
			preview: func(stash workbench.Stash, width int) kit.Stack {
				return a.prompt.previewPrompt(stash.Message, picker.picker.List().Pattern(), width, width/3)
			},
			detail: func(stash workbench.Stash) string {
				return joinStatusLabels(promptDetails(stash.Message), compactRelativeAge(stash.CreatedAt))
			},
			key: func(stash workbench.Stash) string { return stash.ID },
			choose: func(stash workbench.Stash) {
				if err := a.composer.applyStash(stash); err != nil {
					a.status.warn(err.Error())
					return
				}
				a.focusPrompt()
			},
		},
		hints: func() []keyHint {
			if _, ok := picker.picker.visibleChoice(); !ok {
				return nil
			}
			return []keyHint{{key: firstKey(&keys, deleteStash), label: "delete", action: deleteStash}}
		},
		keys: &keys,
		do: func(keymap.Action) bool {
			stash, ok := picker.picker.List().PresentedCurrent()
			if !ok {
				return true
			}
			a.confirm.ask("Delete this draft?", "Delete permanently", promptSummary(stash.Message), func() {
				if err := a.composer.deleteStash(stash); err != nil {
					a.status.warn(err.Error())
				}
				stashes := a.workbench.Stashes()
				picker.picker.List().SetItems(stashes)
				if len(stashes) == 0 {
					picker.dialog.Dismiss()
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
		a.status.tell("there are no stashed drafts")
		return
	}
	a.stashes.show(stashes)
}

func (c *promptComposer) applyStash(stash workbench.Stash) error {
	if draft, err := c.message(); err != nil {
		return err
	} else if !draft.IsEmpty() {
		return errors.New("the composer is not empty. Stash or clear it first")
	}
	err := c.saveDraft(stash.Draft)
	c.report(workbenchDraft, err)
	if err != nil {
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
	label := text.Of(statusLineText(promptSummary(message)), grid.Style{}).Truncate(dialogColumns, "…")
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
