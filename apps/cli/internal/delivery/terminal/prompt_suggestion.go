package terminal

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

type promptSuggestion struct {
	origin entryOrigin
	prefix string
	suffix string
}

// Only repeat plain text from the attached conversation. Workbench history
// can contain prompts from other workspaces and references to local files.
func (p *promptView) suggest() promptSuggestion {
	editor := p.composer.Controller()
	cursor := editor.Cursor()
	if !editor.Element().Focused() || cursor.Line != 0 || cursor.Byte == 0 ||
		p.composer.recall != nil || p.completion.popup.Open() || p.completion.popup.Pending() {
		return promptSuggestion{}
	}
	if _, _, selected := editor.Selection(); selected || len(editor.Elements()) != 0 {
		return promptSuggestion{}
	}
	prefix := editor.Text()
	if cursor.Byte != len(prefix) || strings.TrimSpace(prefix) == "" || strings.HasPrefix(strings.TrimSpace(prefix), commandPrefix) {
		return promptSuggestion{}
	}
	t := p.transcript
	for i := t.content.Len() - 1; i >= 0; i-- {
		id := t.content.BlockAt(i)
		user, ok := t.userTurn(id)
		if !ok || user.source != user.prompt || !strings.HasPrefix(user.prompt, prefix) || strings.ContainsAny(user.prompt, "\n\r\t") {
			continue
		}
		if len(user.prompt) == len(prefix) || text.Printable(user.prompt) != user.prompt {
			return promptSuggestion{}
		}
		return promptSuggestion{origin: t.entries[id].origin, prefix: prefix, suffix: user.prompt[len(prefix):]}
	}
	return promptSuggestion{}
}

func (p *promptView) drawEditor(frame scene.Frame) {
	editor := p.composer.Controller()
	editor.DrawWith(frame, p.theme.Look(p.box.Glyphs))
	suggestion := p.suggest()
	if suggestion.suffix == "" {
		return
	}
	// Never accept an invisible tail or split a composed character at the caret.
	const hint = "  [right]"
	line := text.Of(suggestion.prefix+suggestion.suffix, p.theme.Muted)
	x := text.Width(suggestion.prefix)
	if line.OffsetAt(x) != len(suggestion.prefix) || line.Width()+len(hint) > frame.Bounds().Dx() {
		return
	}
	frame.Text(x, 0, suggestion.suffix, p.theme.Muted)
	frame.Text(line.Width(), 0, hint, p.theme.Subtle)
	p.suggestion.Stage(frame, suggestion)
}

func (p *promptView) acceptSuggestion(key input.Key) bool {
	if !key.Is(input.Right, 0) || key.Transition != input.Press {
		return false
	}
	editor := p.composer.Controller()
	shown, ok := p.suggestion.Presented(editor.Element())
	if !ok || shown.suffix == "" || shown != p.suggest() {
		return false
	}
	editor.Insert(shown.suffix)
	return true
}
