package control

import (
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// EditorView keeps the place that a user reads in an editor through a change of
// its size.
type EditorView struct {
	painted scene.Snapshot[paintedEditor]
}

type paintedEditor struct {
	field    image.Point
	revision uint64
}

func TextEnd(value string) text.Position {
	lastLine := strings.LastIndexByte(value, '\n') + 1
	return text.Position{Line: strings.Count(value, "\n"), Byte: len(value) - lastLine}
}

func (v *EditorView) Draw(frame scene.Frame, editor *base.Editor) {
	v.painted.Stage(frame, paintedEditor{field: frame.Bounds().Size(), revision: editor.Revision()})
	editor.Draw(frame)
}

// Give the editor and its scroll indicator the same target in the new viewport.
// Moving the caret itself would split the undo group.
func (v *EditorView) Reflow(editor *base.Editor, field image.Point) {
	last := v.painted.Value()
	if field.X <= 0 || field.Y <= 0 {
		return
	}
	if field.X == last.field.X && field.Y >= last.field.Y {
		return
	}
	anchor, rows := editor.Cursor(), 1
	// Preserve a manual scroll only within the same revision. Expanding
	// a paste after a resize must reveal the new insertion point.
	if last.revision == editor.Revision() && last.field.X > 0 && last.field.Y > 0 {
		start, startOK := editor.At(0, 0, last.field.X)
		end, endOK := editor.At(last.field.X-1, last.field.Y-1, last.field.X)
		if startOK && endOK && (anchor.Compare(start) < 0 || anchor.Compare(end) > 0) {
			anchor, rows = start, field.Y
		}
	}
	// A paste normally ends here. Let the editor reveal its own last row
	// without wrapping the entire paste a second time.
	value := editor.Text()
	if anchor.Compare(TextEnd(value)) == 0 {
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
