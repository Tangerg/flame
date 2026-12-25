package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
)

var errClosed = errors.New("mcp: closed")

var ErrInvalidServerConfiguration = errors.New("mcp: invalid MCP server configuration")

var ErrServerBusy = errors.New("mcp: server has an unfinished operation")
var ErrUnknownServer = errors.New("mcp: unknown MCP server")

var ErrServerAlreadyExists = errors.New("mcp: MCP server already exists")

var ErrServerDisabled = errors.New("mcp: MCP server is disabled")

var ErrOwnedByInstallation = errors.New("mcp: server is owned by installation")
var ErrDirectoryRevisionConflict = errors.New("mcp: server configuration changed after it was read")

var ErrAuthorizationAttemptNotFound = errors.New("mcp: MCP authorization attempt not found")

var ErrAuthorizationUnsupported = errors.New("mcp: interactive authorization requires a user-configured Streamable HTTP server without static authorization")

// TestServer says what the status of the server would be if it connected now.
func (c *Coordinator) TestServer(ctx context.Context, target DirectoryTarget, draft *ServerInput) (status mcpserver.ConnectionStatus, err error) {
	if err := ctx.Err(); err != nil {
		return status, err
	}
	source, release, err := c.external.AdmitProbe(ctx)
	if err != nil {
		return status, err
	}
	defer func() { err = errors.Join(err, release()) }()
	var srv mcpserver.Server
	if draft != nil {
		srv, err = serverCandidate(*draft)
		srv.Source = source
	} else {
		srv, err = c.directoryServer(ctx, target)
		if err == nil && srv.Source != source {
			return status, ErrDirectoryRevisionConflict
		}
	}
	if err != nil {
		return status, err
	}
	if err := srv.CheckSecrets(); err != nil {
		return status, err
	}
	return c.connections.Probe(ctx, srv)
}

func userServer(name mcpserver.ServerName) (mcpserver.ID, error) {
	id, err := mcpserver.NewID(mcpserver.UserOrigin(), name)
	if err != nil {
		return mcpserver.ID{}, fmt.Errorf("%w: %w", ErrInvalidServerConfiguration, err)
	}
	return id, nil
}

func serverCandidate(input ServerInput) (mcpserver.Server, error) {
	connection, err := input.Connection.Apply(nil)
	if err != nil {
		return mcpserver.Server{}, err
	}
	source := mcpserver.UserSource()
	srv := mcpserver.Server{
		Source:      source,
		Name:        input.Name,
		Enabled:     input.Enabled,
		Description: input.Description,
		Connection:  connection,
		HandshakeMS: input.HandshakeMS,
	}
	if err := srv.Validate(); err != nil {
		return mcpserver.Server{}, fmt.Errorf("%w: %w", ErrInvalidServerConfiguration, err)
	}
	return srv, nil
}

func applyServerPatch(current mcpserver.Server, patch ServerPatch) (mcpserver.Server, error) {
	updated := current
	if patch.Enabled != nil {
		updated.Enabled = *patch.Enabled
	}
	if patch.Description != nil {
		updated.Description = *patch.Description
	}
	if patch.Connection != nil {
		connection, err := patch.Connection.Apply(current.Connection)
		if err != nil {
			return mcpserver.Server{}, err
		}
		updated.Connection = connection
		if err := updated.CheckSecrets(); err != nil {
			return mcpserver.Server{}, err
		}
	}
	if patch.HandshakeMS != nil {
		updated.HandshakeMS = *patch.HandshakeMS
	}
	if err := updated.Validate(); err != nil {
		return mcpserver.Server{}, fmt.Errorf("%w: %w", ErrInvalidServerConfiguration, err)
	}
	return updated, nil
}
