package knowledge

import "strings"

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

func (r SourceRange) Excerpt(text string) (string, bool) {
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
	return string(columns[r.FirstColumn-1 : r.LastColumn]), true
}
