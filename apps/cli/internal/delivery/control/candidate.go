package control

import (
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	ColumnGap = 2
	// asideMinColumns is the width below which the details need the whole row.
	asideMinColumns = 72
)

// CandidateRow draws the label and the details that distinguish a choice.
type CandidateRow struct {
	Theme kit.Theme
	// Lead stands before the label, for example as a mark of its state.
	Lead text.Line
	// Column starts every detail at one column, so a list scans in columns.
	// Without it a detail ends at the right edge, which otherwise is for aside.
	Column int
	Aside  text.Line
	Usage  string
	// Paths reports that the labels are places in files. A long one loses its
	// start, and a detail is what stands there rather than a list of labels.
	Paths bool
}

func (r CandidateRow) shorten(label text.Line, width int, ellipsis string) text.Line {
	if r.Paths {
		return PathEnd(label, width, ellipsis)
	}
	return label.Truncate(width, ellipsis)
}

// quietFolders lets the name of a file stand out from the folders before it.
func quietFolders(path text.Line, plain, quiet grid.Style) text.Line {
	name := strings.LastIndexByte(strings.TrimSuffix(path.String(), "/"), '/') + 1
	folders := path.Slice(0, name)
	for i := range folders {
		if folders[i].Style == plain {
			folders[i].Style = quiet
		}
	}
	return append(folders, path.Slice(name, path.ByteLen())...)
}

// PathEnd leaves out the folders that do not fit.
func PathEnd(path text.Line, width int, ellipsis string) text.Line {
	total := path.Width()
	if total <= width {
		return path
	}
	room := width - text.Width(ellipsis)
	if room <= 0 {
		return nil
	}
	from := path.OffsetAt(total - room)
	if path.ColumnOf(from) < total-room {
		from = path.NextCluster(from)
	}
	if folder := strings.IndexByte(path.String()[from:], '/'); folder > 0 {
		from += folder
	}
	return append(text.Of(ellipsis, path[0].Style), path.Slice(from, path.ByteLen())...)
}

func ShowsAside(width, columns int) bool {
	return width >= asideMinColumns && columns > 0 && columns <= width/2
}

func (r CandidateRow) Paint(view base.RowView, row base.Row[base.Candidate]) {
	item, look, band := row.Item, view.Look, view.Band(row.Selected)
	muted, marked := band.Merge(look.Subtle), band.Merge(look.Accent)
	if row.Selected {
		muted = band.Merge(r.Theme.Muted)
		view.Text(0, 0, r.Theme.Glyphs.Marker, marked)
	}
	width, _ := view.Size()
	left, right := PreviewInset(r.Theme.Glyphs), width
	for i := range r.Lead {
		r.Lead[i].Style = band.Merge(r.Lead[i].Style)
	}
	left += r.Lead.Draw(view.View, left, 0)
	if aside := r.Aside.Width(); ShowsAside(width, aside) {
		for i := range r.Aside {
			r.Aside[i].Style = muted.Merge(r.Aside[i].Style)
		}
		r.Aside.Draw(view.View, right-aside, 0)
		right -= aside + ColumnGap
	}
	label := text.Highlight(item.DisplayLabel(), item.LabelMatches, band, marked)
	if r.Paths {
		label = quietFolders(label, band, band.Merge(r.Theme.Muted))
	}
	detail := func(width int) text.Line {
		shown := item.Detail
		if !r.Paths {
			shown = fitLabels(shown, width)
		}
		style := muted
		if row.Selected && r.Column > 0 && !r.Paths {
			style = band
		}
		return text.Highlight(shown, item.DetailMatches, style, marked).Truncate(width, look.Ellipsis)
	}
	room := right - left
	if r.Column > 0 {
		column, limit := min(r.Column, width/3), room
		if r.Paths {
			column = min(r.Column, room/2)
			limit = column - ColumnGap
		}
		// Keep the descriptions aligned as the selection changes.
		if r.Usage != "" && label.Width()+1+text.Width(r.Usage)+ColumnGap <= column {
			label = append(label, text.Of(" "+r.Usage, muted)...)
		}
		used := r.shorten(label, limit, look.Ellipsis).Draw(view.View, left, 0)
		column = left + max(used+ColumnGap, column)
		detail(right-column).Draw(view.View, column, 0)
		return
	}
	if item.Detail != "" {
		// A short detail such as an age stays in view beside a long label.
		shown := detail(max(room-label.Width()-ColumnGap, room/2))
		shown.Draw(view.View, right-shown.Width(), 0)
		room -= shown.Width() + ColumnGap
	}
	r.shorten(label, room, look.Ellipsis).Draw(view.View, left, 0)
}

// PreviewInset aligns a preview with the labels above it.
func PreviewInset(glyphs kit.Glyphs) int { return text.Width(glyphs.Marker) + 1 }

func PreviewLines(lines []text.Line, glyphs kit.Glyphs) kit.Stack {
	stack := make(kit.Stack, 0, len(lines))
	for _, line := range lines {
		stack = append(stack, kit.Indent{Body: kit.Split{Start: line, Ellipsis: glyphs.Ellipsis}, Left: PreviewInset(glyphs)})
	}
	return stack
}
