package terminal

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// newDiff draws changed source and says how many further rows were left out.
func newDiff(look reading.Look, path string, rows []protocol.DiffRow, hidden int) kit.Stack {
	highest := 0
	for _, row := range rows {
		highest = max(highest, row.LeftLine, row.RightLine)
	}
	p, omission := diffPainter{Look: look, language: filepath.Base(path)}, look.Theme.Glyphs.Ellipsis
	if highest > 0 {
		p.numbers = max(len(strconv.Itoa(highest)), text.Width(omission))
	}
	var blocks kit.Stack
	for len(rows) > 0 {
		if rows[0].Kind == protocol.DiffRowHunk {
			if heading := hunkHeading(rows[0].Text); heading != "" || len(blocks) > 0 {
				blocks = append(blocks, p.block(p.note(omission, heading)))
			}
			rows = rows[1:]
		}
		end := slices.IndexFunc(rows, func(row protocol.DiffRow) bool { return row.Kind == protocol.DiffRowHunk })
		if end < 0 {
			end = len(rows)
		}
		end = min(end, coloredRows)
		blocks = append(blocks, p.source(rows[:end]))
		rows = rows[end:]
	}
	if hidden > 0 {
		blocks = append(blocks, p.block(p.note(omission, countedNoun(hidden, "more line"))))
	}
	return blocks
}

// coloredRows is how much of a hunk gets its colors at once. A longer hunk is
// nearly always a whole file.
const coloredRows = 500

type diffPainter struct {
	reading.Look
	language string
	// numbers is the width of the line numbers. Without any it is zero.
	numbers int
}

func (p diffPainter) block(lines ...diffLine) *diffBlock {
	margin := len("+ ")
	if p.numbers > 0 {
		margin += p.numbers + 1
	}
	return &diffBlock{lines: lines, margin: margin}
}

func (p diffPainter) line(kind protocol.DiffRowKind, number, mark string, source text.Line) diffLine {
	style := diffStyle(p.Look, kind)
	if p.numbers > 0 {
		number = strings.Repeat(" ", p.numbers-text.Width(number)) + number + " "
	}
	return diffLine{margin: text.Of(number+mark, style), band: grid.Style{BG: style.BG}, source: source}
}

func (p diffPainter) note(number, label string) diffLine {
	return p.line(protocol.DiffRowHunk, number, "", text.Of(label, diffStyle(p.Look, protocol.DiffRowHunk)))
}

func (p diffPainter) source(rows []protocol.DiffRow) *diffBlock {
	block := p.block()
	at := make([]int, len(rows))
	for i, row := range rows {
		mark, number, style := " ", row.RightLine, p.Theme.Context
		switch row.Kind {
		case protocol.DiffRowAdded:
			mark, style = "+", diffStyle(p.Look, row.Kind)
		case protocol.DiffRowDeleted:
			mark, number, style = "-", row.LeftLine, diffStyle(p.Look, row.Kind)
		}
		label := ""
		if number > 0 {
			label = strconv.Itoa(number)
		}
		at[i] = len(block.lines)
		block.lines = append(block.lines, p.line(row.Kind, label, mark, text.Of(text.Printable(row.Text), style)))
		if row.NoNewline && row.Kind != protocol.DiffRowContext {
			block.lines = append(block.lines, p.note("", "No line break at the end"))
		}
	}
	// Without a band behind it, a changed line keeps one color instead, which
	// is all that sets it apart.
	if !p.Code.BG.Default() {
		block.color = func() {
			for i, line := range p.syntaxColors(rows) {
				block.lines[at[i]].source = line
			}
		}
	}
	return block
}

// syntaxColors reads the old and the new text separately, because each of them
// is source and the two together are not.
func (p diffPainter) syntaxColors(rows []protocol.DiffRow) []text.Line {
	lines := make([]text.Line, len(rows))
	for _, other := range []protocol.DiffRowKind{protocol.DiffRowAdded, protocol.DiffRowDeleted} {
		var source []string
		var shown []int
		for i, row := range rows {
			if row.Kind != other {
				source, shown = append(source, text.Printable(row.Text)), append(shown, i)
			}
		}
		if len(source) == 0 {
			continue
		}
		for i, line := range p.Syntax.Lines(p.language, strings.Join(source, "\n")) {
			band := grid.Style{BG: diffStyle(p.Look, rows[shown[i]].Kind).BG}
			for j := range line {
				line[j].Style = band.Merge(line[j].Style)
			}
			lines[shown[i]] = line
		}
	}
	return lines
}

