package main

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

const (
	// screenHistory is how many of the lines that scrolled off can still be read.
	screenHistory = 1000
	// writtenLimit bounds the output in which a reader can look for a text.
	writtenLimit = 64 << 10
	// stillness is how long a program pauses before its screen counts as complete.
	stillness = 300 * time.Millisecond
)

// screen is what a terminal shows of the output of its program.
type screen struct {
	mu       sync.Mutex
	emulator *cvt.Emulator
	answers  []byte

	history []string
	// left counts the lines that ever scrolled off. The lines of an earlier era
	// are no longer where they were.
	left, era int
	// modes are those that the program turned on or off.
	modes map[ansi.Mode]bool
	// under is the main screen while the alternate one covers it.
	under covered

	// written is the output since the model last typed, and known is the version
	// of the screen that it last read or typed on.
	written        []byte
	known, version uint64
	changedAt      time.Time
	// changed is closed by the next change.
	changed chan struct{}
}

func newScreen(columns, rows int) *screen {
	s := &screen{emulator: cvt.NewEmulator(columns, rows), modes: make(map[ansi.Mode]bool), changed: make(chan struct{})}
	s.emulator.Scrollback().SetSink(func(line uv.Line) {
		if len(s.history) == 2*screenHistory {
			s.history = append(s.history[:0], s.history[screenHistory:]...)
		}
		s.history = append(s.history, line.Render())
		s.left++
	})
	s.emulator.SetCallbacks(cvt.Callbacks{
		EnableMode:  func(mode ansi.Mode) { s.modes[mode] = true },
		DisableMode: func(mode ansi.Mode) { s.modes[mode] = false },
	})
	s.emulator.RegisterCsiHandler(ansi.Command('?', 0, 'h'), func(params ansi.Params) bool {
		for i := range params {
			mode, _, _ := params.Param(i, 0)
			// Once it has switched, the emulator shows nothing of the main screen.
			if alternate := mode == ansi.ModeAltScreen.Mode() || mode == ansi.ModeAltScreenSaveCursor.Mode(); alternate && !s.emulator.IsAltScreen() {
				s.under = covered{rows: s.rows(), cursor: s.clientCursor()}
			}
		}
		return false
	})
	s.emulator.RegisterCsiHandler('J', func(params ansi.Params) bool {
		if erased, _, _ := params.Param(0, 0); erased == 3 {
			s.history = nil
			s.era++
		}
		return false
	})
	go func() {
		data := make([]byte, 1024)
		for {
			n, err := s.emulator.Read(data)
			// An empty write means that sent is about to take answers.
			if n > 0 {
				s.answers = append(s.answers, data[:n]...)
			}
			if err != nil {
				return
			}
		}
	}()
	return s
}

// sent takes what the emulator sends to the program. Its pipe has no buffer, so
// the empty write ends once everything before it has been collected.
func (s *screen) sent() []byte {
	if _, err := s.emulator.InputPipe().Write(nil); err != nil {
		return nil
	}
	answers := s.answers
	s.answers = nil
	return answers
}

func (s *screen) notify() {
	s.version++
	s.changedAt = time.Now()
	close(s.changed)
	s.changed = make(chan struct{})
}

// write shows output and returns what a terminal answers to it.
func (s *screen) write(output []byte) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.emulator.Write(output)
	s.written = append(s.written, output...)
	if over := len(s.written) - writtenLimit; over > 0 {
		s.written = append(s.written[:0], s.written[over:]...)
	}
	s.notify()
	return s.sent()
}

func (s *screen) resize(columns, rows int) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.emulator.Width() == columns && s.emulator.Height() == rows {
		return nil
	}
	s.emulator.Resize(columns, rows)
	s.under = covered{}
	s.era++
	s.notify()
	return s.sent()
}

// encode returns what a terminal sends for text and the keys after it. Several
// lines of text are a paste.
func (s *screen) encode(text string, keys []string) ([][]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	line, entered := strings.CutSuffix(text, "\n")
	if strings.Contains(line, "\n") {
		s.emulator.Paste(strings.ReplaceAll(line, "\n", "\r"))
	} else {
		s.emulator.SendText(line)
	}
	if entered {
		s.emulator.SendKey(cvt.KeyPressEvent{Code: cvt.KeyEnter})
	}
	input := [][]byte{s.sent()}
	for _, name := range keys {
		key, known := parseKey(name)
		if known {
			s.emulator.SendKey(key)
		}
		sent := s.sent()
		if len(sent) == 0 {
			return nil, refused("a terminal has no key " + strconv.Quote(name))
		}
		input = append(input, sent)
	}
	s.written, s.known = nil, s.version
	return input, nil
}

func (s *screen) close() error { return s.emulator.Close() }

type position struct {
	Row    int `json:"row"`
	Column int `json:"column"`
}

// reading is the plain text of a screen.
type reading struct {
	text   string
	cursor *position
	// above counts the lines that scrolled off and can still be read.
	above   int
	history string
}

func (s *screen) read(historyLines int) reading {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known = s.version
	r := reading{text: strings.TrimRight(s.emulator.String(), "\n"), above: min(len(s.history), screenHistory)}
	if !s.emulator.CursorHidden() {
		at := s.emulator.CursorPosition()
		r.cursor = &position{Row: at.Y + 1, Column: at.X + 1}
	}
	lines := s.history[len(s.history)-min(historyLines, r.above):]
	plain := make([]string, len(lines))
	for i, line := range lines {
		plain[i] = strings.TrimRight(ansi.Strip(line), " ")
	}
	r.history = strings.Join(plain, "\n")
	return r
}

// pause is how long the model waits for a program.
type pause struct {
	// until is a text that the program writes when it is ready.
	until string
	// Without until, the program has idle to show anything new at all.
	idle, limit time.Duration
}

// wait returns once the program has shown something new and its screen came to
// rest, or when the limit has passed.
func (s *screen) wait(ctx context.Context, ended <-chan struct{}, p pause) {
	started := time.Now()
	limit := started.Add(p.limit)
	timer := time.NewTimer(p.limit)
	defer timer.Stop()
	found := false
	for {
		s.mu.Lock()
		changed, rest := s.changed, s.changedAt.Add(stillness)
		if s.modes[ansi.ModeSynchronizedOutput] {
			rest = s.changedAt.Add(cvt.SyncTimeout)
		}
		if p.until != "" && !found && strings.Contains(ansi.Strip(string(s.written)), p.until) {
			found = true
			// A program that keeps writing never comes to rest.
			limit = earlier(limit, time.Now().Add(time.Second))
		}
		next := limit
		switch {
		case found:
			next = earlier(limit, rest)
		case p.until != "":
		case s.version > s.known && (time.Now().Before(rest) || !s.blank()):
			next = earlier(limit, rest)
		default:
			next = earlier(limit, started.Add(p.idle))
		}
		s.mu.Unlock()
		if !time.Now().Before(next) {
			return
		}
		timer.Reset(time.Until(next))
		select {
		case <-ctx.Done():
			return
		case <-ended:
			return
		case <-timer.C:
		case <-changed:
		}
	}
}

// blank tells that a program has cleared its screen and shows nothing yet.
func (s *screen) blank() bool { return strings.TrimSpace(s.emulator.String()) == "" }

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
