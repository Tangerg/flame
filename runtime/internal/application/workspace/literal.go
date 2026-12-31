package workspace

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// LineSearch returns one-based rune columns with an exclusive end,
// or (0, 0) when the line has no match.
type LineSearch func(line []byte) (start, end int)

func LiteralSearch(query string, caseSensitive bool) LineSearch {
	if !caseSensitive {
		first := strings.IndexFunc(query, func(r rune) bool { return unicode.SimpleFold(r) != r })
		if first >= 0 {
			return foldedSearch(query, []byte(query[:first]))
		}
	}
	text := []byte(query)
	width := utf8.RuneCount(text)
	return func(line []byte) (int, int) {
		at := bytes.Index(line, text)
		if at < 0 {
			return 0, 0
		}
		start := utf8.RuneCount(line[:at]) + 1
		return start, start + width
	}
}

func foldedSearch(query string, fixed []byte) LineSearch {
	// KMP compares folded runes without copying each line or rescanning
	// repeated prefixes. One folded rune still occupies one source column.
	pattern := []rune(query)
	for i, r := range pattern {
		pattern[i] = foldedRune(r)
	}
	prefix := make([]int, len(pattern))
	advance := func(count int, r rune) int {
		for count > 0 && pattern[count] != r {
			count = prefix[count-1]
		}
		if pattern[count] == r {
			count++
		}
		return count
	}
	for i := 1; i < len(pattern); i++ {
		prefix[i] = advance(prefix[i-1], pattern[i])
	}
	return func(line []byte) (int, int) {
		// Any uncased prefix must occur verbatim.
		i := bytes.Index(line, fixed)
		if i < 0 {
			return 0, 0
		}
		matched, column := 0, 1+utf8.RuneCount(line[:i])
		line = line[i:]
		for len(line) > 0 {
			r, n := utf8.DecodeRune(line)
			line = line[n:]
			column++
			matched = advance(matched, foldedRune(r))
			if matched == len(pattern) {
				return column - matched, column
			}
		}
		return 0, 0
	}
}

func foldedRune(r rune) rune {
	for {
		next := unicode.SimpleFold(r)
		if next <= r {
			return next
		}
		r = next
	}
}
