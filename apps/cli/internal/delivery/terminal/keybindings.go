package terminal

import (
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/keybinding"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"

	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
)

type keyBindings struct {
	editor      *keymap.Map
	application *keymap.Map
	global      *keymap.Map
	dashboard   *keymap.Map
}

func configuredKeyBindings(configured settings.Config) (keyBindings, error) {
	bindings := keyBindings{
		editor:      base.DefaultEditorKeys(),
		application: &keymap.Map{},
		global:      &keymap.Map{},
		dashboard:   &keymap.Map{},
	}
	parsed, err := keybinding.Parse(configured.Keys)
	if err != nil {
		return keyBindings{}, err
	}
	for _, binding := range parsed {
		action := keymap.Action(binding.Action)
		bindings.editor.Rebind(action, binding.Sequences...)
		bindings.application.Rebind(action, binding.Sequences...)
		switch action {
		case cancelRun, quitApp, voiceInput:
			bindings.global.Rebind(action, binding.Sequences...)
			bindings.dashboard.Rebind(action, binding.Sequences...)
		case showDashboard, commandPalette, newSession, searchTranscript, sendPrompt, insertNewline:
			bindings.dashboard.Rebind(action, binding.Sequences...)
		}
	}
	return bindings, nil
}

func (k keyBindings) setResolver(resolve keymap.Resolver) {
	for _, keys := range []*keymap.Map{k.editor, k.application, k.global, k.dashboard} {
		if keys != nil {
			keys.SetResolver(resolve)
		}
	}
}

type keyRouter struct {
	keyBindings
	pending keymap.Matcher
}

func formatKeyBindings(keys *keymap.Map, action keymap.Action, separator string) string {
	sequences := keys.Keys(action)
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
	for _, binding := range keys.Bindings() {
		if len(binding.Keys) <= len(prefix) || !slices.Equal(binding.Keys[:len(prefix)], prefix) {
			continue
		}
		continuations = append(continuations, binding.Keys[len(prefix):].String()+" "+binding.Action.String())
	}
	slices.Sort(continuations)
	if len(continuations) == 0 {
		return ""
	}
	return prefix.String() + " → " + strings.Join(continuations, format.Separator)
}
