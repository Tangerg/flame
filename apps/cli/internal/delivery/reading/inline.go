package reading

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var lineBreak = regexp.MustCompile(`(?i)^<br[ \t]*/?>[ \t]*`)

// growth is the emphasis that a line has open while more of it is to come.
type growth struct{ open []string }

// inline writes the text of one line. A growing line gets the closing marks
// that it still lacks.
func (p *projection) inline(line string, grown *growth) string {
	if grown == nil && !strings.ContainsAny(line, "$\\*<") {
		return line
	}
	var out strings.Builder
	prior := ' '
	for line != "" {
		written, taken := p.piece(line, prior, grown)
		if taken == 0 {
			break
		}
		if written != "" {
			prior, _ = utf8.DecodeLastRuneInString(written)
		}
		out.WriteString(written)
		line = line[taken:]
	}
	if grown == nil || len(grown.open) == 0 {
		return out.String()
	}
	slices.Reverse(grown.open)
	return strings.TrimRight(out.String(), " \t") + strings.Join(grown.open, "")
}

// piece writes the start of a text and reports how much of it that was. It
// takes nothing from a growing line whose next mark is not certain yet.
func (p *projection) piece(source string, prior rune, grown *growth) (written string, taken int) {
	first, size := utf8.DecodeRuneInString(source)
	switch first {
	case '\\':
		body, taken, found := bracketed(source)
		if found {
			return p.formula(body), taken
		}
		if grown != nil && taken == 0 && (len(source) == 1 || source[1] == '(' || source[1] == '[') {
			return "", 0
		}
		_, escaped := utf8.DecodeRuneInString(source[size:])
		size += escaped
	case '`':
		mark := run(source)
		if span := codeSpan(source, mark); span > 0 {
			size = span
			break
		}
		size = len(mark)
		if grown != nil {
			code := strings.TrimRight(source[size:], "`")
			if strings.TrimSpace(code) == "" {
				return "", 0
			}
			return mark + code + mark, len(source)
		}
	case '$':
		body, taken := dollars(source, prior)
		if taken > 0 {
			return p.formula(body), taken
		}
		if grown != nil && taken < 0 {
			return "", 0
		}
	case '<':
		if tag := lineBreak.FindString(source); tag != "" {
			if p.table {
				return " ", len(tag)
			}
			return "\\\n", len(tag)
		}
		if grown != nil && strings.HasPrefix("<br />", strings.ToLower(source)) {
			return "", 0
		}
	case '*', '~':
		mark := run(source)
		next, _ := utf8.DecodeRuneInString(source[len(mark):])
		if mark == "*" && unicode.IsDigit(prior) && unicode.IsDigit(next) {
			return `\*`, 1
		}
		if grown != nil {
			return beside(grown.mark(mark, prior, next), prior, next), len(mark)
		}
		return beside(mark, prior, next), len(mark)
	case '!', '[':
		if grown != nil {
			if label, taken := unfinishedLink(source); taken > 0 {
				return label, taken
			}
		}
	}
	return source[:size], size
}

// run is the mark that starts a text, as long as it repeats.
func run(source string) string {
	return source[:len(source)-len(strings.TrimLeft(source, source[:1]))]
}

// codeSpan is the length of a code span, or zero for one that does not end.
func codeSpan(source, mark string) int {
	for at := len(mark); at < len(source); {
		next := strings.IndexByte(source[at:], '`')
		if next < 0 {
			return 0
		}
		at += next
		closer := run(source[at:])
		at += len(closer)
		if closer == mark {
			return at
		}
	}
	return 0
}

// bracketed finds \(…\) and \[…\]. The second form is also how Markdown writes
// plain brackets.
func bracketed(source string) (body string, taken int, found bool) {
	closer := ""
	switch {
	case strings.HasPrefix(source, `\(`):
		closer = `\)`
	case strings.HasPrefix(source, `\[`):
		closer = `\]`
	default:
		return "", 0, false
	}
	end := strings.Index(source[2:], closer)
	if end < 0 {
		return "", 0, false
	}
	body = source[2 : 2+end]
	return body, end + 4, closer == `\)` || strings.ContainsAny(body, `\^_=`)
}

