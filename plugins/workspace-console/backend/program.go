package main

import (
	"context"
	"crypto/rand"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
)

const (
	programColumns = 100
	programRows    = 30

	inputPatience = 2 * time.Second
	// A program that asked its terminal something is about to read the answer.
	// Output that only looks like a question must not hold up what follows it.
	answerPatience = 50 * time.Millisecond
	// A program tells Escape from the start of a longer key by the pause after it.
	escapePause = 60 * time.Millisecond
)

// program is a terminal that the model opened. It outlives the Run and the
// people who watch it.
type program struct {
	*process
	id, session, directory, command string
	opened                          time.Time

	// turn lets the calls of the model follow one another.
	turn chan struct{}
	// ended is closed once the program has exited with its last output shown.
	ended chan struct{}

	mu sync.Mutex
	// interrupted tells that a person typed since the model last read the screen.
	interrupted bool
}

func startProgram(session, directory, command string) (*program, error) {
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir, cmd.Env = directory, shellEnvironment()
	running, err := startProcess(cmd, programColumns, programRows)
	if err != nil {
		return nil, err
	}
	p := &program{
		process: running, id: strings.ToLower(rand.Text()[:8]), session: session, directory: directory, command: command,
		opened: time.Now(), turn: make(chan struct{}, 1), ended: make(chan struct{}),
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		p.follow(func(output []byte) bool {
			_ = p.write(p.screen.write(output), answerPatience)
			return true
		})
	}()
	go func() {
		defer close(p.ended)
		<-p.exited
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

func (p *program) running() bool {
	select {
	case <-p.ended:
		return false
	default:
		return true
	}
}

// inTurn runs one call of the model at a time.
func (p *program) inTurn(ctx context.Context, call func() error) error {
	select {
	case p.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-p.turn }()
	return call()
}

// enter types for the model.
func (p *program) enter(text string, keys []string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.interrupted {
		return refused("the user typed in this terminal; read it again before you type")
	}
	if !p.running() {
		return refused("the program in this terminal has ended")
	}
	input, err := p.screen.encode(text, keys)
	if err != nil {
		return err
	}
	for i, sent := range input {
		if err := p.write(sent, inputPatience); err != nil {
			return err
		}
		if string(sent) == "\x1b" && i < len(input)-1 {
			time.Sleep(escapePause)
		}
	}
	return nil
}

// interrupt types for a person.
func (p *program) interrupt(input string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.running() {
		return nil
	}
	p.interrupted = true
	return p.write([]byte(input), inputPatience)
}

// resize keeps the last screen of a program that has ended as it was.
func (p *program) resize(columns, rows int) error {
	if !p.running() {
		return nil
	}
	return p.process.resize(columns, rows)
}

// look is the terminal as the model gets to see it.
func (p *program) look(historyLines int) terminalState {
	p.mu.Lock()
	defer p.mu.Unlock()
	state := newTerminalState(p.id, p.screen.read(historyLines))
	state.UserTyped = p.interrupted
	if !p.running() {
		state.Status, state.ExitCode = contract.Exited, new(p.code)
	}
	p.interrupted = false
	return state
}

func (p *program) describe() contract.AgentTerminal {
	described := contract.AgentTerminal{
		ID: p.id, SessionID: p.session, Directory: p.directory, Command: p.command,
		Status: contract.Running, OpenedAt: p.opened.UTC(),
	}
	if !p.running() {
		described.Status, described.ExitCode = contract.Exited, new(p.code)
	}
	return described
}
