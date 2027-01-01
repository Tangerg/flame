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

// Split each selected page once, even when many citations or rows refer to it.
type Lines struct {
	pages []string
	split [][]string
}

func IndexPages(pages []string) *Lines {
	return &Lines{pages: pages, split: make([][]string, len(pages))}
}

func (r LineRange) lines(source *Lines) ([]string, bool) {
	if r.Page < 1 || r.Page > len(source.pages) || r.FirstLine < 1 || r.LastLine < r.FirstLine {
		return nil, false
	}
	i := r.Page - 1
	if source.split[i] == nil {
		source.split[i] = strings.Split(source.pages[i], "\n")
	}
	lines := source.split[i]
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

func (r SourceRange) Excerpt(pages *Lines) (string, bool) {
	lines, ok := r.lines(pages)
	if !ok {
		return "", false
	}
	if r.FirstColumn == 0 && r.LastColumn == 0 {
		return strings.Join(lines, "\n"), true
	}
	if len(lines) != 1 || r.FirstColumn < 1 || r.LastColumn < r.FirstColumn {
		return "", false
	}
	line := lines[0]
	start, column := 0, 0
	for offset := range line {
		if column == r.LastColumn {
			return line[start:offset], true
		}
		column++
		if column == r.FirstColumn {
			start = offset
		}
	}
	if column != r.LastColumn {
		return "", false
	}
	return line[start:], true
}
