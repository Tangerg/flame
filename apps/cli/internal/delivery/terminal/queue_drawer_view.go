package terminal

import (
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const queueButtonMinColumn = 8

func (q *queueDrawer) Place(space image.Point) layout.Placement {
	if space.X <= 0 || space.Y <= 0 {
		return layout.Placement{}
	}
	overhead := q.box().Overhead().Y
	innerRows := min(max(q.list.Len(), 1), queueDrawerVisibleRows)
	if q.Editing() {
		innerRows = queueEditorMaxRows
	}
	return layout.Placement{Anchor: layout.Bottom, Height: min(innerRows+overhead, space.Y)}
}

func (q *queueDrawer) box() kit.Box {
	return kit.Box{
		Theme: q.theme, Glyphs: q.glyphs, Padding: layout.Symmetric(0, 1),
		Title: q.title(), Footer: q.footer(), FooterAlign: layout.End,
	}
}

func (q *queueDrawer) Draw(frame scene.Frame) { q.box().Draw(frame.View) }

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

func (q *queueDrawer) footer() string {
	if q.notice != "" {
		return q.notice
	}
	keys := q.keys.list
	var labels []string
	add := func(label string, actions ...keymap.Action) {
		var shortcuts []string
		for _, action := range actions {
			if key := firstKey(keys, action); key != "" {
				shortcuts = append(shortcuts, key)
			}
		}
		if len(shortcuts) > 0 {
			labels = append(labels, strings.Join(shortcuts, "/")+" "+label)
		}
	}
	if q.Editing() {
		keys = q.keys.editor
		add("save", sendPrompt)
		add("newline", insertNewline)
		add("send now", queueSend)
		add("discard", base.Cancel)
	} else {
		add("edit", queueEdit)
		add("send now", queueSend)
		add("remove", queueRemove)
		add("reorder", queueLater, queueEarlier)
		add("close", base.Close)
	}
	return strings.Join(labels, " · ")
}

func (q *queueDrawer) drawEntry(view grid.View, index int, entry authoring.QueueEntry, state base.RowState) []base.RowTarget {
	width, _ := view.Size()
	style := q.theme.Text
	if state.Selected || state.Hovered {
		style = style.Merge(q.theme.Selection)
		view.Fill(view.Bounds(), q.theme.Selection)
	}
	if state.Pressed && state.PressAction == "" {
		style = style.Merge(grid.Style{Attr: grid.Bold | grid.Reverse})
	}
	var hits []base.RowTarget
	marker := " "
	if state.Selected {
		marker = q.glyphs.Marker
	}
	prefix := fmt.Sprintf("%s %d. ", marker, index+1)
	right := width
	// The keys are in the footer. A pointer over the row gets its buttons.
	if width >= 40 && (state.Hovered || state.Pressed) {
		right, hits = q.drawActions(view, state, right, style)
	}
	view.Text(0, 0, prefix, style.Merge(q.theme.Muted))
	left := text.Width(prefix)
	kit.Split{
		Start: text.Of(cleanQueueText(queueEntryLabel(entry)), style), End: text.Of(queueEntryRest(entry), style.Merge(q.theme.Muted)),
		Gap: 2, Ellipsis: q.glyphs.Ellipsis,
	}.Draw(view.Sub(grid.Area(left, 0, max(right-left, 1), 1)))
	return hits
}

func (q *queueDrawer) drawActions(view grid.View, state base.RowState, right int, rowStyle grid.Style) (int, []base.RowTarget) {
	var hits []base.RowTarget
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
		if state.HoverAction == button.target {
			style = style.Merge(button.style)
		}
		if state.PressAction == button.target {
			style = style.Merge(grid.Style{Attr: grid.Bold | grid.Reverse})
		}
		view.Text(x, 0, button.label, style)
		area := grid.Area(x, 0, buttonWidth, 1)
		hits = append(hits, base.RowTarget{Area: area, Action: button.target})
		right = x - 2
	}
	return right, hits
}

func cleanQueueText(value string) string {
	return text.Printable(text.SingleLine(strings.ReplaceAll(value, "\t", " ")))
}
