package plugin

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	"github.com/Tangerg/frame/sdk/go"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

var (
	ErrCommandConflict    = errors.New("plugin: command binding conflicts")
	ErrReceiptUnavailable = errors.New("plugin: original command result is unavailable")
	ErrCommandUnconfirmed = fmt.Errorf("plugin: command outcome is unconfirmed: %w", frame.ErrOutcomeUnknown)
	ErrCommandRetired     = errors.New("plugin: command retired before dispatch")
)

type CommandPhase string

const (
	CommandPrepared   CommandPhase = "prepared"
	CommandDispatched CommandPhase = "dispatched"
	CommandSucceeded  CommandPhase = "succeeded"
	CommandRefused    CommandPhase = "refused"
	CommandRetired    CommandPhase = "retired"
)

func (p CommandPhase) Valid() bool {
	return p == CommandPrepared || p.WasDispatched() || p == CommandRetired
}

func (p CommandPhase) WasDispatched() bool {
	return p == CommandDispatched || p.Settled()
}

func (p CommandPhase) Settled() bool {
	return p == CommandSucceeded || p == CommandRefused
}

func validCommandText(value string) bool {
	return value != "" && utf8.ValidString(value) && utf8.RuneCountInString(value) <= MaximumCommandTextCharacters
}

type CommandBinding struct {
	ID           string
	Method       string
	Input        framevalue.JSON
	Contract     framevalue.JSON
	Contribution ContributionID
	Provider     Dependency
	Activation   Activation
	Server       mcpserver.ServerName
	Phase        CommandPhase
	Invocation   framecall.Invocation
}

// Choice names the contribution that owns the command's settled result.
func (record CommandBinding) Choice() BindingChoice {
	return BindingChoice{Installation: record.Provider.InstallationID, Contribution: record.Contribution, ContractDigest: record.Contract.Digest()}
}

type Command struct {
	record            CommandBinding
	contractReference string
}

func NewCommand(record CommandBinding) (*Command, error) {
	record.Phase = CommandPrepared
	return RestoreCommand(record)
}

func NewUnboundRetirement(id string) (*Command, error) {
	if !validCommandText(id) {
		return nil, fmt.Errorf("%w: command identity", ErrInvalid)
	}
	return &Command{record: CommandBinding{ID: id, Phase: CommandRetired}}, nil
}

func RestoreCommand(record CommandBinding) (*Command, error) {
	if !validCommandText(record.ID) || !validCommandText(record.Method) {
		return nil, fmt.Errorf("%w: command identity or method", ErrInvalid)
	}
	if !record.Phase.Valid() {
		return nil, fmt.Errorf("%w: command phase", ErrInvalid)
	}
	if err := record.Contribution.Validate(); err != nil {
		return nil, err
	}
	if err := record.Server.Validate(); err != nil {
		return nil, err
	}
	contract, err := record.validateContract()
	if err != nil {
		return nil, err
	}
	if err := record.validateProvenance(); err != nil {
		return nil, err
	}
	record.Contract = contract.Identity()
	return &Command{record: record, contractReference: contract.Config().Reference}, nil
}

func (record CommandBinding) validateContract() (*plugincontract.Capability, error) {
	if err := record.Input.Validate(); err != nil {
		return nil, err
	}
	contract, err := plugincontract.ParseCapability(record.Contract.Bytes())
	if err != nil {
		return nil, err
	}
	method, found := contract.Method(record.Method)
	if !found || method.Kind() != frame.Command {
		return nil, fmt.Errorf("%w: command does not belong to its original capability", ErrInvalid)
	}
	if err := method.ValidateInput(record.Input); err != nil {
		return nil, fmt.Errorf("%w: command input differs from its original contract: %w", ErrInvalid, err)
	}
	if err := extension.ValidateInvocation(record.Invocation); err != nil {
		return nil, err
	}
	if record.Invocation.ID != record.ID || record.Invocation.Target.Scope != method.Target() {
		return nil, fmt.Errorf("%w: command invocation differs from its identity or target contract", ErrInvalid)
	}
	return contract, nil
}

func (record CommandBinding) validateProvenance() error {
	if err := record.Provider.Validate(); err != nil {
		return err
	}
	if err := record.Activation.Validate(); err != nil {
		return err
	}
	if !record.Activation.DependsOn(record.Provider) {
		return fmt.Errorf("%w: command dependencies omit the original provider", ErrInvalid)
	}
	if record.Invocation.Target.Scope == extension.ScopeInstallation && record.Invocation.Target.Reference != record.Provider.InstallationID.String() {
		return fmt.Errorf("%w: command target differs from its installation", ErrInvalid)
	}
	return nil
}

func (c *Command) Snapshot() CommandBinding {
	return c.record
}

func (c *Command) ContractReference() string { return c.contractReference }

func (c *Command) HasBinding() bool { return c.record.Method != "" }

func (c *Command) SameBinding(other *Command) bool {
	a, b := c.record, other.record
	return a.ID == b.ID && a.Method == b.Method && a.Input == b.Input && a.Contract == b.Contract &&
		a.Provider == b.Provider && a.Server == b.Server && a.Contribution == b.Contribution &&
		a.Invocation == b.Invocation && a.Activation.Equal(b.Activation)
}

func (c *Command) AdmitReplay(method string, input framevalue.JSON) error {
	if c.record.Phase == CommandRetired {
		return ErrCommandRetired
	}
	if c.record.Method != method || c.record.Input != input {
		return ErrCommandConflict
	}
	return nil
}

var pendingCommandPhases = []CommandPhase{CommandPrepared, CommandDispatched}

func PendingCommandPhases() []CommandPhase { return slices.Clone(pendingCommandPhases) }

func (c *Command) Pending() bool { return slices.Contains(pendingCommandPhases, c.record.Phase) }

func (c *Command) Dispatch() error {
	if c.record.Phase == CommandRetired {
		return ErrCommandRetired
	}
	if c.record.Phase != CommandPrepared {
		return ErrCommandUnconfirmed
	}
	c.record.Phase = CommandDispatched
	return nil
}

func (c *Command) Retire() error {
	switch c.record.Phase {
	case CommandPrepared, CommandRetired:
		c.record.Phase = CommandRetired
		return nil
	default:
		return ErrCommandUnconfirmed
	}
}

func (c *Command) Observe(outcome CommandPhase) error {
	if !outcome.Settled() || !c.record.Phase.WasDispatched() {
		return fmt.Errorf("%w: invalid observation for command phase %s", ErrInvalid, c.record.Phase)
	}
	if c.record.Phase.Settled() && c.record.Phase != outcome {
		return ErrCommandConflict
	}
	c.record.Phase = outcome
	return nil
}
