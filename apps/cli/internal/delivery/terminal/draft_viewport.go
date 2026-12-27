package terminal

import (
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type draftViewport struct {
	field    image.Point
	revision uint64
}

func (e completedEditor) drawDraft(frame scene.Frame) {
	editor := e.Controller()
	e.viewport.Stage(frame, draftViewport{field: frame.Bounds().Size(), revision: editor.Revision()})
	editor.Draw(frame)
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
	e.viewport.Value().reflow(editor, field)
}

// Give the editor and its scroll indicator the same target in the new viewport.
// Moving the caret itself would split the undo group.
func (view draftViewport) reflow(editor *base.Editor, field image.Point) {
	if field.X <= 0 || field.Y <= 0 {
		return
	}
	if field.X == view.field.X && field.Y >= view.field.Y {
		return
	}
	anchor, rows := editor.Cursor(), 1
	// Preserve a manual scroll only within the same revision. Expanding
	// a paste after a resize must reveal the new insertion point.
	if view.revision == editor.Revision() && view.field.X > 0 && view.field.Y > 0 {
		first, fromOK := editor.At(0, 0, view.field.X)
		last, toOK := editor.At(view.field.X-1, view.field.Y-1, view.field.X)
		if fromOK && toOK && (anchor.Compare(first) < 0 || anchor.Compare(last) > 0) {
			anchor, rows = first, field.Y
		}
	}
	// A paste normally ends here. Let the editor reveal its own last row
	// without wrapping the entire paste a second time.
	value := editor.Text()
	if anchor.Compare(draftEnd(value)) == 0 {
		editor.Scroll().ToBottom()
		return
	}
	lines := make([]text.Line, 0, anchor.Line+1)
	for line := range strings.SplitSeq(value, "\n") {
		lines = append(lines, text.Line{{Text: line}})
		if len(lines) > anchor.Line {
			break
		}
	}
	projection := text.NewLayout(text.LayoutConfig{Lines: lines, Width: field.X, ReserveCaret: true})
	row := projection.Caret(anchor).Y
	editor.Scroll().Reveal(row, row+rows-1)
}
