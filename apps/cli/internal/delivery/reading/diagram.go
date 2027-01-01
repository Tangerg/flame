package reading

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/extensions/mermaid"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// drawing stands for a source. At a width that cannot hold it the source is
// shown instead.
type drawing struct {
	*rowBlock
	code kit.Stack
}

func (d *drawing) shown(width int) kit.Stack {
	if d.layout(width) == nil {
		return d.code
	}
	return kit.Stack{d.rowBlock}
}

func (d *drawing) HeightForWidth(width int) int { return d.shown(width).HeightForWidth(width) }
func (d *drawing) Rows(width int) []text.Row    { return d.shown(width).Rows(width) }

func (d *drawing) Draw(view grid.View) {
	width, _ := view.Size()
	d.shown(width).Draw(view)
}

type diagram struct {
	drawing
	source string
}

// fitsPicture reports whether the font of a picture has all letters. It shows
// boxes for the others, which the terminal can draw.
func (d *diagram) fitsPicture() bool {
	return !strings.ContainsFunc(d.source, func(r rune) bool { return r > unicode.MaxLatin1 })
}

// diagram returns nil for a source that is no diagram.
func (l Look) diagram(source string, code grid.Drawable) *diagram {
	model, err := mermaid.Parse(source, mermaid.Config{})
	if err != nil {
		return nil
	}
	rows := &rowBlock{lay: func(width int) []text.Row {
		lines, err := model.Text(width)
		if err != nil {
			return nil
		}
		return l.drawn(lines)
	}}
	return &diagram{drawing: drawing{rowBlock: rows, code: kit.Stack{code}}, source: source}
}

// drawn starts the drawing at the edge of the text around it. Its lines stay
// quieter than the words they connect.
func (l Look) drawn(lines []string) []text.Row {
	margin := len(lines[0])
	for _, line := range lines {
		if words := strings.TrimLeft(line, " "); words != "" {
			margin = min(margin, len(line)-len(words))
		}
	}
	rows := make([]text.Row, len(lines))
	for i, line := range lines {
		line = strings.TrimRight(line, " ")
		line = line[min(margin, len(line)):]
		var content text.Line
		for line != "" {
			first, _ := utf8.DecodeRuneInString(line)
			end := strings.IndexFunc(line, func(r rune) bool { return stroke(r) != stroke(first) })
			if end < 0 {
				end = len(line)
			}
			style := l.Theme.Text
			if stroke(first) {
				style = l.Theme.Subtle
			}
			content = append(content, text.Span{Text: line[:end], Style: style})
			line = line[end:]
		}
		rows[i] = text.Row{SourceLine: i + 1, Content: content}
	}
	return rows
}

// stroke reports the characters of box drawing, block elements and arrows.
func stroke(r rune) bool { return r >= 0x2500 && r < 0x2600 }

type growing struct{}

// stillOpen reports whether the source of a fence ends where a live document
// does. Half a diagram would be drawn anew for each of its lines.
func stillOpen(ctx context.Context, source string) bool {
	document, live := ctx.Value(growing{}).(string)
	return live && lastLine(document) == lastLine(source)
}

func lastLine(source string) string {
	source = strings.TrimSpace(source)
	return strings.TrimSpace(source[strings.LastIndexByte(source, '\n')+1:])
}
