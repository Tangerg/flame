package knowledge

import (
	"errors"
	"slices"
	"unicode"
)

const maxTableColumns = 16
const maxTableLines = 256

var ErrTableSelection = errors.New("knowledge base: select one aligned header and up to 256 distinct source lines in page order")

type TableSelection struct {
	Header PageLine    `json:"header"`
	Ranges []LineRange `json:"ranges" jsonschema:"minItems=1,maxItems=100"`
}

type PageLine struct {
	Page int `json:"page" jsonschema:"minimum=1"`
	Line int `json:"line" jsonschema:"minimum=1"`
}

type Table struct {
	Header []TableCell `json:"header"`
	Rows   []TableRow  `json:"rows"`
	Gaps   []TableGap  `json:"gaps"`
}

type TableRow struct {
	PageLine
	Cells []TableCell `json:"cells"`
}

type TableCell struct {
	Text        string `json:"text"`
	FirstColumn int    `json:"firstColumn"`
	LastColumn  int    `json:"lastColumn"`
}

type TableGapKind string

const (
	ColumnsUnaligned TableGapKind = "columns_unaligned"
	EmptyRange       TableGapKind = "empty_range"
)

func (TableGapKind) JSONSchemaEnum() []string {
	return []string{string(ColumnsUnaligned), string(EmptyRange)}
}

type TableGap struct {
	LineRange
	Kind TableGapKind `json:"kind"`
}

func ReadTable(text string, selection TableSelection) (Table, error) {
	pages := SourcePages(text)
	headerRange := LineRange{Page: selection.Header.Page, FirstLine: selection.Header.Line, LastLine: selection.Header.Line}
	heading, found := headerRange.lines(pages)
	if !found || len(selection.Ranges) == 0 {
		return Table{}, ErrTableSelection
	}
	header := tableCells(heading[0])
	if len(header) < 2 || len(header) > maxTableColumns {
		return Table{}, ErrTableSelection
	}
	result := Table{Header: header, Rows: []TableRow{}, Gaps: []TableGap{}}
	var previous LineRange
	var total int
	for _, span := range selection.Ranges {
		lines, found := span.lines(pages)
		if !found || span.Page < previous.Page || (span.Page == previous.Page && span.FirstLine <= previous.LastLine) {
			return Table{}, ErrTableSelection
		}
		total += len(lines)
		if total > maxTableLines {
			return Table{}, ErrTableSelection
		}
		previous = span

		observed := false
		for offset, line := range lines {
			cells := tableCells(line)
			if len(cells) == 0 {
				continue
			}
			observed = true
			position := PageLine{Page: span.Page, Line: span.FirstLine + offset}
			switch {
			case len(cells) != len(header):
				result.Gaps = append(result.Gaps, TableGap{
					LineRange: LineRange{Page: position.Page, FirstLine: position.Line, LastLine: position.Line},
					Kind:      ColumnsUnaligned,
				})
			case !slices.EqualFunc(header, cells, func(a, b TableCell) bool { return a.Text == b.Text }):
				result.Rows = append(result.Rows, TableRow{PageLine: position, Cells: cells})
			}
		}
		if !observed {
			result.Gaps = append(result.Gaps, TableGap{LineRange: span, Kind: EmptyRange})
		}
	}
	return result, nil
}

// Spaces inside values belong to the source span. A tab or a blank run
// separates fields in the retained fixed-layout text.
func tableCells(line string) []TableCell {
	runes := []rune(line)
	var cells []TableCell
	start, gap := -1, -1
	add := func(end int) {
		cells = append(cells, TableCell{Text: string(runes[start:end]), FirstColumn: start + 1, LastColumn: end})
	}
	for i, ch := range runes {
		if unicode.IsSpace(ch) {
			if start < 0 {
				continue
			}
			if gap < 0 {
				gap = i
			}
			if ch == '\t' || i > gap {
				add(gap)
				start = -1
			}
		} else {
			if start < 0 {
				start = i
			}
			gap = -1
		}
	}
	if start >= 0 {
		if gap < 0 {
			gap = len(runes)
		}
		add(gap)
	}
	return cells
}
