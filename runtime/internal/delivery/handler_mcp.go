package delivery

import (
	"context"
	"errors"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ListExecutables(ctx context.Context, in protocol.PageQuery) (*protocol.Page[protocol.Executable], error) {

	programs, err := s.mcp.Programs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.Executable, 0, len(programs))
	for _, program := range programs {
		out = append(out, presentProgram(program.Program, program.Enabled))
	}
	return catalogPage(ctx, s, out, hostExecutables, in, nil, func(v protocol.Executable) string { return v.ID })
}

func (s *Handler) ListMCPServers(ctx context.Context, in protocol.ListMCPServersRequest) (*protocol.Page[protocol.MCPServer], error) {
	servers, err := s.mcp.Servers(ctx)
	if err != nil {
		return nil, wireMCPError(err)
	}
	out := make([]protocol.MCPServer, 0, len(servers))
	for _, server := range servers {
		if in.ServerID != "" && in.ServerID != server.ID.Key() || in.Origin != "" && string(in.Origin) != string(server.ID.Origin().Kind()) {
			continue
		}
		value, err := presentMCPServer(server)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return catalogPage(ctx, s, out, MCPServersList, in.PageQuery, []string{in.ServerID, string(in.Origin)}, func(v protocol.MCPServer) string { return v.ID })
}

func (s *Handler) createMCPServer(ctx context.Context, in protocol.MCPServerDraft, submission operation.WorkflowSubmission) error {
	input, err := s.mcpDraft(ctx, in)
	if err != nil {
		return err
	}
	return s.mcp.CreateServer(ctx, input, submission)
}

func (s *Handler) updateMCPServer(ctx context.Context, in protocol.UpdateMCPServerRequest, submission operation.WorkflowSubmission) error {
	target, err := mcpTarget(in.MCPServerTarget)
	if err != nil {
		return err
	}
	patch := mcpapp.ServerPatch{Enabled: in.Enabled, Description: in.Description, HandshakeMS: in.HandshakeMS}
	if in.Connection != nil {
		change, err := s.mcpConnection(ctx, *in.Connection)
		if err != nil {
			return err
		}
		patch.Connection = &change
	}
	return s.mcp.UpdateServer(ctx, target, patch, submission)
}

func (s *Handler) deleteMCPServer(ctx context.Context, in protocol.MCPServerTarget, submission operation.WorkflowSubmission) error {
	target, err := mcpTarget(in)
	if err != nil {
		return err
	}
	return s.mcp.DeleteServer(ctx, target, submission)
}

func (s *Handler) testMCPServer(ctx context.Context, in protocol.TestMCPServerRequest) (*protocol.MCPStatus, error) {
	var target mcpapp.DirectoryTarget
	var draft *mcpapp.ServerInput
	var err error
	if in.Draft != nil {
		input, err := s.mcpDraft(ctx, *in.Draft)
		if err != nil {
			return nil, err
		}
		draft = &input
	} else {
		target, err = mcpTarget(protocol.MCPServerTarget{ServerID: in.ServerID, Version: in.Version})
		if err != nil {
			return nil, err
		}
	}
	status, err := s.mcp.TestServer(ctx, target, draft)
	if err != nil {
		return nil, wireMCPError(err)
	}
	return new(presentMCPStatus(status)), nil
}

func (s *Handler) commitMCPReconnect(ctx context.Context, in protocol.MCPServerTarget, outcome atomicOutcome) error {
	target, err := mcpTarget(in)
	if err != nil {
		return err
	}
	reply := atomicReply(outcome.complete, func(server mcpapp.Server) ([]byte, error) {
		value, err := presentMCPServer(server)
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(outcome.method, &value)
	})
	return wireMCPError(s.mcp.ReconnectServer(ctx, target, reply))
}

func (s *Handler) GetMCPAuthorization(ctx context.Context, in protocol.MCPAuthorizationRequest) (*protocol.MCPAuthDetail, error) {
	attempt, err := s.mcp.AuthorizationAttempt(ctx, in.AttemptID)
	if err != nil {
		return nil, wireMCPError(err)
	}
	out, err := presentMCPAuthorization(attempt)
	if err != nil {
		return nil, err
	}
	return &protocol.MCPAuthDetail{Attempt: out, AuthorizationURL: attempt.URL}, nil
}

func wireMCPError(err error) error {
	if active, ok := errors.AsType[mcpapp.AuthorizationConflict](err); ok {
		return protocol.ReferencedFailure(protocol.ErrAuthInProgress, protocol.Ref{Type: "Authorization", ID: active.ID.String()}, active.Error(), err)
	}
	switch {
	case errors.Is(err, mcpapp.ErrOwnedByInstallation):
		return protocol.ErrServerManaged
	case errors.Is(err, mcpapp.ErrDirectoryRevisionConflict), errors.Is(err, plugin.ErrStale):
		return protocol.ErrVersionConflict
	case errors.Is(err, mcpapp.ErrUnknownServer):
		return protocol.ErrNotFound
	case errors.Is(err, mcpapp.ErrServerAlreadyExists):
		return protocol.ErrServerExists
	case errors.Is(err, mcpapp.ErrServerDisabled):
		return protocol.ErrServerDisabled
	case errors.Is(err, mcpapp.ErrServerBusy):
		return protocol.ErrServerBusy
	case errors.Is(err, mcpapp.ErrAuthorizationStartRetired):
		return protocol.ErrCommandRetired
	case errors.Is(err, mcpapp.ErrAuthorizationAttemptNotFound):
		return protocol.ErrAuthExpired
	case errors.Is(err, mcpapp.ErrAuthorizationUnsupported):
		return protocol.ErrAuthUnsupported
	case errors.Is(err, mcpserver.ErrInvalidSecret):
		return protocol.ErrSecretInvalid
	case errors.Is(err, mcpserver.ErrLaunchForbidden):
		return protocol.ErrLaunchForbidden
	case errors.Is(err, mcpserver.ErrEndpointForbidden):
		return protocol.ErrEndpointForbidden
	case errors.Is(err, mcpapp.ErrInvalidServerConfiguration):
		return protocol.ErrInvalidParams
	}
	return providerFailure(err, protocol.ErrPluginRefused)
}
