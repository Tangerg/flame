package main

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/plugins/workspace-console/internal/contract"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	pluginstorage "github.com/Tangerg/flame/sdk/go/plugin/sqlite"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	frame "github.com/Tangerg/frame/sdk/go"
)

const toolSummary = "Work with a program in a terminal, and read the terminal or browser page that the user shared from the Dock."

const (
	openTerminalTool    = "workspace_console_open_terminal"
	readTerminalTool    = "workspace_console_read_terminal"
	writeTerminalTool   = "workspace_console_write_terminal"
	closeTerminalTool   = "workspace_console_close_terminal"
	readBrowserPageTool = "workspace_console_read_browser_page"
)

const (
	openTerminalDescription = "Start a program in a terminal that stays open.\n\n" +
		"Use it for programs you work with step by step, such as a REPL, a debugger, an installer that asks questions or a full-screen program. Use shell for commands that finish on their own.\n\n" +
		"The result is the screen once it stops changing. The user can watch the terminal in the Dock and type in it at any time. Ask them to enter passwords and other secrets there themselves. The terminal stays open after your turn, up to 4 per session."

	readTerminalDescription = "Read the screen of a terminal.\n\n" +
		"Read a terminal you opened, or one the user shared from the Dock by the reference in their message. If sharing ended, ask the user to share it again."

	writeTerminalDescription = "Type in a terminal you opened.\n\n" +
		"The text is typed first, then the keys are pressed. The result is the screen once it stops changing. If the user typed after you last read the terminal, you have to read it again first."

	closeTerminalDescription = "Close a terminal you opened and end its program.\n\n" +
		"Close each terminal once you no longer need it."

	readBrowserPageDescription = "View the URL, title and document text of the browser page the user shared in the Dock.\n\n" +
		"Use the reference in the user's message to inspect the shared tab, including pages that require sign-in. If sharing ended, ask the user to share it again. Only the first 12,000 characters of rendered body text are returned, including text outside the viewport."
)

const (
	defaultWait = 10 * time.Second
	// A program that stays silent for this long has nothing to say.
	silence = 2 * time.Second
)

func waitLimit(seconds int) time.Duration {
	if seconds == 0 {
		return defaultWait
	}
	return time.Duration(seconds) * time.Second
}

type openInput struct {
	Command     string `json:"command" jsonschema:"minLength=1,maxLength=8192" jsonschema_description:"Shell command that starts the program in the workspace."`
	WaitFor     string `json:"wait_for,omitzero" jsonschema:"maxLength=200" jsonschema_description:"Return as soon as the program has written this text, such as its prompt. Omit to return once the screen stops changing."`
	WaitSeconds int    `json:"wait_seconds,omitzero" jsonschema:"minimum=1,maximum=120" jsonschema_description:"Longest wait in seconds. Defaults to 10."`
}

type readInput struct {
	Terminal     string `json:"terminal" jsonschema:"minLength=1" jsonschema_description:"Terminal from workspace_console_open_terminal, or the reference from the user's message."`
	HistoryLines int    `json:"history_lines,omitzero" jsonschema:"minimum=1,maximum=1000" jsonschema_description:"Number of lines to return that scrolled off the top of the screen. Omit to return none."`
	WaitFor      string `json:"wait_for,omitzero" jsonschema:"maxLength=200" jsonschema_description:"Wait until the program has written this text since you last typed."`
	WaitSeconds  int    `json:"wait_seconds,omitzero" jsonschema:"minimum=1,maximum=120" jsonschema_description:"Longest wait in seconds for wait_for or, without it, for something new on the screen. Defaults to 10 with wait_for and to no wait without it."`
}

