package terminal

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const queueButtonMinColumn = 8

// place puts the drawer over the composer, down to its key hints.
func (q *queueDrawer) place(space image.Point, width int) image.Rectangle {
	frame, hints := inComposerPlace(space, width, min(q.rows(), space.Y))
	area := image.Rect(0, frame.Min.Y, space.X, space.Y)
	q.frame, q.hints = frame.Sub(area.Min), hints.Sub(area.Min)
	return area
}

func (q *queueDrawer) rows() int {
	rows := min(max(q.list.Len(), 1), queueDrawerVisibleRows)
	if q.Editing() {
		rows = queueEditorMaxRows
	}
	return rows + q.box().Overhead().Y
}

func (q *queueDrawer) box() kit.Box {
	return kit.Box{Theme: control.QuietFrame(q.theme), Frame: kit.Frame{Padding: layout.Symmetric(0, 1), Title: " " + q.title() + " "}}
}

func (q *queueDrawer) draw(frame scene.Frame) {
	frame.Fill(frame.Bounds(), grid.Style{})
	box := q.box()
	box.Theme.Border = box.Theme.Accent
	box.Draw(frame.View.Sub(q.frame))
}

func (q *queueDrawer) title() string {
	if q.Editing() {
		title := "Editing queued prompt"
		if attachments := len(q.editor.Controller().Elements()); attachments > 0 {
			title += format.Separator + countedNoun(attachments, attachmentNoun)
		}
		return title
	}
	title := fmt.Sprintf("Queue · %d", q.list.Len())
	if q.list.Len() > queueDrawerVisibleRows {
		title = fmt.Sprintf("Queue · %d of %d", q.list.Selected()+1, q.list.Len())
	}
	return title
}

func (q *queueDrawer) keyHints() []control.Hint {
	keys := q.keys.list
	if q.Editing() {
		keys = q.keys.editor
	}
	hint := func(action keymap.Action, label string) control.Hint {
		return control.Hint{Key: control.FirstKey(keys, action), Label: label, Action: action}
	}
	if q.Editing() {
		return []control.Hint{
			hint(sendPrompt, "save"), hint(insertNewline, "newline"), hint(queueSend, "send now"), hint(base.Cancel, "discard"),
		}
	}
	reorder := hint(queueLater, "reorder")
	reorder.Key, reorder.Action = joinKeys(reorder.Key, control.FirstKey(keys, queueEarlier)), ""
	return []control.Hint{
		hint(queueEdit, "edit"), hint(queueSend, "send now"), hint(queueRemove, "remove"), reorder, hint(base.Close, "close"),
	}
}

func joinKeys(keys ...string) string {
	return strings.Join(slices.DeleteFunc(keys, func(key string) bool { return key == "" }), "/")
}

func (q *queueDrawer) drawPrompt(view base.RowView, row base.Row[workbench.WaitingPrompt]) {
	width, _ := view.Size()
	hovered := view.Hovered()
	style := view.Band(row.Selected || hovered)
	if row.Selected {
		view.Text(0, 0, q.theme.Glyphs.Marker, style.Merge(q.theme.Accent))
	}
	number := fmt.Sprintf("%d. ", row.At+1)
	right := width
	// The keys are in the footer. A pointer over the row gets its buttons.
	if width >= 40 && (hovered || view.Pressed()) {
		right = q.drawActions(view, right, style)
	}
	left := control.PreviewInset(q.theme.Glyphs)
	left += view.Text(left, 0, number, style.Merge(q.theme.Muted))
	kit.Split{
		Start: text.Of(cleanQueueText(messageLabel(row.Item.Message)), style), End: text.Of(hiddenLines(row.Item.Message), style.Merge(q.theme.Muted)),
		Gap: 2, Ellipsis: q.theme.Glyphs.Ellipsis,
	}.Draw(view.Sub(grid.Area(left, 0, max(right-left, 1), 1)))
}

func (q *queueDrawer) drawActions(view base.RowView, right int, rowStyle grid.Style) int {
	buttons := []struct {
		label  string
		target keymap.Action
		style  grid.Style
	}{
		{label: "remove", target: queueRemove, style: q.theme.Danger},
		{label: "edit", target: queueEdit, style: q.theme.Accent},
		{label: "send now", target: queueSend, style: q.theme.Success},
	}
	for _, button := range buttons {
		buttonWidth := text.Width(button.label)
		x := right - buttonWidth
		if x < queueButtonMinColumn {
			continue
		}
		style := rowStyle.Merge(q.theme.Muted)
		target := view.Target(grid.Area(x, 0, buttonWidth, 1), button.target)
		if target.Hovered() {
			style = style.Merge(button.style)
		}
		if target.Pressed() {
			style = style.Merge(grid.Style{Attr: grid.Bold | grid.Reverse})
		}
		view.Text(x, 0, button.label, style)
		right = x - 2
	}
	return right
}

func cleanQueueText(value string) string {
	return text.Printable(text.SingleLine(strings.ReplaceAll(value, "\t", " ")))
}
