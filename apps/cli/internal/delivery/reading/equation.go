package reading

import (
	"regexp"
	"strings"

	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// aligned are the environments whose rows can be drawn one by one.
var aligned = regexp.MustCompile(`(?s)^\\begin\{((?:equation|displaymath|align|alignat|aligned|gather|gathered|split|multline)\*?)\}(.*)\\end\{((?:\w+)\*?)\}$`)

// equation draws a display formula with its rows aligned.
func (l Look) equation(source string) grid.Drawable {
	code := l.source("latex", source)
	rows, width := l.equationRows(source)
	if rows == nil {
		return code
	}
	return &drawing{code: kit.Stack{code}, rowBlock: &rowBlock{lay: func(room int) []text.Row {
		if room < width {
			return nil
		}
		return rows
	}}}
}

func (l Look) equationRows(source string) (rows []text.Row, width int) {
	source = strings.TrimSpace(source)
	for {
		match := aligned.FindStringSubmatch(source)
		if match == nil || match[1] != match[3] {
			break
		}
		source = strings.TrimSpace(match[2])
	}
	look := latex.Look{Text: l.Theme.Text, Rule: l.Theme.Subtle, Glyphs: l.formulas}
	type equation struct {
		lines []text.Line
		width int
		left  int
	}
	draw := func(source string) (equation, bool) {
		f := formula{source: source, glyphs: l.formulas}
		drawn := latex.Render(f.until(0), look)
		e := equation{lines: drawn.Lines()}
		for _, line := range e.lines {
			e.width = max(e.width, line.Width())
		}
		return e, !f.failed && drawn.Err() == nil
	}
	var equations []equation
	edge, tall := 0, false
	for _, cells := range equationCells(source) {
		// TeX aligns the relation behind an empty left side in the same way.
		if len(cells) > 1 && strings.TrimSpace(cells[0]) == "" {
			cells[0] = "{}"
		}
		e, ok := draw(strings.Join(cells, " "))
		if !ok {
			return nil, 0
		}
		if len(cells) > 1 {
			left, ok := draw(cells[0])
			if !ok {
				return nil, 0
			}
			e.left = left.width
		}
		edge, tall = max(edge, e.left), tall || len(e.lines) > 1
		equations = append(equations, e)
	}
	for i, e := range equations {
		if i > 0 && tall {
			rows = append(rows, text.Row{SourceLine: i + 1})
		}
		margin := codeInset + edge - e.left
		for _, line := range e.lines {
			rows = append(rows, text.Row{SourceLine: i + 1, Offset: margin, Content: line})
		}
		width = max(width, margin+e.width)
	}
	return rows, width
}

// equationCells splits a formula at the row and column signs outside its
// groups and inner environments.
func equationCells(source string) [][]string {
	rows, start, depth := [][]string{nil}, 0, 0
	cell := func(end int) {
		rows[len(rows)-1] = append(rows[len(rows)-1], source[start:end])
	}
	for i := 0; i < len(source); i++ {
		switch source[i] {
		case '{':
			depth++
		case '}':
			depth--
		case '&':
			if depth == 0 {
				cell(i)
				start = i + 1
			}
		case '\\':
			rest := source[i:]
			switch {
			case strings.HasPrefix(rest, `\begin{`):
				depth++
			case strings.HasPrefix(rest, `\end{`):
				depth--
			case strings.HasPrefix(rest, `\\`) && depth == 0:
				cell(i)
				start = i + 2
				rows = append(rows, nil)
			}
			i++
		}
	}
	if strings.TrimSpace(source[start:]) == "" && len(rows) > 1 {
		return rows[:len(rows)-1]
	}
	cell(len(source))
	return rows
}
