package git

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
)

func parseUnifiedDiff(changes []comparisonFile, budget diff.Budget) ([]diff.File, error) {
	files := make([]diff.File, 0, len(changes))
	for _, change := range changes {
		patch := strings.Join(change.Fragments, "")
		file := diff.File{Change: change.Change}
		if !utf8.ValidString(patch) {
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
			file.Patch = patch
			budget.Rows -= parser.count
		}
		files = append(files, file)
	}
	return files, nil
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

func (r *patchRowReader) read(patch string) (bool, error) {
	for line := range strings.SplitSeq(patch, "\n") {
		stop, err := r.consume(line)
		if err != nil || stop {
			return false, err
		}
	}
	if r.left.remaining != 0 || r.right.remaining != 0 {
		return false, errors.New("git: incomplete diff hunk")
	}
	return true, nil
}

func (r *patchRowReader) consume(line string) (bool, error) {
	if line == noNewlineMarker {
		return false, r.markNoNewline()
	}
	if r.left.remaining > 0 || r.right.remaining > 0 {
		return r.appendRow(line)
	}
	if strings.HasPrefix(line, diffFileHeader) {
		r.lastRow = nil
	}
	if strings.HasPrefix(line, hunkHeader) {
		return r.appendHunk(line)
	}
	return false, nil
}

func (r *patchRowReader) markNoNewline() error {
	if r.lastRow == nil {
		return errors.New("git: newline marker without a code row")
	}
	row := r.lastRow
	if row.Type == diff.RowHunk || row.NoNewline ||
		row.LeftLine > 0 && r.left.remaining != 0 || row.RightLine > 0 && r.right.remaining != 0 {
		return errors.New("git: newline marker without a terminal code row")
	}
	row.NoNewline = true
	return nil
}

func (r *patchRowReader) appendHunk(line string) (bool, error) {
	if r.count >= r.limit {
		return true, nil
	}
	left, right, err := parseHunkHeader(line)
	if err != nil {
		return false, err
	}
	r.left = left
	r.right = right
	r.recordRow(diff.Row{Type: diff.RowHunk, Text: line})
	return false, nil
}

func (r *patchRowReader) appendRow(line string) (bool, error) {
	if len(line) == 0 {
		return false, errors.New("git: incomplete diff hunk")
	}
	rowType, left, right := codeRowSides(line[0])
	if !left && !right || left && r.left.remaining == 0 || right && r.right.remaining == 0 {
		return false, fmt.Errorf("git: row exceeds diff hunk range: %q", line)
	}
	if r.count >= r.limit {
		return true, nil
	}
	row := diff.Row{Type: rowType}
	row.Text = line[1:]
	if left {
		row.LeftLine = r.left.advance()
	}
	if right {
		row.RightLine = r.right.advance()
	}
	r.recordRow(row)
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

func (r *patchRowReader) recordRow(row diff.Row) {
	r.count++
	r.rows = append(r.rows, row)
	r.lastRow = &r.rows[len(r.rows)-1]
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
