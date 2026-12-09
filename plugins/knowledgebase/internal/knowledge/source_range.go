package knowledge

import (
	"strings"
	"unicode"
)

const pageBreak = '\f'

type PageLine struct {
	Page int `json:"page" jsonschema:"minimum=1" jsonschema_description:"Page number, from 1."`
	Line int `json:"line" jsonschema:"minimum=1" jsonschema_description:"Line number on the page, from 1."`
}

type SourcePosition struct {
	PageLine
	Column int `json:"column" jsonschema:"minimum=1"`
}

func (p *SourcePosition) advance(text string) {
	for _, character := range text {
		switch character {
		case pageBreak:
			p.Page++
			p.Line, p.Column = 1, 1
		case '\n':
			p.Line++
			p.Column = 1
		default:
			p.Column++
		}
	}
}

type LineRange struct {
	Page      int `json:"page" jsonschema:"minimum=1" jsonschema_description:"Page number, from 1."`
	FirstLine int `json:"firstLine" jsonschema:"minimum=1" jsonschema_description:"First line, from 1."`
	LastLine  int `json:"lastLine" jsonschema:"minimum=1" jsonschema_description:"Last line, inclusive."`
}

func (r LineRange) lines(pages []string) ([]string, bool) {
	if r.Page < 1 || r.Page > len(pages) || r.FirstLine < 1 || r.LastLine < r.FirstLine {
		return nil, false
	}
	lines := strings.Split(pages[r.Page-1], "\n")
	if r.LastLine > len(lines) {
		return nil, false
	}
	return lines[r.FirstLine-1 : r.LastLine], true
}

type SourceRange struct {
	LineRange
	FirstColumn int `json:"firstColumn,omitzero" jsonschema:"minimum=1" jsonschema_description:"First character, from 1, when the range is one line."`
	LastColumn  int `json:"lastColumn,omitzero" jsonschema:"minimum=1" jsonschema_description:"Last character, inclusive, when the range is one line."`
}

// A whole line and a column selection can identify the same field despite their padding.
func (r SourceRange) FirstContentPosition(excerpt string) SourcePosition {
	position := SourcePosition{PageLine: PageLine{Page: r.Page, Line: r.FirstLine}, Column: max(1, r.FirstColumn)}
	content := strings.TrimLeftFunc(excerpt, unicode.IsSpace)
	position.advance(excerpt[:len(excerpt)-len(content)])
	return position
}

func (r SourceRange) Excerpt(text string) (string, bool) {
	return r.excerpt(text, false)
}

func (r SourceRange) FieldExcerpt(text string) (string, bool) {
	return r.excerpt(text, true)
}

func (r SourceRange) excerpt(text string, requireWholeFields bool) (string, bool) {
	lines, ok := r.lines(SourcePages(text))
	if !ok {
		return "", false
	}
	if r.FirstColumn == 0 && r.LastColumn == 0 {
		return strings.Join(lines, "\n"), true
	}
	if len(lines) != 1 || r.FirstColumn < 1 || r.LastColumn < r.FirstColumn {
		return "", false
	}
	columns := []rune(lines[0])
	if r.LastColumn > len(columns) {
		return "", false
	}
	if requireWholeFields {
		start, end := r.FirstColumn-1, r.LastColumn
		if (start > 0 && !unicode.IsSpace(columns[start-1])) || (end < len(columns) && !unicode.IsSpace(columns[end])) {
			return "", false
		}
	}
	return string(columns[r.FirstColumn-1 : r.LastColumn]), true
}
