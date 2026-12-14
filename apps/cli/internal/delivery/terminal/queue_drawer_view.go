package terminal

import (
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	queuePreviewLines    = 3
	queueButtonMinColumn = 8
)

func (q *queueDrawer) Place(space image.Point) layout.Placement {
	if space.X <= 0 || space.Y <= 0 {
		return layout.Placement{}
	}
	overhead := q.box().Overhead().Y
	innerRows := min(max(q.list.Len(), 1), queueDrawerVisibleRows)
	if q.Editing() {
		innerRows = 6
	} else {
		innerRows += q.previewHeight(space.Y - overhead)
	}
	return layout.Placement{Anchor: layout.Bottom, Height: min(innerRows+overhead, space.Y)}
}

func (q *queueDrawer) box() kit.Box {
	return kit.Box{
		Theme: q.theme, Glyphs: q.glyphs, Padding: layout.Symmetric(0, 1),
		Title: q.title(), Footer: q.footer(), FooterAlign: layout.End,
	}
}

func (q *queueDrawer) Draw(frame scene.Frame) {
	box := q.box()
	inner := box.InnerRect(frame.Bounds().Size())
	view := box.Draw(frame.View)
	if q.Editing() {
		q.drawEditor(frame, inner)
		return
	}
	if rows := q.previewHeight(inner.Dy()); rows > 0 {
		q.drawSelectedPreview(view, rows)
	}
}

func (q *queueDrawer) title() string {
	title := "Queue · " + countedNoun(q.list.Len(), promptNoun)
	if !q.Editing() && q.list.Len() > 1 {
		title += fmt.Sprintf(" · %d/%d", q.list.Selected()+1, q.list.Len())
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
		add("move", base.SelectNext, base.SelectPrev)
		add("edit", queueEdit)
		add("remove", queueRemove)
		add("reorder", queueLater, queueEarlier)
		add("send now", queueSend)
		add("close", base.Close)
	}
	return strings.Join(labels, " · ")
}

func (q *queueDrawer) drawEditor(frame scene.Frame, inner image.Rectangle) {
	if !q.Editing() || inner.Empty() {
		return
	}
	label := "Editing queued prompt"
	if attachments := len(q.editor.Controller().Elements()); attachments > 0 {
		label += " · " + countedNoun(attachments, attachmentNoun)
	}
	text.Of(label, q.theme.Heading).Truncate(inner.Dx(), q.glyphs.Ellipsis).Draw(frame.View, inner.Min.X, inner.Min.Y)
}

func (q *queueDrawer) previewHeight(height int) int {
	selected, ok := q.list.Current()
	if !ok || height < 4 {
		return 0
	}
	lines := strings.Count(selected.Message.Text, "\n") + 1
	if lines == 1 {
		return 0
	}
	return min(lines+1, queuePreviewLines+1, height-1)
}

func (q *queueDrawer) drawSelectedPreview(view grid.View, rows int) {
	selected, _ := q.list.Current()
	width, _ := view.Size()
	view.Text(0, 0, "Preview · full queued prompt", q.theme.Subtle.Merge(grid.Style{Attr: grid.Bold}))
	for i, line := range strings.SplitN(selected.Message.Text, "\n", rows)[:rows-1] {
		text.Of(cleanQueueText(line), q.theme.Accent).Truncate(max(width-2, 1), q.glyphs.Ellipsis).Draw(view, 2, i+1)
	}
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
	if width >= 40 && (state.Selected || state.Hovered || state.Pressed) {
		right, hits = q.drawActions(view, state, right, style)
	}
	view.Text(0, 0, prefix, style.Merge(q.theme.Muted))
	left := text.Width(prefix)
	text.Of(queueEntryLabel(entry), style).Truncate(max(right-left, 1), q.glyphs.Ellipsis).Draw(view, left, 0)
	return hits
}

func (q *queueDrawer) drawActions(view grid.View, state base.RowState, right int, rowStyle grid.Style) (int, []base.RowTarget) {
	var hits []base.RowTarget
	buttons := []struct {
		label  string
		target keymap.Action
		style  grid.Style
	}{
		{label: "[remove]", target: queueRemove, style: q.theme.Danger},
		{label: "[edit]", target: queueEdit, style: q.theme.Accent},
		{label: "[send now]", target: queueSend, style: q.theme.Success},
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
		right = x
	}
	return right, hits
}

func cleanQueueText(value string) string {
	return text.Printable(text.SingleLine(strings.ReplaceAll(value, "\t", " ")))
}
