package git

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
)

func parseUnifiedDiff(summary comparisonSummary, budget diff.Budget) ([]diff.File, error) {
	if summary.truncated {
		return nil, ErrResultTooLarge
	}
	files := make([]diff.File, 0, len(summary.files))
	remaining := summary.patch
	for _, change := range summary.files {
		patch, rest, err := nextFilePatch(remaining, change.typeChanged)
		if err != nil {
			return nil, err
		}
		remaining = rest
		file := diff.File{Change: change.Change}
		if !utf8.Valid(patch) {
			file.NonUTF8Patch = true
		} else if !file.Binary {
			parser := patchRowReader{limit: budget.Rows}
			complete, err := parser.read(patch)
			if err != nil {
				return nil, err
			}
			if !complete {
				return nil, ErrResultTooLarge
			}
			file.Rows = parser.rows
			file.Patch = string(patch)
			budget.Rows -= parser.count
		}
		files = append(files, file)
	}
	if len(remaining) > 0 {
		return nil, fmt.Errorf("git: patch contains an unreported file")
	}
	return files, nil
}

func nextFilePatch(patch []byte, typeChanged bool) (file, remaining []byte, err error) {
	remaining = patch
	fragments := 1
	// Git emits a type change as a deletion followed by an addition.
	if typeChanged {
		fragments++
	}
	for range fragments {
		if !bytes.HasPrefix(remaining, []byte(diffFileHeader)) {
			return nil, nil, fmt.Errorf("git: patch omitted a reported file fragment")
		}
		separator := bytes.Index(remaining, []byte("\n"+diffFileHeader))
		if separator < 0 {
			remaining = nil
		} else {
			remaining = remaining[separator+1:]
		}
	}
	return patch[:len(patch)-len(remaining)], remaining, nil
}

const (
	diffFileHeader  = "diff --git "
	hunkHeader      = "@@"
	noNewlineMarker = `\ No newline at end of file`
)

const (
	addedRowMarker   = '+'
	deletedRowMarker = '-'
	contextRowMarker = ' '
)

type patchRowReader struct {
	limit   int
	count   int
	rows    []diff.Row
	left    hunkRange
	right   hunkRange
	lastRow *diff.Row
}

func (parser *patchRowReader) read(patch []byte) (bool, error) {
	for line := range bytes.SplitSeq(patch, []byte{'\n'}) {
		stop, err := parser.consume(line)
		if err != nil || stop {
			return false, err
		}
	}
	if parser.left.remaining != 0 || parser.right.remaining != 0 {
		return false, fmt.Errorf("git: incomplete diff hunk")
	}
	return true, nil
}

func (parser *patchRowReader) consume(encoded []byte) (bool, error) {
	if string(encoded) == noNewlineMarker {
		return false, parser.markNoNewline()
	}
	if parser.left.remaining > 0 || parser.right.remaining > 0 {
		return parser.appendRow(encoded)
	}
	line := string(encoded)
	if strings.HasPrefix(line, diffFileHeader) {
		parser.lastRow = nil
	}
	if strings.HasPrefix(line, hunkHeader) {
		return parser.appendHunk(line)
	}
	return false, nil
}

func (parser *patchRowReader) markNoNewline() error {
	if parser.lastRow == nil {
		return fmt.Errorf("git: newline marker without a code row")
	}
	row := parser.lastRow
	if row.Type == diff.RowHunk || row.NoNewline ||
		row.LeftLine > 0 && parser.left.remaining != 0 || row.RightLine > 0 && parser.right.remaining != 0 {
		return fmt.Errorf("git: newline marker without a terminal code row")
	}
	row.NoNewline = true
	return nil
}

func (parser *patchRowReader) appendHunk(line string) (bool, error) {
	if parser.count >= parser.limit {
		return true, nil
	}
	left, right, err := parseHunkHeader(line)
	if err != nil {
		return false, err
	}
	parser.left = left
	parser.right = right
	parser.recordRow(diff.Row{Type: diff.RowHunk, Text: line})
	return false, nil
}

func (parser *patchRowReader) appendRow(line []byte) (bool, error) {
	if len(line) == 0 {
		return false, fmt.Errorf("git: incomplete diff hunk")
	}
	rowType, left, right := codeRowSides(line[0])
	if !left && !right || left && parser.left.remaining == 0 || right && parser.right.remaining == 0 {
		return false, fmt.Errorf("git: row exceeds diff hunk range: %q", line)
	}
	if parser.count >= parser.limit {
		return true, nil
	}
	row := diff.Row{Type: rowType}
	row.Text = string(line[1:])
	if left {
		row.LeftLine = parser.left.advance()
	}
	if right {
		row.RightLine = parser.right.advance()
	}
	parser.recordRow(row)
	return false, nil
}

func codeRowSides(marker byte) (rowType diff.RowType, left, right bool) {
	switch marker {
	case addedRowMarker:
		return diff.RowAdded, false, true
	case deletedRowMarker:
		return diff.RowDeleted, true, false
	case contextRowMarker:
		return diff.RowContext, true, true
	default:
		return "", false, false
	}
}

func (parser *patchRowReader) recordRow(row diff.Row) {
	parser.count++
	parser.rows = append(parser.rows, row)
	parser.lastRow = &parser.rows[len(parser.rows)-1]
}

type hunkRange struct {
	line      int
	remaining int
}

func (r *hunkRange) advance() int {
	line := r.line
	r.line++
	r.remaining--
	return line
}

func parseHunkHeader(h string) (left, right hunkRange, err error) {
	fields := strings.Fields(h)
	if len(fields) < 4 || fields[0] != hunkHeader || fields[3] != hunkHeader ||
		len(fields[1]) < 2 || fields[1][0] != '-' ||
		len(fields[2]) < 2 || fields[2][0] != '+' {
		return left, right, fmt.Errorf("git: malformed hunk header %q", h)
	}
	left, err = parseHunkRange(fields[1][1:])
	if err != nil {
		return left, right, fmt.Errorf("git: malformed hunk header %q: %w", h, err)
	}
	right, err = parseHunkRange(fields[2][1:])
	if err != nil {
		return left, right, fmt.Errorf("git: malformed hunk header %q: %w", h, err)
	}
	return left, right, nil
}

func parseHunkRange(value string) (hunkRange, error) {
	start, count, explicit := strings.Cut(value, ",")
	line, err := strconv.Atoi(start)
	if err != nil || line < 0 {
		return hunkRange{}, fmt.Errorf("invalid line number %q", start)
	}
	remaining := 1
	if explicit {
		remaining, err = strconv.Atoi(count)
		if err != nil || remaining < 0 {
			return hunkRange{}, fmt.Errorf("invalid line count %q", count)
		}
	}
	return hunkRange{line: line, remaining: remaining}, nil
}