type writeInput struct {
	Terminal string   `json:"terminal" jsonschema:"minLength=1" jsonschema_description:"Terminal from workspace_console_open_terminal."`
	Text     string   `json:"text,omitzero" jsonschema:"maxLength=32768" jsonschema_description:"Text to type. A line break at the end presses Enter."`
	Keys     []string `json:"keys,omitzero" jsonschema:"maxItems=64" jsonschema_description:"Keys to press in this order: a character, enter, tab, escape, backspace, delete, up, down, left, right, home, end, page_up, page_down or f1 to f12, alone or combined as in ctrl+c and shift+tab."`

	WaitFor     string `json:"wait_for,omitzero" jsonschema:"maxLength=200" jsonschema_description:"Return as soon as the program has answered with this text, such as its prompt. Omit to return once the screen stops changing."`
	WaitSeconds int    `json:"wait_seconds,omitzero" jsonschema:"minimum=1,maximum=120" jsonschema_description:"Longest wait in seconds. Defaults to 10."`
}

type closeInput struct {
	Terminal string `json:"terminal" jsonschema:"minLength=1" jsonschema_description:"Terminal from workspace_console_open_terminal."`
}

type closedTerminal struct {
	Terminal string `json:"terminal"`
	Closed   bool   `json:"closed"`
}

type shareInput struct {
	Reference string `json:"reference" jsonschema:"required" jsonschema_description:"Share reference from the user's message."`
}

type terminalState struct {
	Terminal string          `json:"terminal"`
	Status   contract.Status `json:"status"`
	ExitCode *int            `json:"exitCode,omitzero"`
	// UserTyped tells that a person typed since the model last saw the screen.
	UserTyped  bool      `json:"userTyped,omitzero"`
	History    string    `json:"history,omitzero"`
	Screen     string    `json:"screen"`
	Cursor     *position `json:"cursor,omitzero"`
	LinesAbove int       `json:"linesAbove"`
}

func newTerminalState(id string, now reading) terminalState {
	return terminalState{
		Terminal: id, Status: contract.Running, Screen: now.text, Cursor: now.cursor,
		LinesAbove: now.above, History: now.history,
	}
}

func (c *console) tools() ([]pluginsdk.Tool, error) {
	open, openErr := command(c.db, pluginsdk.ToolConfig{Name: openTerminalTool, Title: "Open a program in a terminal", Description: openTerminalDescription}, c.openTerminal)
	read, readErr := pluginsdk.NewQueryTool(pluginsdk.ToolConfig{Name: readTerminalTool, Title: "Read a terminal", Description: readTerminalDescription}, c.readTerminal)
	write, writeErr := command(c.db, pluginsdk.ToolConfig{Name: writeTerminalTool, Title: "Type in a terminal", Description: writeTerminalDescription}, c.writeTerminal)
	end, endErr := command(c.db, pluginsdk.ToolConfig{Name: closeTerminalTool, Title: "Close a terminal", Description: closeTerminalDescription}, c.closeTerminal)
	page, pageErr := pluginsdk.NewQueryTool(pluginsdk.ToolConfig{Name: readBrowserPageTool, Title: "Read a shared browser tab", Description: readBrowserPageDescription}, func(ctx context.Context, input shareInput) (observation, error) {
		return c.sharedPage(ctx, input.Reference)
	})
	return []pluginsdk.Tool{open, read, write, end, page}, errors.Join(openErr, readErr, writeErr, endErr, pageErr)
}

func command[P, R any](db framesqlite.Database, config pluginsdk.ToolConfig, run func(context.Context, P) (R, error)) (pluginsdk.Tool, error) {
	return pluginsdk.NewCommandTool(config, pluginsdk.ToolCommand[P, R]{
		Method: config.Name,
		Execute: func(ctx context.Context, invocation frame.Invocation, input P) (R, error) {
			return perform(ctx, db, invocation, func(ctx context.Context) (R, error) { return run(ctx, input) })
		},
	})
}

