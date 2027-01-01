package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"charm.land/cvt"
	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	"github.com/charmbracelet/x/ansi"
)

const (
	// shownWindow is how many pieces of output a client can get before it has
	// shown the first of them.
	shownWindow = 8
	// namedAfter is how long a command runs before its shell goes by its name.
	namedAfter = 500 * time.Millisecond
)

// shell is a terminal of the person. It belongs to a session and runs on while
// nobody looks at it.
type shell struct {
	identity
	number int
	// news tells that what describe returns has changed.
	news chan struct{}
	// over is closed once nobody needs the shell any more.
	over chan struct{}

	mu sync.Mutex
	// Both are nil until the first client comes with the size of its window.
	process *process
	record  *record
	profile string
	// views are in the order in which they claimed the shell. The last one has
	// the size that it wants, types, and answers what programs ask.
	views []*shellView
	// used tells that somebody typed in the shell or shared it.
	used, shared bool
	// running is the command that the shell goes by. naming waits to set it.
	running string
	naming  *time.Timer
}

func newShell(identity identity, number int) *shell {
	return &shell{identity: identity, number: number, news: make(chan struct{}, 1), over: make(chan struct{})}
}

func (s *shell) describe() contract.Shell {
	s.mu.Lock()
	defer s.mu.Unlock()
	return contract.Shell{
		ID: s.id, SessionID: s.session, Number: s.number, Directory: s.directory,
		Running: s.running, Shared: s.shared, OpenedAt: s.opened.UTC(),
	}
}

func (s *shell) tell() {
	select {
	case s.news <- struct{}{}:
	default:
	}
}

func (s *shell) show(columns, rows int) (surface, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isOver() {
		return nil, reject(surfaceUnavailable, "this terminal is closed")
	}
	if s.process == nil {
		if err := s.start(columns, rows); err != nil {
			return nil, err
		}
	}
	v := &shellView{shell: s, shown: make(chan uint64, shownWindow)}
	if err := s.claim(v, columns, rows); err != nil {
		s.forget(v)
		return nil, err
	}
	v.by = s.record.reader()
	return v, nil
}

func (s *shell) start(columns, rows int) error {
	cmd, profile, err := shellCommand(s.directory)
	if err != nil {
		return err
	}
	s.record = newRecord(columns, rows)
	running, err := startProcess(cmd, columns, rows, s.receive)
	if err != nil {
		return errors.Join(err, os.RemoveAll(profile))
	}
	s.process, s.profile = running, profile
	s.follow(running.screen.emulator)
	go func() {
		<-running.ended
		s.mu.Lock()
		defer s.mu.Unlock()
		s.record.end(running.code)
		// One in which nobody typed tells why there is no shell.
		if s.used {
			s.finish()
		}
	}()
	return nil
}

func (s *shell) receive(p *process, written []byte) {
	s.mu.Lock()
	s.record.add(written)
	answers := p.screen.write(written)
	if len(s.views) > 0 {
		answers = nil
	}
	s.mu.Unlock()
	_ = p.write(answers, answerPatience)
}

// follow reads the marks with which the shell tells of its commands. Programs
// can write them too, so they are good for nothing but a name.
func (s *shell) follow(emulator *cvt.Emulator) {
	var command string
	emulator.RegisterOscHandler(633, func(mark []byte) bool {
		if name, told := bytes.CutPrefix(mark, []byte("633;E;")); told && utf8.Valid(name) {
			command = string(name)
		}
		return false
	})
	emulator.RegisterOscHandler(133, func(mark []byte) bool {
		switch {
		case bytes.HasPrefix(mark, []byte("133;C")):
			s.begin(command)
		case bytes.HasPrefix(mark, []byte("133;D")):
			s.rest()
			command = ""
		}
		return false
	})
}

// begin and rest need the lock.
func (s *shell) begin(command string) {
	var naming *time.Timer
	naming = time.AfterFunc(namedAfter, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.naming == naming && command != "" {
			s.running = command
			s.tell()
		}
	})
	s.naming = naming
}

func (s *shell) rest() {
	if s.naming != nil {
		s.naming.Stop()
		s.naming = nil
	}
	if s.running != "" {
		s.running = ""
		s.tell()
	}
}

