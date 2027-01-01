package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// hangupGrace is how long a program may take to end after its terminal closed.
const hangupGrace = 400 * time.Millisecond

var errInputUnread = errors.New("the program does not read its input")

// process is a program on a terminal of its own.
type process struct {
	device *os.File
	stop   func() error
	screen *screen

	pid    int
	exited chan struct{}
	// ended is closed once the program has exited with its last output passed on.
	ended chan struct{}
	code  int

	// A terminal reply must not change the deadline of a paste in progress.
	writeMu sync.Mutex

	closing  sync.Once
	closeErr error
}

// startProcess passes on the output piece by piece. Each piece is overwritten
// by the next one.
func startProcess(cmd *exec.Cmd, columns, rows int, each func(*process, []byte)) (*process, error) {
	device, stop, err := startPTY(cmd, columns, rows)
	if err != nil {
		return nil, fmt.Errorf("start terminal: %w", err)
	}
	p := &process{
		device: device, stop: stop, screen: newScreen(columns, rows), pid: cmd.Process.Pid,
		exited: make(chan struct{}), ended: make(chan struct{}),
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		data := make([]byte, 8<<10)
		for {
			n, err := p.device.Read(data)
			if n > 0 {
				each(p, data[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer close(p.ended)
		_ = cmd.Wait()
		p.code = exitCode(cmd.ProcessState)
		if err := stop(); err != nil {
			slog.Warn("workspace console: end what a program left behind", "error", err)
		}
		close(p.exited)
		select {
		case <-drained:
		case <-time.After(hangupGrace):
			// What it left behind in the background still holds the terminal.
		}
		if err := p.close(); err != nil {
			slog.Warn("workspace console: release a terminal", "error", err)
		}
	}()
	return p, nil
}

// A program that a signal ended exits with the code that shells give it.
func exitCode(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return state.ExitCode()
}

func (p *process) running() bool {
	select {
	case <-p.ended:
		return false
	default:
		return true
	}
}

// foreground tells that no other program took over the terminal.
func (p *process) foreground() bool {
	group, err := foregroundPTY(p.device)
	return err != nil || group == p.pid
}

func (p *process) write(input []byte, patience time.Duration) error {
	if len(input) == 0 {
		return nil
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if err := p.device.SetWriteDeadline(time.Now().Add(patience)); err != nil {
		return err
	}
	_, err := p.device.Write(input)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return errInputUnread
	}
	return err
}

// resize keeps the last screen of a program that has ended as it was.
func (p *process) resize(columns, rows int) error {
	if !p.running() {
		return nil
	}
	return errors.Join(p.write(p.screen.resize(columns, rows), inputPatience), resizePTY(p.device, columns, rows))
}

// close hangs up, which most programs follow, and ends the others.
func (p *process) close() error {
	p.closing.Do(func() {
		err := p.device.Close()
		if errors.Is(err, os.ErrClosed) {
			err = nil
		}
		select {
		case <-p.exited:
		case <-time.After(hangupGrace):
			err = errors.Join(err, p.stop())
			<-p.exited
		}
		p.closeErr = errors.Join(err, p.screen.close())
	})
	return p.closeErr
}