// perform keeps how a command ended that no database can undo.
func perform[R any](ctx context.Context, db framesqlite.Database, invocation frame.Invocation, run func(context.Context) (R, error)) (R, error) {
	return pluginstorage.Perform(ctx, db, invocation, nil, pluginstorage.External[R]{Run: func(ctx context.Context) (pluginstorage.CommandPlan[R], error) {
		result, err := run(ctx)
		if err != nil {
			return pluginstorage.CommandPlan[R]{}, err
		}
		return pluginstorage.NewCommandPlan(result, nil)
	}})
}

// ownProgram finds a terminal that the session that calls opened.
func (c *console) ownProgram(ctx context.Context, id string) (*program, error) {
	execution, err := pluginsdk.ExecutionFrom(ctx)
	if err != nil {
		return nil, err
	}
	if p, open := c.find(id).(*program); open && p.session == execution.SessionID {
		return p, nil
	}
	return nil, refused("this session has no terminal " + id)
}

func (c *console) openTerminal(ctx context.Context, input openInput) (terminalState, error) {
	p, err := c.start(ctx, input.Command)
	if err != nil {
		return terminalState{}, err
	}
	limit := waitLimit(input.WaitSeconds)
	p.screen.wait(ctx, p.ended, pause{until: input.WaitFor, idle: limit, limit: limit})
	return p.look(0), nil
}

func (c *console) writeTerminal(ctx context.Context, input writeInput) (terminalState, error) {
	if input.Text == "" && len(input.Keys) == 0 {
		return terminalState{}, refused("give the text to type or the keys to press")
	}
	p, err := c.ownProgram(ctx, input.Terminal)
	if err != nil {
		return terminalState{}, err
	}
	var state terminalState
	err = p.inTurn(ctx, func() error {
		if err := p.enter(input.Text, input.Keys); err != nil {
			return err
		}
		p.screen.wait(ctx, p.ended, pause{until: input.WaitFor, idle: silence, limit: waitLimit(input.WaitSeconds)})
		state = p.look(0)
		return nil
	})
	return state, err
}

func (c *console) readTerminal(ctx context.Context, input readInput) (terminalState, error) {
	p, err := c.ownProgram(ctx, input.Terminal)
	if err != nil {
		return c.readShared(ctx, input)
	}
	var state terminalState
	err = p.inTurn(ctx, func() error {
		if err := input.await(ctx, p.screen, p.ended); err != nil {
			return err
		}
		state = p.look(input.HistoryLines)
		return nil
	})
	return state, err
}

// readShared reads a terminal that the person shares with the session that calls.
func (c *console) readShared(ctx context.Context, input readInput) (terminalState, error) {
	unavailable := refused("there is no terminal open or shared by this name in the session")
	execution, err := pluginsdk.ExecutionFrom(ctx)
	if err != nil {
		return terminalState{}, unavailable
	}
	s, open := c.find(input.Terminal).(*shell)
	if !open || s.session != execution.SessionID {
		return terminalState{}, unavailable
	}
	shared := s.sharedProcess()
	if shared == nil {
		return terminalState{}, unavailable
	}
	if err := input.await(ctx, shared.screen, shared.ended); err != nil {
		return terminalState{}, err
	}
	if s.sharedProcess() == nil {
		return terminalState{}, unavailable
	}
	return newTerminalState(s.id, shared.screen.read(input.HistoryLines)), nil
}

// Taking a snapshot acknowledges new output and, on an agent terminal, user input.
func (r readInput) await(ctx context.Context, shown *screen, ended <-chan struct{}) error {
	if r.WaitFor != "" || r.WaitSeconds != 0 {
		limit := waitLimit(r.WaitSeconds)
		shown.wait(ctx, ended, pause{until: r.WaitFor, idle: limit, limit: limit})
	}
	return ctx.Err()
}

func (c *console) closeTerminal(ctx context.Context, input closeInput) (closedTerminal, error) {
	p, err := c.ownProgram(ctx, input.Terminal)
	if err != nil {
		return closedTerminal{}, err
	}
	return closedTerminal{Terminal: p.id, Closed: true}, c.end(p.id)
}
