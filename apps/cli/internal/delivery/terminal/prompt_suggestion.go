package terminal

import (
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

type promptSuggestion struct {
	origin entryOrigin
	prefix string
	suffix string
}

type shownSuggestion struct {
	promptSuggestion
	start, end int
}

// Only repeat plain text from the attached conversation. Workbench history
// can contain prompts from other workspaces and references to local files.
func (p *promptView) suggest() promptSuggestion {
	editor := p.composer.Controller()
	cursor := editor.Cursor()
	if !editor.Element().Focused() || cursor.Line != 0 || cursor.Byte == 0 || p.hiddenSuggestion.Current(editor) ||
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
		id := t.content.ItemAt(i).ID()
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

func (p *promptView) drawEditor(frame scene.Frame, shell image.Point) {
	editor := p.composer.Controller()
	if p.pasteCollapsed() {
		p.drawPaste(frame)
		return
	}
	// A one-row editor would scroll the draft itself. Project a preview so
	// returning from a reader restores the same viewport, selection and caret.
	width, _ := frame.Size()
	if p.transcript.Focused() && editor.HeightForWidth(width) > 1 {
		p.draftPreview.Stage(frame, editor.Target())
		p.excerpt(editor.Text()).Truncate(width, p.box.Glyphs.Ellipsis).Draw(frame.View, 0, 0)
		return
	}
	p.viewport.Stage(frame, draftViewport{shell: shell, field: frame.Bounds().Size()})
	editor.DrawWith(frame, p.theme.Look(p.box.Glyphs))
	suggestion := p.suggest()
	if suggestion.suffix == "" {
		p.drawUsage(frame)
		return
	}
	// Never accept an invisible tail or split a composed character at the caret.
	line := text.Of(suggestion.prefix+suggestion.suffix, p.theme.Muted)
	x := text.Width(suggestion.prefix)
	hint := ""
	room := frame.Bounds().Dx() - line.Width()
	keys := []string{firstKey(editor.Keys(), base.MoveRight, p.keys)}
	if !p.interrupts.parked() {
		keys = append(keys, firstKey(p.focus, base.FocusNext, p.keys))
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		next := hint + " [" + key + "]"
		if 1+text.Width(next) <= room {
			hint = next
		}
	}
	if line.OffsetAt(x) != len(suggestion.prefix) || hint == "" {
		return
	}
	frame.Text(x, 0, suggestion.suffix, p.theme.Muted)
	frame.Text(line.Width()+1, 0, hint, p.theme.Subtle)
	p.suggestion.Stage(frame, shownSuggestion{suggestion, x, line.Width() + 1 + text.Width(hint)})
}

// drawUsage shows what a command expects until its argument begins.
func (p *promptView) drawUsage(frame scene.Frame) {
	typed := p.composer.Controller().Text()
	name, argument, ok := parseSlashCommand(typed)
	if !ok || p.completion.popup.Open() || strings.TrimSpace(argument) != "" || strings.Contains(typed, "\n") {
		return
	}
	usage := p.completion.commands.arguments(name).Usage()
	at := text.Width(typed)
	if !strings.HasSuffix(typed, " ") {
		at++
	}
	text.Of(usage, p.theme.Subtle).Truncate(max(frame.Bounds().Dx()-at, 0), p.box.Glyphs.Ellipsis).Draw(frame.View, at, 0)
}

func (p *promptView) acceptSuggestion(key input.Key) bool {
	if key.Transition != input.Press || !(key.Is(input.Right, 0) || key.Is(input.Tab, 0)) {
		return false
	}
	shown, ok := p.suggestion.Presented(p.composer.Controller().Element())
	return ok && p.useSuggestion(shown)
}

func (p *promptView) useSuggestion(shown shownSuggestion) bool {
	if shown.suffix == "" || shown.promptSuggestion != p.suggest() {
		return false
	}
	p.composer.Controller().Insert(shown.suffix)
	return true
}

func (p *promptView) dismissSuggestion() bool {
	editor := p.composer.Controller()
	shown, ok := p.suggestion.Presented(editor.Element())
	if !ok || shown.promptSuggestion != p.suggest() {
		return false
	}
	p.hiddenSuggestion = editor.Target()
	editor.Element().Invalidate()
	return true
}
