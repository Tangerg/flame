package main

import (
	"cmp"
	"slices"
	"strings"

	"charm.land/cvt"
	"github.com/charmbracelet/x/ansi"
)

// drawing is what another terminal shows of a screen.
type drawing struct {
	started, alternate bool
	era, left          int
	rows               []string
	modes, cursor      string
}

// covered is a screen that is out of sight.
type covered struct {
	rows   []string
	cursor string
}

// redraw returns the output that brings a drawing up to date, if there is any.
// It asks the other terminal nothing. The channel is closed by the next change.
func (s *screen) redraw(shown *drawing) (event, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	drawn := s.draw(shown)
	if modes := s.clientModes(); modes != shown.modes {
		drawn += modes
		shown.modes = modes
	}
	if cursor := s.clientCursor(); drawn != "" || cursor != shown.cursor {
		drawn += cursor
		shown.cursor = cursor
	}
	if drawn == "" {
		return event{}, s.changed
	}
	return output(s.emulator.Width(), s.emulator.Height(), []byte(drawn)), s.changed
}

// state returns the output after which an empty terminal shows the same and
// goes on with what follows as this one would.
func (s *screen) state() event {
	s.mu.Lock()
	defer s.mu.Unlock()
	drawn := s.draw(&drawing{})
	var on, off []ansi.Mode
	for mode, set := range s.modes {
		switch mode {
		case ansi.ModeAltScreen, ansi.ModeAltScreenSaveCursor, ansi.ModeSaveCursor, ansi.ModeTextCursorEnable, ansi.ModeSynchronizedOutput:
			continue
		}
		if set {
			on = append(on, mode)
		} else {
			off = append(off, mode)
		}
	}
	// A program that turns on several ways to report the mouse gets the last.
	slices.SortFunc(on, func(a, b ansi.Mode) int { return cmp.Compare(a.Mode(), b.Mode()) })
	drawn += ansi.ResetMode(off...) + ansi.SetMode(on...) + s.setting("r") + s.clientCursor() + s.setting("m")
	return output(s.emulator.Width(), s.emulator.Height(), []byte(drawn))
}

// setting asks the emulator for the sequence that would bring a setting to
// where it is.
func (s *screen) setting(name string) string {
	_, _ = s.emulator.WriteString("\x1bP$q" + name + "\x1b\\")
	sequence, known := strings.CutPrefix(string(s.sent()), "\x1bP1$r")
	if !known {
		return ""
	}
	return "\x1b[" + strings.TrimSuffix(sequence, "\x1b\\")
}

func (s *screen) rows() []string {
	rows := strings.Split(s.emulator.Render(), "\n")
	for y := range rows {
		rows[y] = strings.TrimRight(rows[y], " ")
	}
	return rows
}

// draw returns what changed of the lines.
func (s *screen) draw(shown *drawing) string {
	var out strings.Builder
	if !shown.started || shown.era != s.era {
		out.WriteString(ansi.ResetModeAltScreenSaveCursor + ansi.ResetStyle + ansi.EraseEntireScreen + ansi.EraseEntireDisplay)
		*shown = drawing{started: true, era: s.era, left: s.left - min(len(s.history), screenHistory)}
	}
	rows, alternate := s.rows(), s.emulator.IsAltScreen()
	if shown.alternate && !alternate {
		out.WriteString(ansi.ResetModeAltScreenSaveCursor)
		shown.alternate, shown.rows = false, nil
	}
	if scrolled := min(s.left-shown.left, len(s.history)); !shown.alternate && (scrolled > 0 || alternate) {
		beneath := rows
		if alternate {
			beneath = make([]string, len(rows))
			copy(beneath, s.under.rows)
		}
		scroll(&out, s.history[len(s.history)-scrolled:], beneath)
		shown.left, shown.rows = s.left, beneath
	}
	if alternate && !shown.alternate {
		out.WriteString(s.under.cursor + ansi.SetModeAltScreenSaveCursor)
		shown.alternate, shown.rows = true, nil
	}
	for y, row := range rows {
		if y >= len(shown.rows) || shown.rows[y] != row {
			out.WriteString(ansi.CursorPosition(1, y+1) + ansi.EraseLineRight + row)
		}
	}
	shown.rows = rows
	return out.String()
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
