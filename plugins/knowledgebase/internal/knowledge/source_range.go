package knowledge

import "strings"

type LineRange struct {
	Page      int `json:"page" jsonschema:"minimum=1"`
	FirstLine int `json:"firstLine" jsonschema:"minimum=1"`
	LastLine  int `json:"lastLine" jsonschema:"minimum=1"`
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
	FirstColumn int `json:"firstColumn,omitzero" jsonschema:"minimum=1"`
	LastColumn  int `json:"lastColumn,omitzero" jsonschema:"minimum=1"`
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