// dollars finds $…$ and $$…$$. A price has a digit or a space where a formula
// has none. A negative length says that the end may still come.
func dollars(source string, prior rune) (body string, taken int) {
	mark := run(source)
	if len(mark) > 2 || prior < utf8.RuneSelf && (unicode.IsLetter(prior) || unicode.IsDigit(prior)) {
		return "", 0
	}
	source = source[len(mark):]
	if source == "" {
		return "", -1
	}
	body, after, found := strings.Cut(source, mark)
	next, _ := utf8.DecodeRuneInString(after)
	wide := strings.ContainsFunc(body, cjkRune) && !strings.Contains(body, `\text`)
	if !found {
		if wide || unicode.IsDigit(rune(body[0])) || body[0] == ' ' && len(mark) == 1 || len(body) > 16 && !strings.ContainsAny(body, `\_^{`) {
			return "", 0
		}
		return "", -1
	}
	if wide || strings.TrimSpace(body) == "" ||
		len(mark) == 1 && (strings.TrimSpace(body) != body || next < utf8.RuneSelf && (unicode.IsLetter(next) || unicode.IsDigit(next))) {
		return "", 0
	}
	return body, len(mark)*2 + len(body)
}

// formula shows its source as code where it cannot be written on one row.
func (p *projection) formula(source string) string {
	source = strings.TrimSpace(source)
	row, ok := formulaRow(source, p.glyphs)
	if !ok {
		code := "`" + source + "`"
		if p.table {
			code = strings.ReplaceAll(code, "|", `\|`)
		}
		return code
	}
	var out strings.Builder
	for _, r := range row {
		if r < utf8.RuneSelf && (unicode.IsPunct(r) || unicode.IsSymbol(r)) {
			out.WriteByte('\\')
		}
		out.WriteRune(r)
	}
	return out.String()
}

// beside keeps emphasis next to Chinese, Japanese and Korean text. CommonMark
// looks for a space between the punctuation inside a mark and the letters
// outside, which these languages do not write. A comment stands for it.
func beside(mark string, prior, next rune) string {
	if mark == "" || prior < 0x2000 && next < 0x2000 {
		return mark
	}
	switch {
	case punctuation(prior) && letter(next):
		return mark + "<!-- -->"
	case letter(prior) && punctuation(next):
		return "<!-- -->" + mark
	}
	return mark
}

func punctuation(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }
func letter(r rune) bool {
	return r != utf8.RuneError && !unicode.IsSpace(r) && !punctuation(r)
}

// mark opens or closes emphasis and returns what to write for it. At the end
// of the line it can be half of a longer mark, so only a closing one is
// certain there.
func (g *growth) mark(run string, prior, next rune) string {
	written := ""
	for run != "" {
		if last := len(g.open) - 1; last >= 0 && !unicode.IsSpace(prior) && strings.HasPrefix(run, g.open[last]) {
			written, run, g.open = written+g.open[last], run[len(g.open[last]):], g.open[:last]
			continue
		}
		if next == utf8.RuneError {
			break
		}
		mark := run[:min(2, len(run))]
		word := prior < utf8.RuneSelf && letter(prior)
		if unicode.IsSpace(next) || len(mark) == 1 && (word || mark == "~") {
			return written + run
		}
		written, run, g.open = written+mark, run[len(mark):], append(g.open, mark)
	}
	return written
}

// unfinishedLink reads a link whose address has not arrived. Its text is shown
// on its own, and a picture not at all.
func unfinishedLink(source string) (label string, taken int) {
	text, picture := strings.CutPrefix(source, "!")
	if text != "" && text[0] != '[' {
		return "", 0
	}
	end := strings.IndexByte(text, ']')
	switch {
	case end >= 0 && end+1 < len(text) && (text[end+1] != '(' || strings.Contains(text[end+1:], ")")):
		return "", 0
	case picture:
		return "", len(source)
	case end < 0:
		return "", 1
	default:
		return text[1:end], len(source)
	}
}
