package mcp

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func ServerLabel(server protocol.MCPServer) string {
	if server.Release != nil {
		return server.Release.InstallationID + "/" + server.Name
	}
	return server.Name
}

// Resolve accepts an exact ID or label, or a name only one server uses.
func Resolve(servers []protocol.MCPServer, label string) (protocol.MCPServer, error) {
	var named []protocol.MCPServer
	for _, server := range servers {
		if server.ID == label || ServerLabel(server) == label {
			return server, nil
		}
		if server.Name == label {
			named = append(named, server)
		}
	}
	switch len(named) {
	case 0:
		return protocol.MCPServer{}, fmt.Errorf("MCP server %q not found", label)
	case 1:
		return named[0], nil
	}
	labels := make([]string, len(named))
	for i, server := range named {
		labels[i] = ServerLabel(server)
	}
	return protocol.MCPServer{}, fmt.Errorf("%d MCP servers are named %q; use one of %s", len(named), label, strings.Join(labels, ", "))
}

func Target(server protocol.MCPServer) protocol.MCPServerTarget {
	return protocol.MCPServerTarget{ServerID: server.ID, Version: server.Version}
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
		problems = append(problems, errors.New("missing server identity"))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("MCP authorization reference: %w", err)
	}
	return nil
}
