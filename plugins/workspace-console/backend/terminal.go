package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const terminalHistory = 24 << 10

// Limit the amount of data xterm can have queued for parsing. A disconnected
// client can resume with its buffer and receive the unacknowledged suffix.
const terminalWindow = 32

type terminal struct {
	profile  string
	device   *os.File
	cmd      *exec.Cmd
	exited   chan struct{}
	wait     error
	stop     sync.Once
	err      error
	mu       sync.Mutex
	recent   []byte
	output   chan event
	done     chan struct{}
	drained  chan struct{}
	acks     chan uint64
	pending  []event
	sequence uint64
}

func childEnvironment() []string {
	env := make([]string, 0, 12)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch {
		case name == "HOME", name == "USER", name == "LOGNAME", name == "SHELL", name == "PATH",
			name == "LANG", name == "TMPDIR", strings.HasPrefix(name, "LC_"):
			env = append(env, entry)
		}
	}
	return env
}

func openTerminal(directory string, first packet) (*terminal, error) {
	shell := os.Getenv("SHELL")
	if !filepath.IsAbs(shell) {
		// Desktop services need not inherit SHELL from a login session.
		shell = "/bin/sh"
		if runtime.GOOS == "darwin" {
			shell = "/bin/zsh"
		} else if _, err := os.Stat("/bin/bash"); err == nil {
			shell = "/bin/bash"
		}
	}
	cmd, profile, err := shellCommand(shell, directory)
	if err != nil {
		return nil, err
	}
	device, err := startPTY(cmd, uint16(first.Width), uint16(first.Height))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start terminal: %w", err), os.RemoveAll(profile))
	}
	t := &terminal{
		profile: profile, device: device, cmd: cmd,
		exited: make(chan struct{}), done: make(chan struct{}), drained: make(chan struct{}),
		output: make(chan event, 1), acks: make(chan uint64),
	}
	go t.read()
	go func() {
		t.wait = cmd.Wait()
		close(t.exited)
	}()
	return t, nil
}

func terminalSize(p packet) bool {
	return p.Width > 0 && p.Width <= 500 && p.Height > 0 && p.Height <= 300
}

func (t *terminal) read() {
	defer close(t.drained)
	defer close(t.output)
	data := make([]byte, 8192)
	for {
		n, err := t.device.Read(data)
		if n > 0 {
			t.mu.Lock()
			t.recent = append(t.recent, data[:n]...)
			if len(t.recent) > terminalHistory {
				t.recent = t.recent[:copy(t.recent, t.recent[len(t.recent)-terminalHistory:])]
			}
			t.mu.Unlock()
			select {
			case t.output <- event{Type: "output", Data: base64.StdEncoding.EncodeToString(data[:n])}:
			case <-t.done:
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// Exactly one attachment at a time owns the delivery cursor.
func (t *terminal) stream(ctx context.Context, emit func(event) error) {
	for _, message := range t.pending {
		if emit(message) != nil {
			return
		}
	}
	for {
		read := t.output
		if len(t.pending) >= terminalWindow {
			read = nil
		}
		select {
		case <-ctx.Done():
			return
		case seq := <-t.acks:
			if seq > t.sequence {
				if emit(problem(errInvalidPacket)) != nil {
					return
				}
				continue
			}
			for len(t.pending) > 0 && t.pending[0].Seq <= seq {
				t.pending[0] = event{}
				t.pending = t.pending[1:]
			}
		case message, ok := <-read:
			if !ok {
				select {
				case <-t.exited:
				case <-ctx.Done():
					return
				}
				result := event{Type: "exit"}
				if t.wait != nil {
					result.Message = t.wait.Error()
				}
				_ = emit(result)
				return
			}
			t.sequence++
			message.Seq = t.sequence
			t.pending = append(t.pending, message)
			if emit(message) != nil {
				return
			}
		}
	}
}

func (t *terminal) input(ctx context.Context, p packet) (event, error) {
	switch p.Type {
	case "ack":
		// The cursor must consume the acknowledgement before the same socket
		// can detach. A queued acknowledgement could otherwise outlive its stream.
		select {
		case t.acks <- p.Seq:
			return event{}, nil
		case <-ctx.Done():
			return event{}, ctx.Err()
		}
	case "input":
		if len(p.Data) == 0 {
			return event{}, nil
		}
		if err := t.device.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
			return event{}, err
		}
		_, err := io.WriteString(t.device, p.Data)
		return event{}, err
	case "resize":
		if !terminalSize(p) {
			return event{}, reject(invalidPacket, "invalid terminal size")
		}
		return event{}, resizePTY(t.device, uint16(p.Width), uint16(p.Height))
	default:
		return event{}, reject(invalidPacket, "unsupported terminal action")
	}
}

func (t *terminal) observe(context.Context) (observation, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return observation{Text: strings.ToValidUTF8(string(t.recent), "�")}, nil
}

func (t *terminal) close() error {
	t.stop.Do(func() {
		close(t.done)
		err := t.device.Close()
		<-t.drained
		if errors.Is(err, os.ErrClosed) {
			err = nil
		}
		timer := time.NewTimer(400 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-t.exited:
		case <-timer.C:
			kill := t.cmd.Process.Kill()
			if !errors.Is(kill, os.ErrProcessDone) {
				err = errors.Join(err, kill)
			}
			<-t.exited
		}
		t.err = errors.Join(err, os.RemoveAll(t.profile))
	})
	return t.err
}
