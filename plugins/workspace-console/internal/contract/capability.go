package contract

//go:generate sh -c "go run ./cmd/descriptor | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	"errors"
	"time"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	Export    = "console"
	Channel   = "flame.workspace-console/channel.v1"
	Terminals = "flame.workspace-console/terminals.v1"
	Close     = "flame.workspace-console/close.v1"
)

type Surface string

const (
	Terminal Surface = "terminal"
	Browser  Surface = "browser"
)

func (Surface) JSONSchemaEnum() []string { return []string{string(Terminal), string(Browser)} }

type ChannelRequest struct {
	SessionID string  `json:"sessionId"`
	Directory string  `json:"directory"`
	Project   string  `json:"project"`
	Surface   Surface `json:"surface"`
	Origin    string  `json:"origin"`
	// Terminal names a terminal of the agent to watch instead of a new one.
	Terminal string `json:"terminal,omitempty"`
}

type ChannelAddress struct {
	URL string `json:"url"`
}

type Status string

const (
	Running Status = "running"
	Exited  Status = "exited"
)

func (Status) JSONSchemaEnum() []string { return []string{string(Running), string(Exited)} }

// AgentTerminal is a terminal in which the agent runs a program.
type AgentTerminal struct {
	ID        string    `json:"id"`
	SessionID string    `json:"sessionId"`
	Directory string    `json:"directory"`
	Command   string    `json:"command"`
	Status    Status    `json:"status"`
	ExitCode  *int      `json:"exitCode,omitzero"`
	OpenedAt  time.Time `json:"openedAt"`
}

type TerminalsRequest struct {
	// SessionID leaves out the terminals of every other session.
	SessionID string `json:"sessionId,omitempty"`
}

type TerminalList struct {
	Terminals []AgentTerminal `json:"terminals"`
}

type CloseRequest struct {
	Terminal string `json:"terminal"`
}

type CloseResult struct {
	Terminal string `json:"terminal"`
}

type Methods struct {
	Channel    frame.TypedMethod[ChannelRequest, ChannelAddress]
	Terminals  frame.TypedMethod[TerminalsRequest, TerminalList]
	Close      frame.TypedMethod[CloseRequest, CloseResult]
	Capability *plugincontract.Capability
}

func NewMethods() (Methods, error) {
	channel, channelErr := frame.NewTypedMethod[ChannelRequest, ChannelAddress](frame.MethodConfig{
		Name: Channel, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Prepare a one-time local channel for a human-operated workspace surface.",
	})
	terminals, terminalsErr := frame.NewTypedMethod[TerminalsRequest, TerminalList](frame.MethodConfig{
		Name: Terminals, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "List the terminals that the agent opened, in the order it opened them.",
	})
	closing, closeErr := frame.NewTypedMethod[CloseRequest, CloseResult](frame.MethodConfig{
		Name: Close, Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Close a terminal of the agent and end its program.",
	})
	if err := errors.Join(channelErr, terminalsErr, closeErr); err != nil {
		return Methods{}, err
	}
	capability, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.workspace-console.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
	}, channel.Method(), terminals.Method(), closing.Method())
	return Methods{Channel: channel, Terminals: terminals, Close: closing, Capability: capability}, err
}

func Capability() (*plugincontract.Capability, error) {
	methods, err := NewMethods()
	return methods.Capability, err
}
