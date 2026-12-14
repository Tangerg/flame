package terminal

import (
	"context"
	"errors"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
)

func RunOnTerminal(ctx context.Context, mouse bool, bind func(context.Context) (Config, error)) (runErr error) {
	features := term.Features{Probe: true, Mouse: mouse, Focus: true, Keyboard: term.KeyboardCompatible | input.KeyboardReportEvents}
	host, err := term.Open(term.Config{Features: features, AltScreen: true})
	if errors.Is(err, term.ErrNotTerminal) {
		return terminalUnavailableError{cause: err}
	}
	if err != nil {
		return err
	}
	// Images must be released before the terminal drains and closes its writer.
	defer func() { runErr = errors.Join(runErr, host.Close()) }()

	configured, err := bind(ctx)
	if err != nil {
		return err
	}
	return runScreen(ctx, configured, host)
}

type terminalUnavailableError struct{ cause error }

func (e terminalUnavailableError) Error() string      { return e.cause.Error() }
func (e terminalUnavailableError) Unwrap() error      { return e.cause }
func (terminalUnavailableError) TerminalUnavailable() {}
