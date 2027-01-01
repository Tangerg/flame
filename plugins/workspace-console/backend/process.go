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

	// exited is closed once code is known.
	exited chan struct{}
	code   int

	// A terminal reply must not change the deadline of a paste in progress.
	writeMu sync.Mutex

	closing  sync.Once
	closeErr error
}

func startProcess(cmd *exec.Cmd, columns, rows int) (*process, error) {
	device, stop, err := startPTY(cmd, columns, rows)
	if err != nil {
		return nil, fmt.Errorf("start terminal: %w", err)
	}
	p := &process{device: device, stop: stop, screen: newScreen(columns, rows), exited: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		p.code = exitCode(cmd.ProcessState)
		if err := stop(); err != nil {
			slog.Warn("workspace console: end what a program left behind", "error", err)
		}
		close(p.exited)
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

// follow passes on the output until the terminal closes or each refuses it.
func (p *process) follow(each func([]byte) bool) {
	data := make([]byte, 8<<10)
	for {
		n, err := p.device.Read(data)
		if n > 0 && !each(data[:n]) || err != nil {
			return
		}
	}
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

func (p *process) resize(columns, rows int) error {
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
