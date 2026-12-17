package terminal

import (
	"errors"
	"strings"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/text"
)

// The log has no screen geometry. Progress displays can revisit existing
// rows, but cursor movement alone must never allocate rows or columns.
type shellLog struct {
	scan     ansi.Scanner
	decoder  text.Decoder
	lines    []text.Line
	row      int
	returned bool
}

func (l *shellLog) append(chunk string, final bool) {
	err := l.scan.Feed(chunk, func(p ansi.Piece) error {
		switch p.Kind {
		case ansi.Plain:
			l.feed(p.Raw)
			l.returned = strings.HasSuffix(p.Raw, "\r")
		case ansi.Control:
			if p.Intermediates == "" {
				l.control(p)
			}
		case ansi.String:
			if command, _, ok := p.OSC(); ok && command == ansi.OSCHyperlink {
				l.feed(p.Raw)
			}
		}
		return nil
	})
	// Scanner discards overlong escapes through their terminator.
	if err != nil && !errors.Is(err, ansi.ErrSequenceTooLong) {
		panic(err)
	}
	if final {
		if tail := l.scan.Pending(); tail != "" && tail[0] != ansi.Escape {
			l.feed(tail)
		}
		l.scan.Reset()
		l.finishRow()
	} else if open := l.decoder.Open(); len(open) != 0 {
		l.put(open)
	}
}

func (l *shellLog) feed(chunk string) {
	lines, err := l.decoder.Feed(chunk)
	if err != nil {
		panic(err) // The decoder has no line limits and cannot refuse input.
	}
	for _, line := range lines {
		l.put(line)
		l.row++
	}
}

func (l *shellLog) finishRow() {
	lines, err := l.decoder.Flush()
	if err != nil {
		panic(err)
	}
	if len(lines) != 0 {
		l.put(lines[0])
	}
}

func (l *shellLog) put(line text.Line) {
	if l.row == len(l.lines) {
		l.lines = append(l.lines, line)
	} else {
		l.lines[l.row] = line
	}
}

func (l *shellLog) control(p ansi.Piece) {
	fn := ansi.Function(p.Final)
	if fn == ansi.SGR {
		l.feed(p.Raw)
		return
	}
	ps := ansi.Parse(p.Parameters)
	if ps.Marker() != 0 || !ps.Valid() || ps.Len() > 1 || ps.Group(0).Len() > 1 {
		return
	}
	n := ps.At(0)
	switch fn {
	case ansi.CUU, ansi.CUD:
		l.finishRow()
		step := max(n, 1)
		if fn == ansi.CUU {
			step = -step
		}
		l.row = min(max(l.row+step, 0), len(l.lines))
		l.returned = true
	case ansi.CHA:
		if n <= 1 {
			l.feed("\r")
			l.returned = true
		}
	case ansi.EL:
		if n == 2 || n == 0 && l.returned {
			l.finishRow()
			if l.row < len(l.lines) {
				l.lines[l.row] = nil
			}
		}
	}
}

func (l *shellLog) snapshot() []text.Line {
	if l == nil {
		return nil
	}
	return l.lines
}

func (l *shellLog) plainText() string {
	var output strings.Builder
	for i, line := range l.lines {
		if i > 0 {
			output.WriteByte('\n')
		}
		output.WriteString(line.String())
	}
	return strings.TrimRight(output.String(), "\n")
}
