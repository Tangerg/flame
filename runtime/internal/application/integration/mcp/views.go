package mcp

import (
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
	Status           mcpserver.ConnectionStatus
	CurrentAttemptID string
}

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

// AcceptedServer is a server whose connection has not followed its configuration
// yet.
func AcceptedServer(server mcpserver.Server) Server {
	state := mcpserver.ConnectionDisconnected
	if !server.Enabled {
		state = mcpserver.ConnectionDisabled
	}
	return Server{
		Version: server.Version(), ID: server.ID(), Source: server.Source, Description: server.Description,
		Enabled: server.Enabled, Connection: connectionView(server), HandshakeMS: server.HandshakeMS,
		Status: mcpserver.ConnectionStatus{Server: server.ID(), State: state},
	}
}
