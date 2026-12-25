package plugin

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	"github.com/Tangerg/frame/sdk/go"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	ErrCommandConflict    = errors.New("plugin: command identity belongs to another command")
	ErrReceiptUnavailable = errors.New("plugin: original command result is unavailable")
	ErrCommandUnconfirmed = fmt.Errorf("plugin: command outcome is unconfirmed: %w", frame.ErrOutcomeUnknown)
	ErrCommandRetired     = errors.New("plugin: command retired before dispatch")
)

// OutcomeLost reports that a command ended and nobody can learn anymore whether
// it took effect. An unconfirmed command may still tell.
func OutcomeLost(err error) bool {
	return errors.Is(err, frame.ErrOutcomeUnknown) && !errors.Is(err, ErrCommandUnconfirmed)
}

type CommandPhase string

const (
	CommandDispatched CommandPhase = "dispatched"
	CommandSucceeded  CommandPhase = "succeeded"
	CommandFailed     CommandPhase = "failed"
	CommandRetired    CommandPhase = "retired"
)

func (p CommandPhase) Settled() bool {
	return p == CommandSucceeded || p == CommandFailed
}

func validCommandText(value string) bool {
	return value != "" && utf8.ValidString(value) && utf8.RuneCountInString(value) <= MaximumCommandTextCharacters
}

// CommandRecord names a command Runtime sent and the contribution it was sent
// to. The plugin owns how the command ended; Phase repeats what it stated.
type CommandRecord struct {
	ID         string
	Method     string
	Input      framevalue.JSON
	Source     ContributionSource
	Server     mcpserver.ServerName
	Invocation framecall.Invocation
	Phase      CommandPhase
}

type Command struct {
	record CommandRecord
}

// NewCommand admits a command that is about to be sent under contract.
func NewCommand(contract *plugincontract.Capability, record CommandRecord) (*Command, error) {
	record.Phase = CommandDispatched
	command, err := RestoreCommand(record)
	if err != nil {
		return nil, err
	}
	if contract == nil || contract.Config().Reference != record.Source.Contract || contract.Identity().Digest() != record.Source.ContractDigest {
		return nil, fmt.Errorf("%w: command contract differs from its source", ErrInvalid)
	}
	method, found := contract.Method(record.Method)
	if !found || method.Kind() != frame.Command {
		return nil, fmt.Errorf("%w: command does not belong to its contract", ErrInvalid)
	}
	if err := method.ValidateInput(record.Input); err != nil {
		return nil, fmt.Errorf("%w: command input differs from its contract: %w", ErrInvalid, err)
	}
	if record.Invocation.Target.Scope != method.Target() {
		return nil, fmt.Errorf("%w: command target differs from its contract", ErrInvalid)
	}
	return command, nil
}

// NewRetirement takes an identity that no command has used, so that a late
// delivery can no longer use it.
func NewRetirement(id string) (*Command, error) {
	if !validCommandText(id) {
		return nil, fmt.Errorf("%w: command identity", ErrInvalid)
	}
	return &Command{record: CommandRecord{ID: id, Phase: CommandRetired}}, nil
}

func RestoreCommand(record CommandRecord) (*Command, error) {
	if !validCommandText(record.ID) || !validCommandText(record.Method) {
		return nil, fmt.Errorf("%w: command identity or method", ErrInvalid)
	}
	if record.Phase != CommandDispatched && !record.Phase.Settled() {
		return nil, fmt.Errorf("%w: command phase", ErrInvalid)
	}
	if err := errors.Join(record.Input.Validate(), record.Source.Validate(), record.Server.Validate(), extension.ValidateInvocation(record.Invocation)); err != nil {
		return nil, err
	}
	if record.Invocation.ID != record.ID {
		return nil, fmt.Errorf("%w: command invocation differs from its identity", ErrInvalid)
	}
	if target := record.Invocation.Target; target.Scope == extension.ScopeInstallation && target.Reference != record.Source.Installation.String() {
		return nil, fmt.Errorf("%w: command target differs from its installation", ErrInvalid)
	}
	return &Command{record: record}, nil
}

func (c *Command) Snapshot() CommandRecord { return c.record }

func (c *Command) Retired() bool { return c.record.Phase == CommandRetired }

func (c *Command) AdmitReplay(method string, input framevalue.JSON) error {
	if c.Retired() {
		return ErrCommandRetired
	}
	if c.record.Method != method || c.record.Input != input {
		return ErrCommandConflict
	}
	return nil
}

// Retire refuses a command that was sent, because it has an end of its own.
func (c *Command) Retire() error {
	if !c.Retired() {
		return ErrCommandUnconfirmed
	}
	return nil
}

func (c *Command) Observe(end CommandPhase) error {
	if !end.Settled() || c.Retired() {
		return fmt.Errorf("%w: invalid observation for command phase %s", ErrInvalid, c.record.Phase)
	}
	if c.record.Phase.Settled() && c.record.Phase != end {
		return ErrCommandConflict
	}
	c.record.Phase = end
	return nil
}
