package main

import (
	"bytes"
	"slices"
)

const (
	recordLimit = 1 << 20
	partSize    = 64 << 10
	// pieceSize bounds what a client has to take in before it can answer.
	pieceSize = 32 << 10
)

// record is what a shell wrote and in which sizes, so that somebody who comes
// back sees what they would have seen all along. The oldest output only remains
// as the screen that it left behind.
type record struct {
	past  *screen
	parts []part
	// first is the number of parts[0], counted from 1.
	first    int
	held     int
	exitCode *int
	// changed is closed by the next change.
	changed chan struct{}
}

type part struct {
	columns, rows int
	output        []byte
}

func newRecord(columns, rows int) *record {
	return &record{parts: []part{{columns: columns, rows: rows}}, first: 1, changed: make(chan struct{})}
}

func (r *record) notify() {
	close(r.changed)
	r.changed = make(chan struct{})
}

func (r *record) last() *part { return &r.parts[len(r.parts)-1] }

func (r *record) add(written []byte) {
	if last := r.last(); len(last.output)+len(written) > partSize {
		at := seam(written)
		last.output = append(last.output, written[:at]...)
		r.parts = append(r.parts, part{columns: last.columns, rows: last.rows})
		r.held += at
		written = written[at:]
	}
	last := r.last()
	last.output = append(last.output, written...)
	r.held += len(written)
	for r.held > recordLimit {
		r.drop()
	}
	r.notify()
}

func (r *record) drop() {
	dropped := r.parts[0]
	if r.past == nil {
		r.past = newScreen(dropped.columns, dropped.rows)
	}
	r.past.resize(dropped.columns, dropped.rows)
	r.past.write(dropped.output)
	r.parts = slices.Delete(r.parts, 0, 1)
	r.first++
	r.held -= len(dropped.output)
}

// seam finds the last place at which output can be cut without leaving the
// beginning of a sequence, a character or a line drawing behind.
func seam(written []byte) int {
	for _, start := range []string{"\x1b(B", "\x1b"} {
		if at := bytes.LastIndex(written, []byte(start)); at >= 0 {
			return at
		}
	}
	if at := bytes.LastIndexByte(written, '\n'); at >= 0 {
		return at + 1
	}
	return len(written)
}

func (r *record) resize(columns, rows int) {
	last := r.last()
	if last.columns == columns && last.rows == rows {
		return
	}
	if len(last.output) == 0 {
		last.columns, last.rows = columns, rows
	} else {
		r.parts = append(r.parts, part{columns: columns, rows: rows})
	}
	r.notify()
}

func (r *record) end(exitCode int) {
	r.exitCode = &exitCode
	r.notify()
}

// point is a position in a record.
type point struct{ part, offset int }

// reader is how much of a record a client has been shown.
type reader struct {
	point
	columns, rows int
	// caughtUp is where the client has seen what was written before it came.
	caughtUp point
	ready    bool
}

// reader returns one that has been shown nothing yet.
func (r *record) reader() reader {
	return reader{caughtUp: point{part: r.first + len(r.parts) - 1, offset: len(r.last().output)}}
}

// read returns what to tell a client next. Without an event, the channel is
// closed by the next change. A client that fell too far behind starts over.
func (r *record) read(by *reader) (event, <-chan struct{}) {
	if by.part < r.first {
		if by.part > 0 {
			*by = r.reader()
		}
		start := output(r.parts[0].columns, r.parts[0].rows, nil)
		if r.past != nil {
			start = r.past.state()
		}
		start.Start = true
		by.part, by.columns, by.rows = r.first, start.Width, start.Height
		return start, nil
	}
	shown := &r.parts[by.part-r.first]
	for by.offset == len(shown.output) && by.part < r.first+len(r.parts)-1 && (by.ready || by.part < by.caughtUp.part) {
		by.point = point{part: by.part + 1}
		shown = &r.parts[by.part-r.first]
	}
	end := len(shown.output)
	if !by.ready && by.part == by.caughtUp.part {
		end = by.caughtUp.offset
	}
	piece := shown.output[by.offset:min(by.offset+pieceSize, end)]
	switch {
	case len(piece) > 0 || by.columns != shown.columns || by.rows != shown.rows:
		by.offset += len(piece)
		by.columns, by.rows = shown.columns, shown.rows
		return output(shown.columns, shown.rows, piece), nil
	case !by.ready:
		by.ready = true
		return event{Type: eventReady}, nil
	case r.exitCode != nil:
		return event{Type: eventExit, ExitCode: r.exitCode}, nil
	default:
		return event{}, r.changed
	}
}

func (r *record) close() error {
	if r.past == nil {
		return nil
	}
	return r.past.close()
}
