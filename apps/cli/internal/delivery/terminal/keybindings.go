package terminal

import (
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/keybinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
)

const (
	alwaysApprove      keymap.Action = "always-approve"
	agentSwitch        keymap.Action = "agent-switch"
	agentBack          keymap.Action = "agent-back"
	agentWorkspace     keymap.Action = "agent-workspace"
	agentWorktree      keymap.Action = "agent-worktree"
	agentAttach        keymap.Action = "agent-attach"
	agentOpenAfterSend keymap.Action = "agent-open-after-send"
	agentGroup         keymap.Action = "agent-group"
	agentStop          keymap.Action = "agent-stop"
	agentFavorite      keymap.Action = "agent-favorite"
	agentRename        keymap.Action = "agent-rename"
	agentPending       keymap.Action = "agent-pending"
	agentMore          keymap.Action = "agent-more"
)

func dashboardKeys() *keymap.Map {
	keys := &keymap.Map{}
	bind := func(action keymap.Action, key input.Chord) {
		keys.Bind(action, key)
		keys.SetPressOnly(action, true)
	}
	bind(agentSwitch, input.Chord{Code: input.Tab})
	bind(agentBack, input.Chord{Code: input.Esc})
	bind(agentAttach, input.Ctrl.Rune('o'))
	bind(agentWorkspace, input.Ctrl.Rune('l'))
	bind(agentWorktree, input.Ctrl.Rune('w'))
	bind(agentOpenAfterSend, input.Ctrl.Rune('s'))
	bind(agentGroup, input.Ctrl.Rune('g'))
	bind(agentStop, input.Ctrl.Rune('x'))
	bind(agentFavorite, input.Ctrl.Rune('t'))
	bind(agentRename, input.Ctrl.Rune('r'))
	bind(agentPending, input.Ctrl.Rune('y'))
	bind(agentMore, input.Alt.Rune('l'))
	return keys
}

type queueKeys struct {
	list, editor, text *keymap.Map
}

func queueBindings() queueKeys {
	list := &keymap.Map{}
	list.Bind(base.SelectNext, input.Chord{Rune: 'j'})
	list.Bind(base.SelectPrev, input.Chord{Rune: 'k'})
	list.Bind(queueLater, input.Chord{Rune: 'J'})
	list.Bind(queueEarlier, input.Chord{Rune: 'K'})
	list.Bind(queueEdit, input.Chord{Code: input.Enter})
	list.Bind(queueEdit, input.Chord{Rune: 'e'})
	list.Bind(queueRemove, input.Chord{Rune: 'x'})
	list.Bind(queueRemove, input.Chord{Code: input.Delete})
	list.Bind(queueRemove, input.Chord{Code: input.Backspace})
	list.Bind(queueSend, input.Chord{Rune: 's'})
	list.Bind(queueSend, input.Ctrl.With(input.Enter))
	list.Bind(base.Close, input.Chord{Code: input.Esc})
	list.Bind(base.Close, input.Chord{Rune: 'q'})
	for _, action := range []keymap.Action{queueEarlier, queueLater, queueEdit, queueRemove, queueSend, base.Close} {
		list.SetPressOnly(action, true)
	}
	editor := &keymap.Map{}
	editor.Bind(queueSend, input.Ctrl.With(input.Enter))
	editor.SetPressOnly(queueSend, true)
	editor.Bind(base.Cancel, input.Chord{Code: input.Esc})
	editor.SetPressOnly(base.Cancel, true)
	return queueKeys{list: list, editor: editor}
}

type keyBindings struct {
	queue       queueKeys
	editor      *keymap.Map
	application *keymap.Map
	reading     *keymap.Map
	global      *keymap.Map
	decision    *keymap.Map
	dashboard   *keymap.Map
}

func draftKeys() *keymap.Map {
	keys := base.DefaultEditorKeys()
	keys.Rebind(base.InsertNewline)
	keys.Bind(base.MoveWordLeft, input.Alt.With(input.Left))
	keys.Bind(base.MoveWordRight, input.Alt.With(input.Right))
	keys.Bind(base.ExtendWordLeft, (input.Alt | input.Shift).With(input.Left))
	keys.Bind(base.ExtendWordRight, (input.Alt | input.Shift).With(input.Right))
	keys.Bind(base.MoveLineStart, input.Super.With(input.Left))
	keys.Bind(base.MoveLineEnd, input.Super.With(input.Right))
	keys.Bind(base.ExtendLineStart, (input.Super | input.Shift).With(input.Left))
	keys.Bind(base.ExtendLineEnd, (input.Super | input.Shift).With(input.Right))
	keys.Bind(base.SelectAll, input.Super.Rune('a'))
	keys.Bind(base.Copy, input.Super.Rune('c'))
	keys.Bind(base.Cut, input.Super.Rune('x'))
	keys.Bind(base.Paste, input.Super.Rune('v'))
	keys.Bind(base.Paste, input.Ctrl.Rune('v'))
	keys.Bind(base.Undo, input.Super.Rune('z'))
	keys.Bind(base.Redo, (input.Super | input.Shift).Rune('z'))
	return keys
}

