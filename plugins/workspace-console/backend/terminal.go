package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Limit the amount of data xterm can have queued for parsing. A disconnected
// client can resume with its buffer and receive the unacknowledged suffix.
const terminalWindow = 32

// terminal runs the shell of a person. Only that person types in it.
type terminal struct {
	*process
	profile  string
	output   chan event
	done     chan struct{}
	drained  chan struct{}
	acks     chan uint64
	pending  []event
	sequence uint64

	closing  sync.Once
	closeErr error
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
	running, err := startProcess(cmd, first.Width, first.Height)
	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(profile))
	}
	t := &terminal{
		process: running, profile: profile,
		done: make(chan struct{}), drained: make(chan struct{}),
		output: make(chan event, 1), acks: make(chan uint64),
	}
	go t.read()
	return t, nil
}

func terminalSize(p packet) bool {
	return p.Width > 0 && p.Width <= 500 && p.Height > 0 && p.Height <= 300
}

func (t *terminal) read() {
	defer close(t.drained)
	defer close(t.output)
	t.follow(func(data []byte) bool {
		// The terminal of the client answers the program.
		t.screen.write(data)
		select {
		case t.output <- event{Type: eventOutput, Data: base64.StdEncoding.EncodeToString(data)}:
			return true
		case <-t.done:
			return false
		}
	})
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
				_ = emit(event{Type: eventExit, ExitCode: new(t.code)})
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
	case packetAck:
		// The cursor must consume the acknowledgement before the same socket
		// can detach. A queued acknowledgement could otherwise outlive its stream.
		select {
		case t.acks <- p.Seq:
			return event{}, nil
		case <-ctx.Done():
			return event{}, ctx.Err()
		}
	case packetInput:
		return event{}, t.write([]byte(p.Data), inputPatience)
	case packetResize:
		if !terminalSize(p) {
			return event{}, reject(invalidPacket, "invalid terminal size")
		}
		return event{}, t.resize(p.Width, p.Height)
	default:
		return event{}, reject(invalidPacket, "unsupported terminal action")
	}
}

func (t *terminal) close() error {
	t.closing.Do(func() {
		close(t.done)
		err := t.process.close()
		<-t.drained
		t.closeErr = errors.Join(err, os.RemoveAll(t.profile))
	})
	return t.closeErr
}
