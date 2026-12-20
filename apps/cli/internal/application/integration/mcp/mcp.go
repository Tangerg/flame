package mcp

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func ServerLabel(server protocol.MCPServer) string {
	if server.Release != nil {
		return server.Release.InstallationID + "/" + server.Name
	}
	return server.Name
}

func Resolve(servers []protocol.MCPServer, label string) (protocol.MCPServer, error) {
	for _, server := range servers {
		if server.ID == label || ServerLabel(server) == label {
			return server, nil
		}
	}
	return protocol.MCPServer{}, fmt.Errorf("MCP server %q not found", label)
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
