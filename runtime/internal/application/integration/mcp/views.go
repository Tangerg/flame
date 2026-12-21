package mcp

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/duration"
)

type Program struct {
	mcpserver.Program
	Path    string
	Enabled bool
}

type ServerInput struct {
	Name        mcpserver.ServerName
	Enabled     bool
	Description string
	Connection  mcpserver.ConnectionChange
	HandshakeMS duration.PositiveMilliseconds
}

type ServerPatch struct {
	Enabled     *bool
	Description *string
	Connection  *mcpserver.ConnectionChange
	HandshakeMS *duration.PositiveMilliseconds
}

func (s ServerPatch) Empty() bool {
	return s.Enabled == nil && s.Description == nil && s.Connection == nil && s.HandshakeMS == nil
}

type Connection struct {
	ProgramEnabled bool
	Transport      mcpserver.Transport
	URL            string
	Authorized     bool
	Headers        []string
	Program        mcpserver.Program
	Environment    []string
	WorkspaceID    string
}

type Server struct {
	Version          string
	ID               mcpserver.ID
	Source           mcpserver.Source
	Description      string
	Connection       Connection
	HandshakeMS      duration.PositiveMilliseconds
	Enabled          bool
	State            ServerState
	CurrentAttemptID string
}

type ServerState struct {
	Type      ServerStateType
	ToolCount *int
	Failure   mcpserver.ConnectionFailure
}

type ServerStateType string

const (
	ServerDisabled     ServerStateType = "disabled"
	ServerDisconnected ServerStateType = "disconnected"
	ServerConnecting   ServerStateType = "connecting"
	ServerConnected    ServerStateType = "connected"
	ServerFailed       ServerStateType = "failed"
	ServerNeedsAuth    ServerStateType = "needsAuth"
)

type TestResult string

const (
	TestSucceeded             TestResult = "succeeded"
	TestAuthorizationRequired TestResult = "authorization_required"
	TestTimedOut              TestResult = "timeout"
	TestFailed                TestResult = "failed"
)

func connectionView(server mcpserver.Server) Connection {
	view := Connection{Transport: server.Transport()}
	switch connection := server.Connection.(type) {
	case mcpserver.HTTPConnection:
		view.URL = connection.URL
		view.Authorized = connection.Authorization.Present()
		view.Headers = slices.Sorted(maps.Keys(connection.Headers))
	case mcpserver.StdioConnection:
		view.Program = connection.Program
		view.ProgramEnabled = true
		view.Environment = slices.Sorted(maps.Keys(connection.Env))
		view.WorkspaceID = connection.WorkspaceID
	}
	return view
}

func AcceptedServer(server mcpserver.Server) Server {
	state := ServerDisconnected
	if !server.Enabled {
		state = ServerDisabled
	}
	return Server{
		Version: server.Version(), ID: server.ID(), Source: server.Source, Description: server.Description,
		Enabled: server.Enabled, Connection: connectionView(server), HandshakeMS: server.HandshakeMS, State: ServerState{Type: state},
	}
}

func serverView(server mcpserver.Server, status *mcpserver.ConnectionStatus) (Server, error) {
	view := AcceptedServer(server)
	if !server.Enabled {
		return view, nil
	}
	if status == nil {
		return view, nil
	}
	switch status.State {
	case mcpserver.ConnectionConnecting:
		view.State.Type = ServerConnecting
	case mcpserver.ConnectionConnected:
		view.State.Type = ServerConnected
		view.State.ToolCount = &status.ToolCount
	case mcpserver.ConnectionFailed:
		view.State = ServerState{Type: ServerFailed, Failure: status.Failure}
	case mcpserver.ConnectionNeedsAuth:
		view.State.Type = ServerNeedsAuth
	default:
		return Server{}, fmt.Errorf("mcp: project connection state %q", status.State)
	}
	return view, nil
}
