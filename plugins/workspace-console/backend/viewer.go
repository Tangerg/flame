package main

import (
	"context"
	"strings"
	"time"

	"charm.land/cvt"
	"github.com/charmbracelet/x/ansi"
)

// drawingInterval keeps a busy program from being drawn more often than a
// client can show.
const drawingInterval = 16 * time.Millisecond

// viewer is a person who watches a terminal of the model and can type in it.
// Leaving it closes nothing.
type viewer struct {
	program *program
	drawn   chan uint64
}

func watch(p *program, width, height int) (*viewer, error) {
	if err := p.resize(width, height); err != nil {
		return nil, err
	}
	return &viewer{program: p, drawn: make(chan uint64, 1)}, nil
}

// stream draws the screen for the client, one change after the other. A client
// that falls behind gets the latest screen instead of everything in between.
func (v *viewer) stream(ctx context.Context, emit func(event) error) {
	var shown drawing
	var sequence uint64
	for {
		running := v.program.running()
		change, changed := v.program.screen.redraw(&shown)
		if change.Data != "" {
			sequence++
			change.Seq = sequence
			if emit(change) != nil || !v.await(ctx, sequence) {
				return
			}
			continue
		}
		if !running {
			_ = emit(event{Type: eventExit, ExitCode: new(v.program.code)})
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-v.program.ended:
			continue
		case <-changed:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(drawingInterval):
		}
	}
}

func (v *viewer) await(ctx context.Context, sequence uint64) bool {
	for {
		select {
		case <-ctx.Done():
			return false
		case drawn := <-v.drawn:
			if drawn == sequence {
				return true
			}
		}
	}
}

func (v *viewer) input(_ context.Context, p packet) (event, error) {
	switch p.Type {
	case packetAck:
		select {
		case v.drawn <- p.Seq:
			return event{}, nil
		default:
			return event{}, errInvalidPacket
		}
	case packetInput:
		return event{}, v.program.interrupt(p.Data)
	case packetResize:
		if !terminalSize(p) {
			return event{}, reject(invalidPacket, "invalid terminal size")
		}
		return event{}, v.program.resize(p.Width, p.Height)
	default:
		return event{}, reject(invalidPacket, "unsupported terminal action")
	}
}

func (v *viewer) close() error { return nil }

// drawing is what another terminal shows of a screen.
type drawing struct {
	started, alternate bool
	era, left          int
	rows               []string
	modes, cursor      string
}

// redraw returns the output that brings a drawing up to date, which asks the
// other terminal nothing. The channel is closed by the next change.
func (s *screen) redraw(shown *drawing) (event, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out strings.Builder
	if !shown.started || shown.era != s.era {
		out.WriteString(ansi.ResetModeAltScreenSaveCursor + ansi.ResetStyle + ansi.EraseEntireScreen + ansi.EraseEntireDisplay)
		*shown = drawing{started: true, era: s.era, left: s.left - min(len(s.history), screenHistory)}
	}
	rows := strings.Split(s.emulator.Render(), "\n")
	for y := range rows {
		rows[y] = strings.TrimRight(rows[y], " ")
	}
	alternate := s.emulator.IsAltScreen()
	if shown.alternate && !alternate {
		out.WriteString(ansi.ResetModeAltScreenSaveCursor)
		shown.alternate, shown.rows = false, nil
	}
	if scrolled := min(s.left-shown.left, len(s.history)); scrolled > 0 && !shown.alternate {
		beneath := rows
		if alternate {
			beneath = make([]string, len(rows))
		}
		scroll(&out, s.history[len(s.history)-scrolled:], beneath)
		shown.left, shown.rows = s.left, beneath
	}
	if alternate && !shown.alternate {
		out.WriteString(ansi.SetModeAltScreenSaveCursor)
		shown.alternate, shown.rows = true, nil
	}
	for y, row := range rows {
		if y >= len(shown.rows) || shown.rows[y] != row {
			out.WriteString(ansi.CursorPosition(1, y+1) + ansi.EraseLineRight + row)
		}
	}
	shown.rows = rows
	if modes := s.clientModes(); modes != shown.modes {
		out.WriteString(modes)
		shown.modes = modes
	}
	if cursor := s.clientCursor(); out.Len() > 0 || cursor != shown.cursor {
		out.WriteString(cursor)
		shown.cursor = cursor
	}
	return event{Type: eventScreen, Data: out.String(), Width: s.emulator.Width(), Height: s.emulator.Height()}, s.changed
}

// scroll writes lines above the rows of the whole screen, so that exactly
// those lines end up in the history of the terminal.
func scroll(out *strings.Builder, lines, rows []string) {
	out.WriteString(ansi.CursorHomePosition)
	for _, line := range lines {
		out.WriteString(ansi.EraseLineRight + line + "\r\n")
	}
	for y, row := range rows {
		if y > 0 {
			out.WriteString("\r\n")
		}
		out.WriteString(ansi.EraseLineRight + row)
	}
}

// clientModes makes the keys and the mouse of a person arrive as the program
// expects them. Moving the mouse over the screen is not reported, because it
// would count as typing.
func (s *screen) clientModes() string {
	var out strings.Builder
	for _, mode := range []ansi.Mode{ansi.ModeCursorKeys, ansi.ModeNumericKeypad, ansi.ModeBracketedPaste, ansi.ModeMouseExtSgr} {
		if s.modes[mode] {
			out.WriteString(ansi.SetMode(mode))
		} else {
			out.WriteString(ansi.ResetMode(mode))
		}
	}
	switch {
	case s.modes[ansi.ModeMouseAnyEvent], s.modes[ansi.ModeMouseButtonEvent]:
		out.WriteString(ansi.SetModeMouseButtonEvent)
	case s.modes[ansi.ModeMouseNormal]:
		out.WriteString(ansi.SetModeMouseNormal)
	case s.modes[ansi.ModeMouseX10]:
		out.WriteString(ansi.SetModeMouseX10)
	default:
		out.WriteString(ansi.ResetModeMouseButtonEvent)
	}
	return out.String()
}

func (s *screen) clientCursor() string {
	if s.emulator.CursorHidden() {
		return ansi.HideCursor
	}
	// The program did not choose a style, so the client shows its own.
	var encoded int
	if style, blink := s.emulator.CursorStyle(); style != cvt.CursorBlock || !blink {
		encoded = 2*int(style) + 1
		if !blink {
			encoded++
		}
	}
	at := s.emulator.CursorPosition()
	return ansi.SetCursorStyle(encoded) + ansi.CursorPosition(at.X+1, at.Y+1) + ansi.ShowCursor
}
