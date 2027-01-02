package main

import (
	"context"
	"os/exec"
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
	identity
	command string

	// turn lets the calls of the model follow one another.
	turn chan struct{}

	mu sync.Mutex
	// interrupted tells that a person typed since the model last read the screen.
	interrupted bool
}

func startProgram(session, directory, command string) (*program, error) {
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir, cmd.Env = directory, shellEnvironment()
	running, err := startProcess(cmd, programColumns, programRows, func(p *process, output []byte) {
		_ = p.write(p.screen.write(output), answerPatience)
	})
	if err != nil {
		return nil, err
	}
	return &program{
		process: running, identity: newIdentity(session, directory), command: command,
		turn: make(chan struct{}, 1),
	}, nil
}

func (p *program) show(columns, rows int) (surface, error) {
	if err := p.resize(columns, rows); err != nil {
		return nil, err
	}
	return &viewer{program: p, drawn: make(chan uint64, 1)}, nil
}

func (p *program) busy() bool { return p.running() }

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