// hunkHeading is what Git wrote after the line ranges, usually the function
// that holds the change. The numbers beside the rows say the rest.
func hunkHeading(header string) string {
	_, ranges, _ := strings.Cut(header, "@@")
	_, heading, _ := strings.Cut(ranges, "@@")
	return text.Printable(strings.TrimSpace(heading))
}

func diffStyle(look reading.Look, kind protocol.DiffRowKind) grid.Style {
	var style grid.Style
	switch kind {
	case protocol.DiffRowAdded:
		style = look.Theme.Added
	case protocol.DiffRowDeleted:
		style = look.Theme.Removed
	default:
		return look.Theme.Subtle.Merge(look.Code)
	}
	if look.Code.BG.Default() {
		style.BG = grid.Color{}
	}
	return style
}

// diffBlock draws lines on bands as wide as the page. Their numbers and marks
// stand outside its rows, so a selection copies only source.
type diffBlock struct {
	lines  []diffLine
	margin int
	width  int
	rows   []diffRow
	// color sets the syntax colors. A long change spends nearly all of its time
	// there, so it waits until the block comes into view.
	color func()
}

type diffLine struct {
	margin text.Line
	band   grid.Style
	source text.Line
}

type diffRow struct {
	line, indent int
	text.Wrapped
}

var (
	_ grid.Drawable  = (*diffBlock)(nil)
	_ text.Projector = (*diffBlock)(nil)
)

func (d *diffBlock) at(width int) []diffRow {
	width = max(width, 1)
	if d.rows == nil || d.width != width {
		rows := make([]diffRow, 0, len(d.lines))
		for i := range d.lines {
			rows = appendWrapped(rows, i, d.lines[i].source, max(width-d.margin, 1))
		}
		d.width, d.rows = width, rows
	}
	return d.rows
}

// appendWrapped continues a long line under its own indentation, unless that
// would leave less than half of the room for it. Wrapping turns tabs into
// spaces, so only the part that needs it goes through it.
func appendWrapped(rows []diffRow, line int, source text.Line, room int) []diffRow {
	content := source.String()
	if source.Width() <= room {
		return append(rows, diffRow{line: line, Wrapped: text.Wrapped{Line: source, To: len(content)}})
	}
	lead := source.Slice(0, len(content)-len(strings.TrimLeft(content, " \t")))
	indent := lead.Width()
	if indent > room/2 {
		lead, indent = nil, 0
	}
	for i, wrapped := range source.Slice(lead.ByteLen(), len(content)).Wrap(room - indent) {
		row := diffRow{line: line, indent: indent, Wrapped: wrapped}
		if i == 0 {
			row.indent, row.Line = 0, slices.Concat(lead, wrapped.Line)
		}
		rows = append(rows, row)
	}
	return rows
}

func (d *diffBlock) HeightForWidth(width int) int { return len(d.at(width)) }

func (d *diffBlock) Draw(view grid.View) {
	visible := view.Visible()
	if visible.Empty() {
		return
	}
	if d.color != nil {
		d.color()
		d.color, d.rows = nil, nil
	}
	width, _ := view.Size()
	rows := d.at(width)
	for y := visible.Min.Y; y < min(visible.Max.Y, len(rows)); y++ {
		line := d.lines[rows[y].line]
		view.Fill(grid.Area(0, y, width, 1), line.band)
		if !rows[y].Joined {
			line.margin.Draw(view, 0, y)
		}
		rows[y].Draw(view, d.margin+rows[y].indent, y)
	}
}

func (d *diffBlock) Rows(width int) []text.Row {
	laid := d.at(width)
	rows := make([]text.Row, len(laid))
	for i, row := range laid {
		rows[i] = text.Row{Content: row.Line, Offset: d.margin + row.indent, SourceLine: row.line + 1, Joined: row.Joined, Gap: row.Gap}
	}
	return rows
}
