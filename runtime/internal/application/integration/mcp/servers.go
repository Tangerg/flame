package mcp

import (
	"context"
	"errors"
	"fmt"
	"time"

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

var ErrAuthorizationOwnerUnavailable = errors.New("mcp: the connector that owns this authorization attempt is unavailable")

var ErrAuthorizationUnsupported = errors.New("mcp: interactive authorization requires a user-configured Streamable HTTP server without static authorization")

func (c *Coordinator) TestServer(ctx context.Context, target DirectoryTarget, draft *ServerInput) (result TestResult, err error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	source, release, err := c.external.AdmitProbe(ctx)
	if err != nil {
		return "", err
	}
	defer func() {
		if releaseErr := release(); releaseErr != nil {
			result, err = "", errors.Join(err, releaseErr)
		}
	}()
	var srv mcpserver.Server
	if draft != nil {
		srv, err = serverCandidate(*draft)
		srv.Source = source
	} else {
		srv, err = c.directoryServer(ctx, target)
		if err == nil && srv.Source != source {
			return "", ErrDirectoryRevisionConflict
		}
	}
	if err != nil {
		return "", err
	}
	if err := srv.CheckSecrets(); err != nil {
		return "", err
	}
	probeCtx, cancel := context.WithTimeout(ctx, min(srv.HandshakeMS.Duration(), 30*time.Second))
	defer cancel()
	probeErr := c.connections.Probe(probeCtx, srv)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	switch {
	case errors.Is(probeErr, mcpserver.ErrLaunchForbidden):
		return "", probeErr
	case probeErr == nil:
		return TestSucceeded, nil
	case errors.Is(probeErr, mcpserver.ErrAuthorizationRequired):
		return TestAuthorizationRequired, nil
	case errors.Is(probeErr, context.DeadlineExceeded):
		return TestTimedOut, nil
	default:
		return TestFailed, nil
	}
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
	if srv.HandshakeMS <= 0 {
		return mcpserver.Server{}, ErrInvalidServerConfiguration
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
	if updated.HandshakeMS <= 0 {
		return mcpserver.Server{}, ErrInvalidServerConfiguration
	}
	if err := updated.Validate(); err != nil {
		return mcpserver.Server{}, fmt.Errorf("%w: %w", ErrInvalidServerConfiguration, err)
	}
	return updated, nil
}
