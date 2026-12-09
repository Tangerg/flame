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
	"strings"
	"sync"
	"time"
)

const terminalHistory = 24 << 10

type terminal struct {
	device *os.File
	cmd    *exec.Cmd
	exited chan struct{}
	wait   error
	stop   sync.Once
	err    error
	mu     sync.Mutex
	recent []byte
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
	if !terminalSize(first) {
		return nil, errors.New("invalid terminal size")
	}
	shell := os.Getenv("SHELL")
	if !filepath.IsAbs(shell) {
		shell = "/bin/sh"
	}
	cmd := exec.Command(shell, "-i")
	cmd.Dir = directory
	cmd.Env = append(childEnvironment(), "TERM=xterm-256color", "COLORTERM=truecolor")
	device, err := startPTY(cmd, uint16(first.Width), uint16(first.Height))
	if err != nil {
		return nil, fmt.Errorf("start terminal: %w", err)
	}
	t := &terminal{device: device, cmd: cmd, exited: make(chan struct{})}
	go func() {
		t.wait = cmd.Wait()
		close(t.exited)
	}()
	return t, nil
}

func terminalSize(p packet) bool {
	return p.Width > 0 && p.Width <= 500 && p.Height > 0 && p.Height <= 300
}

func (t *terminal) stream(emit func(event) error) {
	data := make([]byte, 8192)
	for {
		n, err := t.device.Read(data)
		if n != 0 {
			t.mu.Lock()
			t.recent = append(t.recent, data[:n]...)
			if len(t.recent) > terminalHistory {
				t.recent = t.recent[:copy(t.recent, t.recent[len(t.recent)-terminalHistory:])]
			}
			t.mu.Unlock()
			if emit(event{Type: "output", Data: base64.StdEncoding.EncodeToString(data[:n])}) != nil {
				return
			}
		}
		if err != nil {
			if !errors.Is(err, os.ErrClosed) {
				<-t.exited
				result := event{Type: "exit"}
				if t.wait != nil {
					result.Message = t.wait.Error()
				}
				_ = emit(result)
			}
			return
		}
	}
}

func (t *terminal) input(_ context.Context, p packet) (event, error) {
	switch p.Type {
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
			return event{}, errors.New("invalid terminal size")
		}
		return event{}, resizePTY(t.device, uint16(p.Width), uint16(p.Height))
	default:
		return event{}, errors.New("unsupported terminal action")
	}
}

func (t *terminal) observe(context.Context) (observation, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return observation{Text: strings.ToValidUTF8(string(t.recent), "�")}, nil
}

func (t *terminal) close() error {
	t.stop.Do(func() {
		err := t.device.Close()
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
		t.err = err
	})
	return t.err
}