func (s *shell) claim(v *shellView, columns, rows int) error {
	s.forget(v)
	s.views = append(s.views, v)
	v.columns, v.rows = columns, rows
	return s.fit()
}

func (s *shell) forget(v *shellView) {
	s.views = slices.DeleteFunc(s.views, func(other *shellView) bool { return other == v })
}

// fit gives the shell the size that the last view wants.
func (s *shell) fit() error {
	v := s.views[len(s.views)-1]
	if s.process.running() {
		s.record.resize(v.columns, v.rows)
	}
	return s.process.resize(v.columns, v.rows)
}

func (s *shell) enter(v *shellView, input string) error {
	s.mu.Lock()
	held := s.views[len(s.views)-1] == v && s.process.running()
	// Terminals answer programs with other sequences on their own.
	typed := !strings.HasPrefix(input, "\x1b") || strings.HasPrefix(input, ansi.BracketedPasteStart)
	s.used = s.used || held && typed
	s.mu.Unlock()
	if !held {
		return nil
	}
	return s.process.write([]byte(input), inputPatience)
}

func (s *shell) share(enabled bool) event {
	s.mu.Lock()
	if s.shared != enabled {
		s.tell()
	}
	s.shared, s.used = enabled, s.used || enabled
	s.mu.Unlock()
	if !enabled {
		return event{Type: eventShared}
	}
	return event{Type: eventShared, Reference: s.id}
}

func (s *shell) leave(v *shellView) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forget(v)
	if len(s.views) == 0 {
		if !s.used && s.process.running() {
			s.finish()
		}
		return
	}
	if err := s.fit(); err != nil {
		slog.Warn("workspace console: resize a terminal", "error", err)
	}
}

// finish and isOver need the lock.
func (s *shell) finish() {
	if !s.isOver() {
		close(s.over)
	}
}

func (s *shell) isOver() bool {
	select {
	case <-s.over:
		return true
	default:
		return false
	}
}

// sharedProcess is what the agent may look at, if anything.
func (s *shell) sharedProcess() *process {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.shared {
		return nil
	}
	return s.process
}

func (s *shell) busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.process != nil && s.process.running() && !s.process.foreground()
}

func (s *shell) close() error {
	s.mu.Lock()
	s.finish()
	running := s.process
	s.mu.Unlock()
	if running == nil {
		return nil
	}
	err := running.close()
	<-running.ended
	err = errors.Join(err, os.RemoveAll(s.profile))
	s.mu.Lock()
	defer s.mu.Unlock()
	return errors.Join(err, s.record.close())
}

// shellView shows a shell to one client.
type shellView struct {
	shell         *shell
	columns, rows int
	by            reader
	shown         chan uint64
}

func (v *shellView) stream(ctx context.Context, emit func(event) error) {
	var sent, shown uint64
	for {
		var next event
		var changed <-chan struct{}
		if sent-shown < shownWindow {
			v.shell.mu.Lock()
			next, changed = v.shell.record.read(&v.by)
			v.shell.mu.Unlock()
		}
		if next.Type == eventOutput {
			sent++
			next.Seq = sent
		}
		if next.Type != "" {
			if emit(next) != nil || next.Type == eventExit {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case seq := <-v.shown:
			shown = min(seq, sent)
		case <-changed:
		}
	}
}

func (v *shellView) input(_ context.Context, p packet) (event, error) {
	switch p.Type {
	case packetAck:
		select {
		case v.shown <- p.Seq:
			return event{}, nil
		default:
			return event{}, errInvalidPacket
		}
	case packetInput:
		return event{}, v.shell.enter(v, p.Data)
	case packetResize:
		if !terminalSize(p) {
			return event{}, reject(invalidPacket, "invalid terminal size")
		}
		v.shell.mu.Lock()
		defer v.shell.mu.Unlock()
		return event{}, v.shell.claim(v, p.Width, p.Height)
	case packetShare:
		return v.shell.share(p.Enabled), nil
	default:
		return event{}, reject(invalidPacket, "unsupported terminal action")
	}
}

func (v *shellView) close() error {
	v.shell.leave(v)
	return nil
}

func terminalSize(p packet) bool {
	return p.Width > 0 && p.Width <= 500 && p.Height > 0 && p.Height <= 300
}
