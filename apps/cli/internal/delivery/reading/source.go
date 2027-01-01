package reading

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/Tangerg/oolong/extensions/latex"
)

// projection is the Markdown that Oolong is given for a source. Oolong knows
// formulas only as blocks of $$, emphasis only beside Western punctuation, and
// no line breaks in a table. The reader and the clipboard keep the source.
//
// A live document also waits with a mark until the other half of it is there.
// It would show for a moment and then move the text it stands in.
//
// Finished lines are final, so a growing document pays for its last ones only.
type projection struct {
	glyphs latex.Glyphs
	source string
	shown  string
	// fence is the marker that ends the open code block. The body of a block
	// that Oolong cannot draw is hidden.
	fence  string
	hidden bool
	table  bool
}

var (
	containers = regexp.MustCompile(`^[ \t]*(?:>[ \t]*|[-*+][ \t]+|\d{1,9}[.)][ \t]+)*`)
	fenceLine  = regexp.MustCompile("^(`{3,}|~{3,})([^`]*)$")
	renderInfo = regexp.MustCompile(`^([a-z0-9][a-z0-9_+-]*)[ \t]+render$`)
	tableRule  = regexp.MustCompile(`^\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
	mathOpener = regexp.MustCompile(`^(?:\$\$|\\\[|\\begin\{(\w+\*?)\})`)
	taskBox    = regexp.MustCompile(`^\[[ xX]\][ \t]`)
	// loneMark is the start of a line that can still become a heading, a list,
	// a quotation, a rule or a code block.
	loneMark = regexp.MustCompile("^(?:#{1,6}|[-*+_=]+|>|\\d{1,9}[.)]|`+|~+|[$\\\\!|]+|\\[[ xX]?\\]?)?[ \\t]*$")
)

func (p *projection) read(source string, live bool) string {
	next := *p
	if !strings.HasPrefix(source, p.source) {
		next = projection{glyphs: p.glyphs}
	}
	var out strings.Builder
	out.WriteString(next.shown)
	rest := source[len(next.source):]
	for rest != "" {
		taken := next.lines(&out, rest, live)
		if taken == 0 {
			break
		}
		rest = rest[taken:]
	}
	if !live {
		return out.String()
	}
	next.source, next.shown = source[:len(source)-len(rest)], out.String()
	*p = next
	if rest == "" || strings.Contains(rest, "\n") {
		return p.shown
	}
	return p.shown + p.unfinished(rest)
}

func firstLine(source string) (line, rest string, complete bool) {
	return strings.Cut(source, "\n")
}

// lines writes the first line of a source, or the lines that are read
// together with it. It takes none while a live document has more of them to
// come.
func (p *projection) lines(out *strings.Builder, source string, live bool) int {
	line, rest, complete := firstLine(source)
	if live && !complete {
		return 0
	}
	taken := len(source) - len(rest)
	content := line[len(containers.FindString(line)):]
	if p.fence != "" {
		if mark := strings.TrimSpace(content); strings.HasPrefix(mark, p.fence) && run(mark) == mark {
			p.fence = ""
		}
		if !p.hidden {
			out.WriteString(source[:taken])
		}
		p.hidden = p.hidden && p.fence != ""
		return taken
	}
	if match := fenceLine.FindStringSubmatch(content); match != nil {
		// An empty code block would show before its first line.
		if live && strings.TrimSpace(rest) == "" {
			return 0
		}
		p.fence, p.table = match[1], false
		// Only a block of the document itself is interactive.
		if info := renderInfo.FindStringSubmatch(strings.TrimSpace(match[2])); info != nil && len(content) == len(line) {
			p.hidden = true
			fmt.Fprintf(out, "*Interactive block · %s · open in Web or Desktop*\n\n", info[1])
			return taken
		}
		out.WriteString(source[:taken])
		return taken
	}
	if match := mathOpener.FindStringSubmatch(content); match != nil {
		indent := line[:len(line)-len(content)]
		body, end := mathBody(source[len(indent):], match)
		waiting := end < 0 && !strings.Contains(source[len(line):], "\n\n") || end > 0 && source[len(indent)+end-1] != '\n'
		if live && waiting {
			return 0
		}
		if end > 0 {
			out.WriteString(indent + "$$\n")
			quoted := strings.Contains(indent, ">")
			for _, row := range body {
				if quoted {
					row = strings.TrimLeft(row, "> \t")
				}
				out.WriteString(hanging(indent) + row + "\n")
			}
			out.WriteString(hanging(indent) + "$$\n")
			return len(indent) + end
		}
	}
	if !p.table && strings.HasPrefix(content, "|") {
		next, _, whole := firstLine(rest)
		if live && !whole {
			return 0
		}
		next = next[len(containers.FindString(next)):]
		p.table = strings.Contains(next, "|") && tableRule.MatchString(next)
	}
	p.table = p.table && strings.Contains(content, "|")
	out.WriteString(p.item(line[:len(line)-len(content)], p.inline(content, nil)))
	if complete {
		out.WriteByte('\n')
	}
	return taken
}

// mathBody reads a display formula up to the end of its last line. The end is
// zero where there is none, and negative where it may still come. No formula
// has an empty line.
func mathBody(source string, opener []string) (rows []string, end int) {
	closer, start := "$$", len(opener[0])
	switch {
	case opener[0] == `\[`:
		closer = `\]`
	case opener[1] != "":
		closer, start = `\end{`+opener[1]+"}", 0
	}
	at := strings.Index(source[start:], closer)
	if at < 0 {
		return nil, -1
	}
	body, rest := source[start:start+at], source[start+at+len(closer):]
	if start == 0 {
		body += closer
	}
	after, rest, _ := firstLine(rest)
	if strings.Contains(body, "\n\n") || strings.TrimSpace(body) == "" || strings.TrimSpace(after) != "" {
		return nil, 0
	}
	for row := range strings.SplitSeq(strings.TrimSpace(body), "\n") {
		rows = append(rows, strings.TrimSpace(row))
	}
	return rows, len(source) - len(rest)
}

// hanging is the indentation of a second line behind the mark of a list item.
func hanging(indent string) string {
	return strings.Map(func(r rune) rune {
		if r == '>' || unicode.IsSpace(r) {
			return r
		}
		return ' '
	}, indent)
}

// unfinished shows the last line of a live document as far as it is certain.
func (p *projection) unfinished(line string) string {
	indent := containers.FindString(line)
	content := line[len(indent):]
	switch {
	case p.hidden, p.table:
		return ""
	case p.fence != "":
		if strings.Trim(strings.TrimSpace(content), p.fence[:1]) == "" {
			return ""
		}
		return line
	case loneMark.MatchString(content), strings.HasPrefix(content, "|"),
		strings.HasPrefix(content, "```"), strings.HasPrefix(content, "~~~"), mathOpener.MatchString(content):
		return ""
	}
	return p.item(indent, p.inline(content, &growth{}))
}

// item keeps the box of a numbered task as text. Oolong draws a sign for it,
// which can take the place of a bullet but not of a number.
func (p *projection) item(indent, content string) string {
	if strings.ContainsAny(indent, ".)") && taskBox.MatchString(content) {
		indent += `\`
	}
	return indent + content
}
