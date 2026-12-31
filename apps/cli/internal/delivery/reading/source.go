package reading

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var (
	blockParser   = parser.NewParser(parser.WithBlockParsers(parser.DefaultBlockParsers()...))
	bareFenceLine = regexp.MustCompile("^ {0,3}(`+|~+)$")
	renderInfo    = regexp.MustCompile(`^([a-z0-9][a-z0-9_+-]*)[ \t]+render$`)
)

// A split fence would scroll the page for a row of backticks, then scroll
// back on the next delta. Wait for the rest of a marker-only line. If the
// last nonblank line could be an opener, let the parser decide below.
func unfinished(source string) (shown string, possibleOpener int) {
	start := strings.LastIndexByte(source, '\n') + 1
	if bareFenceLine.MatchString(source[start:]) {
		source = source[:start]
	}
	tail := strings.TrimRight(source, " \t\r\n")
	start = strings.LastIndexByte(tail, '\n') + 1
	line := strings.TrimLeft(tail[start:], " ")
	if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
		return source, start
	}
	return source, len(source)
}

// Oolong passes only the first word of the info string to RenderCode.
// Project the display here so the reader and clipboard keep the full source.
func displayed(source string, live bool) string {
	opener := len(source)
	if live {
		source, opener = unfinished(source)
	}
	if opener == len(source) && !strings.Contains(source, "render") {
		return source
	}
	raw := []byte(source)
	document := blockParser.Parse(text.NewReader(raw))
	var out strings.Builder
	from := 0
	for node := document.FirstChild(); node != nil; node = node.NextSibling() {
		fence, ok := node.(*ast.FencedCodeBlock)
		if !ok {
			continue
		}
		// A marker inside a longer code example is literal text.
		if fence.Pos() >= opener {
			source = source[:opener]
			break
		}
		if fence.Info == nil {
			continue
		}
		match := renderInfo.FindSubmatch(fence.Info.Segment.Value(raw))
		if match == nil {
			continue
		}
		out.WriteString(source[from:fence.Pos()])
		fmt.Fprintf(&out, "*Interactive block · %s · open in Web or Desktop*", match[1])
		// Goldmark counts only body lines. A streaming fence may end before its closer.
		from = fence.Pos()
		for range fence.Lines().Len() + 2 {
			end := strings.IndexByte(source[from:], '\n')
			if end < 0 {
				return out.String()
			}
			from += end + 1
		}
		out.WriteByte('\n')
	}
	if out.Len() == 0 {
		return source
	}
	out.WriteString(source[from:])
	return out.String()
}