func configuredKeyBindings(configured settings.Config) (keyBindings, error) {
	bindings := keyBindings{
		editor:      draftKeys(),
		application: &keymap.Map{},
		reading:     &keymap.Map{},
		global:      &keymap.Map{},
		decision:    &keymap.Map{},
		dashboard:   dashboardKeys(),
		queue:       queueBindings(),
	}
	for _, keys := range []*keymap.Map{bindings.application, bindings.reading} {
		keys.Bind(base.Dismiss, input.Chord{Code: input.Esc})
		keys.SetPressOnly(base.Dismiss, true)
	}
	bindings.decision.Bind(alwaysApprove, input.Ctrl.Rune('o'))
	bindings.decision.SetPressOnly(alwaysApprove, true)
	bindings.queue.text = bindings.editor
	parsed, err := keybinding.Parse(configured.Keys)
	if err != nil {
		return keyBindings{}, err
	}
	for _, binding := range parsed {
		action := keymap.Action(binding.Action)
		repeat := slices.Contains([]keymap.Action{insertNewline, scrollPageUp, scrollPageDown, scrollTop, scrollBottom, nextMatch, previousMatch, historyPrevious, historyNext}, action)
		bind := func(keys *keymap.Map) {
			keys.Rebind(action, binding.Sequences...)
			keys.SetPressOnly(action, !repeat)
		}
		bind(bindings.application)
		switch action {
		case sendPrompt, insertNewline, steerPrompt, historyPrevious, historyNext, chooseModel, editPrompt, stashPrompt, attachFile, manageAttachments:
		default:
			bind(bindings.reading)
		}
		switch action {
		case cancelRun, quitApp, voiceInput:
			bind(bindings.global)
			bind(bindings.decision)
			bind(bindings.queue.list)
			bind(bindings.dashboard)
			bind(bindings.queue.editor)
		case sendPrompt, insertNewline:
			bind(bindings.dashboard)
			bind(bindings.queue.editor)
		case approvalMode, showSessions:
			bind(bindings.decision)
		case showDashboard:
			bind(bindings.decision)
			bind(bindings.dashboard)
		case commandPalette, newSession, searchTranscript:
			bind(bindings.dashboard)
		}
	}
	return bindings, nil
}

func (k keyBindings) setResolver(resolve keymap.Resolver) {
	for _, keys := range []*keymap.Map{k.application, k.reading, k.global, k.decision, k.dashboard, k.queue.list, k.queue.editor} {
		if keys != nil {
			keys.SetResolver(resolve)
		}
	}
}

// runBound runs the action one stroke names in a map without key sequences.
func runBound(keys *keymap.Map, key input.Key, do func(keymap.Action) bool) (matched, handled bool) {
	var stroke keymap.Matcher
	return stroke.Handle(keys, key, nil, do)
}

type keyRouter struct {
	keyBindings
	pending keymap.Matcher
}

func formatKeyBindings(keys *keymap.Map, action keymap.Action, separator string) string {
	return formatKeySequences(keys.Keys(action), separator)
}

func formatKeySequences(sequences []input.Keys, separator string) string {
	names := make([]string, len(sequences))
	for i, sequence := range sequences {
		names[i] = sequence.String()
	}
	return strings.Join(names, separator)
}

func pendingKeySequenceHint(keys *keymap.Map, prefix input.Keys) string {
	if keys == nil || len(prefix) == 0 {
		return ""
	}
	var continuations []string
	for _, binding := range keys.Continuations(prefix) {
		continuations = append(continuations, binding.Keys[len(prefix):].String()+" "+binding.Action.String())
	}
	slices.Sort(continuations)
	if len(continuations) == 0 {
		return ""
	}
	return prefix.String() + " → " + strings.Join(continuations, format.Separator)
}
