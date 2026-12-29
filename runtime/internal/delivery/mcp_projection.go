package delivery

import (
	"errors"
	"time"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func presentProgram(program mcpserver.Program, enabled bool) protocol.Executable {
	return protocol.Executable{ID: program.ID, Version: program.Version, Label: program.Label, Enabled: enabled}
}

func presentMCPServer(server mcpapp.Server) (protocol.MCPServer, error) {
	out := protocol.MCPServer{
		MCPStatus: presentMCPStatus(server.Status),
		Name:      server.Name.String(), Version: server.Version, Description: server.Description, Enabled: server.Enabled,
		HandshakeMS: int64(server.HandshakeMS), CurrentAttemptID: server.CurrentAttemptID,
	}
	connection := server.Connection
	switch connection.Transport {
	case mcpserver.TransportStreamableHTTP:
		out.Connection = protocol.MCPConnection{Transport: protocol.MCPTransportHTTP, URL: connection.URL, Headers: configuredSlots(connection.Headers), Authorization: &protocol.SecretState{Configured: connection.Authorized}}
	case mcpserver.TransportStdio:
		executable := presentProgram(connection.Program, connection.ProgramEnabled)
		out.Connection = protocol.MCPConnection{Transport: protocol.MCPTransportStdio, Executable: &executable, WorkspaceID: connection.WorkspaceID, Env: configuredSlots(connection.Environment)}
	default:
		return out, errors.New("delivery: unknown MCP transport")
	}
	return out, nil
}

var mcpStates = wireVocabulary[mcpserver.ConnectionState, protocol.MCPServerState]{
	{mcpserver.ConnectionDisabled, protocol.MCPServerDisabled},
	{mcpserver.ConnectionDisconnected, protocol.MCPServerDisconnected},
	{mcpserver.ConnectionConnecting, protocol.MCPServerConnecting},
	{mcpserver.ConnectionConnected, protocol.MCPServerReady},
	{mcpserver.ConnectionNeedsAuth, protocol.MCPServerAuthorizationRequired},
	{mcpserver.ConnectionFailed, protocol.MCPServerFailed},
}

var mcpFailures = wireVocabulary[mcpserver.ConnectionFailure, protocol.MCPStatusProblemType]{
	{mcpserver.FailureConfiguration, protocol.MCPStatusConfigurationFailed},
	{mcpserver.FailureConnection, protocol.MCPStatusDialFailed},
	{mcpserver.FailureToolDiscovery, protocol.MCPStatusToolDiscoveryFailed},
	{mcpserver.FailureAuthorization, protocol.MCPStatusAuthorizationFailed},
	{mcpserver.FailureTimeout, protocol.MCPStatusTimedOut},
}

func presentMCPStatus(status mcpserver.ConnectionStatus) protocol.MCPStatus {
	out := protocol.MCPStatus{State: mcpStates.mustWire(status.State)}
	problem := func(code protocol.MCPStatusProblemType, recovery protocol.Recovery) {
		out.Problem = &protocol.FailureData{Code: string(code), Recovery: recovery}
	}
	switch status.State {
	case mcpserver.ConnectionConnected:
		out.ToolCount = &status.ToolCount
	case mcpserver.ConnectionNeedsAuth:
		problem(protocol.MCPStatusAuthorizationRequired, protocol.RecoverReauthorize)
	case mcpserver.ConnectionFailed:
		recovery := protocol.RecoverReview
		if status.Failure == mcpserver.FailureAuthorization {
			recovery = protocol.RecoverReauthorize
		}
		problem(mcpFailures.mustWire(status.Failure), recovery)
	}
	return out
}

func configuredSlots(names []string) map[string]protocol.SecretState {
	if len(names) == 0 {
		return nil
	}
	out := make(map[string]protocol.SecretState, len(names))
	for _, name := range names {
		out[name] = protocol.SecretState{Configured: true}
	}
	return out
}

func presentMCPAuthorization(attempt mcpapp.AuthorizationAttempt) (protocol.MCPAuthorization, error) {
	out := protocol.MCPAuthorization{ID: attempt.ID.String(), Server: attempt.Server.String(), CreatedAt: attempt.CreatedAt, ExpiresAt: attempt.ExpiresAt(), FinishedAt: attempt.FinishedAt}
	switch attempt.Status {
	case mcpapp.AuthorizationAttemptPending:
		out.State = protocol.MCPAuthorizationPending
		if attempt.URL != "" {
			out.State = protocol.MCPAuthorizationAuthorizing
		}
	case mcpapp.AuthorizationAttemptSucceeded:
		out.State = protocol.MCPAuthorizationConnected
	case mcpapp.AuthorizationAttemptDenied:
		out.State = protocol.MCPAuthorizationDenied
	case mcpapp.AuthorizationAttemptExpired:
		out.State = protocol.MCPAuthorizationExpired
	case mcpapp.AuthorizationAttemptCanceled:
		out.State = protocol.MCPAuthorizationCanceled
	case mcpapp.AuthorizationAttemptFailed:
		out.State = protocol.MCPAuthorizationFailed
	case mcpapp.AuthorizationAttemptUnconfirmed:
		out.State = protocol.MCPAuthorizationFailed
		out.Problem = new(protocol.NewFailure(protocol.ErrOutcomeUnknown, "").Problem())
	default:
		return out, errors.New("delivery: unknown MCP authorization state")
	}
	out.Version = identity.DigestStrings(out.ID, string(out.State), out.CreatedAt.Format(time.RFC3339Nano)).String()
	return out, nil
}
