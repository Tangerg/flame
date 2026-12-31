package terminal

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

func (e completedEditor) drawDraft(frame scene.Frame) {
	e.view.Draw(frame, e.Controller())
}

var startPrompts = []string{
	"Ask flame anything    / commands    @ files",
	"Ask flame   / commands   @ files",
	"Ask flame anything", "Ask flame", "Ask",
}

var replyPrompts = []string{"Ask flame", "Ask"}

func (e completedEditor) reflowDraft(field image.Point, glyphs kit.Glyphs, prompts []string) {
	editor := e.Controller()
	field.X -= text.Width(e.Prompt()(glyphs))
	if editor.Empty() {
		var label string
		for _, prompt := range prompts {
			if text.Width(prompt) <= field.X {
				label = prompt
				break
			}
		}
		editor.SetPlaceholder(label)
		return
	}
	e.view.Reflow(editor, field)
}
