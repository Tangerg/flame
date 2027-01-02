package delivery

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const maxDiffRows = 1_000_000

// The row limit applies to this response, after file selection. The number
// of lines in the unified patch bounds the space for its rows.
func presentDiffRows(patch string, limit int) ([]protocol.DiffRow, error) {
	rows := make([]protocol.DiffRow, 0, min(limit, strings.Count(patch, "\n")))
	var left, right hunkRange
	var last *protocol.DiffRow
	for line := range strings.SplitSeq(patch, "\n") {
		if line == `\ No newline at end of file` {
			if last == nil || last.LeftLine > 0 && left.remaining != 0 || last.RightLine > 0 && right.remaining != 0 {
				return nil, errors.New("diff: newline marker without a terminal code row")
			}
			last.NoNewline = true
			last = nil
			continue
		}
		last = nil
		inHunk := left.remaining != 0 || right.remaining != 0
		if !inHunk && !strings.HasPrefix(line, "@@") {
			continue
		}
		if len(rows) == limit {
			return nil, wireComparisonError(workspace.ErrVCSResultTooLarge)
		}
		if !inHunk {
			var err error
			left, right, err = parseHunkHeader(line)
			if err != nil {
				return nil, err
			}
			rows = append(rows, protocol.DiffRow{Kind: protocol.DiffRowHunk, Text: line})
			continue
		}
		if line == "" {
			return nil, errors.New("diff: incomplete hunk")
		}
		row := protocol.DiffRow{Text: line[1:]}
		switch line[0] {
		case '+':
			row.Kind = protocol.DiffRowAdded
		case '-':
			row.Kind = protocol.DiffRowDeleted
		case ' ':
			row.Kind = protocol.DiffRowContext
		default:
			return nil, errors.New("diff: expected a code row")
		}
		if row.Kind != protocol.DiffRowAdded {
			row.LeftLine = left.advance()
		}
		if row.Kind != protocol.DiffRowDeleted {
			row.RightLine = right.advance()
		}
		if left.remaining < 0 || right.remaining < 0 {
			return nil, errors.New("diff: row exceeds hunk range")
		}
		rows = append(rows, row)
		last = &rows[len(rows)-1]
	}
	if left.remaining != 0 || right.remaining != 0 {
		return nil, errors.New("diff: incomplete hunk")
	}
	return rows, nil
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
	if len(fields) < 4 || fields[0] != "@@" || fields[3] != "@@" ||
		len(fields[1]) < 2 || fields[1][0] != '-' ||
		len(fields[2]) < 2 || fields[2][0] != '+' {
		return left, right, fmt.Errorf("diff: malformed hunk header %q", h)
	}
	left, err = parseHunkRange(fields[1][1:])
	if err != nil {
		return left, right, fmt.Errorf("diff: malformed hunk header %q: %w", h, err)
	}
	right, err = parseHunkRange(fields[2][1:])
	if err != nil {
		return left, right, fmt.Errorf("diff: malformed hunk header %q: %w", h, err)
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
