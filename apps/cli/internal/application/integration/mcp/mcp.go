package mcp

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func Named(servers []protocol.MCPServer, name string) (protocol.MCPServer, error) {
	index := slices.IndexFunc(servers, func(server protocol.MCPServer) bool { return server.Name == name })
	if index < 0 {
		return protocol.MCPServer{}, errors.New("there is no such MCP server")
	}
	return servers[index], nil
}

func Target(server protocol.MCPServer) protocol.MCPServerTarget {
	return protocol.MCPServerTarget{Server: server.Name, Version: server.Version}
}

// Server is retained although the query is keyed by ID so adapters can reject a
// response that crosses authorization ownership.
type AuthorizationReference struct {
	ID     string
	Server string
}

func (a AuthorizationReference) Validate() error {
	var problems []error
	if err := protocol.ValidateWireTree(protocol.MCPAuthorizationRequest{AttemptID: a.ID}); err != nil {
		problems = append(problems, err)
	}
	if a.Server == "" {
		problems = append(problems, errors.New("missing server name"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("MCP authorization reference: %w", err)
	}
	return nil
}
