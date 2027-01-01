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
	Open      = "flame.workspace-console/open.v1"
	Terminals = "flame.workspace-console/terminals.v1"
	Close     = "flame.workspace-console/close.v1"
)

type ChannelRequest struct {
	SessionID string `json:"sessionId"`
	Directory string `json:"directory"`
	Project   string `json:"project"`
	Origin    string `json:"origin"`
	// Terminal names the terminal to show. Without one, the channel opens a browser.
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

// Shell is a terminal in which a person works.
type Shell struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	// Number tells the terminals of a session apart.
	Number    int    `json:"number"`
	Directory string `json:"directory"`
	// Running is the command that has run in it for a moment, if its shell tells.
	Running string `json:"running,omitempty"`
	// Shared tells that the agent may read it.
	Shared   bool      `json:"shared"`
	OpenedAt time.Time `json:"openedAt"`
}

type TerminalsRequest struct {
	// SessionID leaves out the terminals of every other session.
	SessionID string `json:"sessionId,omitempty"`
}

type TerminalList struct {
	Terminals []AgentTerminal `json:"terminals"`
	Shells    []Shell         `json:"shells"`
}

type OpenRequest struct {
	SessionID string `json:"sessionId"`
	Directory string `json:"directory"`
	Project   string `json:"project"`
}

type OpenResult struct {
	Terminal string `json:"terminal"`
}

type CloseRequest struct {
	Terminal string `json:"terminal"`
	// Idle closes the terminal only while no program runs in it.
	Idle bool `json:"idle,omitempty"`
}

type CloseResult struct {
	Terminal string `json:"terminal"`
	// Busy tells that the terminal stays open, because a program runs in it.
	Busy bool `json:"busy"`
}

type Methods struct {
	Channel    frame.TypedMethod[ChannelRequest, ChannelAddress]
	Open       frame.TypedMethod[OpenRequest, OpenResult]
	Terminals  frame.TypedMethod[TerminalsRequest, TerminalList]
	Close      frame.TypedMethod[CloseRequest, CloseResult]
	Capability *plugincontract.Capability
}

func NewMethods() (Methods, error) {
	channel, channelErr := frame.NewTypedMethod[ChannelRequest, ChannelAddress](frame.MethodConfig{
		Name: Channel, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Prepare a one-time local channel for a human-operated workspace surface.",
	})
	opening, openErr := frame.NewTypedMethod[OpenRequest, OpenResult](frame.MethodConfig{
		Name: Open, Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Open a terminal for the person. Its shell starts once a channel shows it.",
	})
	terminals, terminalsErr := frame.NewTypedMethod[TerminalsRequest, TerminalList](frame.MethodConfig{
		Name: Terminals, Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "List the terminals of the agent and those of the person, both in the order in which they were opened.",
	})
	closing, closeErr := frame.NewTypedMethod[CloseRequest, CloseResult](frame.MethodConfig{
		Name: Close, Kind: frame.Command, Target: extension.ScopeInstallation,
		Description: "Close a terminal and end its program.",
	})
	if err := errors.Join(channelErr, openErr, terminalsErr, closeErr); err != nil {
		return Methods{}, err
	}
	capability, err := plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.workspace-console.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
	}, channel.Method(), opening.Method(), terminals.Method(), closing.Method())
	return Methods{Channel: channel, Open: opening, Terminals: terminals, Close: closing, Capability: capability}, err
}

func Capability() (*plugincontract.Capability, error) {
	methods, err := NewMethods()
	return methods.Capability, err
}
