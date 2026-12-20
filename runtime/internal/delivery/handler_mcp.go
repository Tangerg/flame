package delivery

import (
	"context"
	"errors"
	"strings"
	"time"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ListExecutables(ctx context.Context, in protocol.PageQuery) (*protocol.Page[protocol.Executable], error) {

	size, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	return frozenPage(ctx, s, hostExecutables, nil, in.Cursor, size, func() ([]protocol.Executable, error) {
		programs, err := s.mcp.Programs(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]protocol.Executable, 0, len(programs))
		for _, program := range programs {
			out = append(out, presentProgram(program.Program, program.Enabled))
		}
		return out, nil
	})
}

func (s *Handler) ListMCPServers(ctx context.Context, in protocol.ListMCPServersRequest) (*protocol.Page[protocol.MCPServer], error) {
	size, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	return frozenPage(ctx, s, MCPServersList, []string{in.ServerID, string(in.Origin)}, in.Cursor, size, func() ([]protocol.MCPServer, error) {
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
		return out, nil
	})
}

func (s *Handler) createMCPServer(ctx context.Context, in protocol.MCPServerDraft, claim operation.ReplayClaim) error {
	input, err := s.mcpDraft(ctx, in)
	if err != nil {
		return err
	}
	return s.mcp.CreateServer(ctx, input, claim)
}

func (s *Handler) updateMCPServer(ctx context.Context, in protocol.UpdateMCPServerRequest, claim operation.ReplayClaim) error {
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
	return s.mcp.UpdateServer(ctx, target, patch, claim)
}

func (s *Handler) deleteMCPServer(ctx context.Context, in protocol.MCPServerTarget, claim operation.ReplayClaim) error {
	target, err := mcpTarget(in)
	if err != nil {
		return err
	}
	return s.mcp.DeleteServer(ctx, target, claim)
}

func (s *Handler) testMCPServer(ctx context.Context, in protocol.TestMCPServerRequest) (*protocol.Probe, error) {

	var target mcpapp.DirectoryTarget
	var draft *mcpapp.ServerInput
	ref := protocol.Ref{Type: "MCPServer", ID: in.ServerID}
	var err error
	if in.Draft != nil {
		input, err := s.mcpDraft(ctx, *in.Draft)
		if err != nil {
			return nil, probeFailure(err)
		}
		draft = &input
		ref = protocol.Ref{Type: "MCPServerDraft", ID: in.Draft.Name}
	} else {
		target, err = mcpTarget(protocol.MCPServerTarget{ServerID: in.ServerID, Version: in.Version})
		if err != nil {
			return nil, err
		}
	}
	start := time.Now()
	result, err := s.mcp.TestServer(ctx, target, draft)
	if err != nil {
		return nil, probeFailure(err)
	}
	state := protocol.ProbeFailed
	switch result {
	case mcpapp.TestSucceeded:
		state = protocol.ProbeReachable
	case mcpapp.TestAuthorizationRequired:
		state = protocol.ProbeInvalidCredentials
	case mcpapp.TestTimedOut:
		state = protocol.ProbeTimedOut
	}
	return newProbe(ref, state, start), nil
}

func probeFailure(err error) error {
	err = wireMCPError(err)
	if errors.Is(err, protocol.ErrLaunchForbidden) || errors.Is(err, protocol.ErrServerManaged) || errors.Is(err, protocol.ErrEndpointForbidden) || errors.Is(err, protocol.ErrSecretInvalid) {
		return protocol.ErrTestForbidden
	}
	return err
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
	err = wireMCPError(s.mcp.ReconnectServer(ctx, target, reply))
	if errors.Is(err, protocol.ErrLaunchForbidden) || errors.Is(err, protocol.ErrEndpointForbidden) || errors.Is(err, protocol.ErrSecretInvalid) {
		err = protocol.ErrConnectorUnavailable
	}
	return err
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

func (s *Handler) ListMCPTools(ctx context.Context, in protocol.ListMCPToolsRequest) (*protocol.Page[protocol.MCPTool], error) {
	size, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	return frozenPage(ctx, s, MCPToolsList, []string{in.ServerID, in.Search}, in.Cursor, size, func() ([]protocol.MCPTool, error) {
		var filter *mcpserver.ID
		if in.ServerID != "" {
			id, err := parseMCPServerID(in.ServerID)
			if err != nil {
				return nil, err
			}
			filter = &id
		}
		views, err := s.mcp.Tools(ctx, filter)
		if err != nil {
			return nil, wireMCPError(err)
		}
		out := make([]protocol.MCPTool, 0, len(views))
		search := strings.ToLower(in.Search)
		for _, view := range views {
			if search != "" && !strings.Contains(strings.ToLower(strings.Join([]string{view.Reference.String(), view.ModelName, view.Definition.Title, view.Definition.Description}, " ")), search) {
				continue
			}
			item, err := presentMCPTool(view)
			if err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		return out, nil
	})
}

func (s *Handler) ListMCPExposures(ctx context.Context, in protocol.ListMCPExposureRequest) (*protocol.Page[protocol.MCPExposure], error) {
	size, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	return frozenPage(ctx, s, mcpToolsExposure, in.ServerID, in.Cursor, size, func() ([]protocol.MCPExposure, error) {
		server, err := parseMCPServerID(in.ServerID)
		if err != nil {
			return nil, err
		}
		views, err := s.mcp.Tools(ctx, &server)
		if err != nil {
			return nil, wireMCPError(err)
		}
		out := make([]protocol.MCPExposure, 0, len(views))
		for _, view := range views {
			out = append(out, presentExposure(view.Exposure))
		}
		return out, nil
	})
}

func (s *Handler) commitMCPToolExposure(ctx context.Context, in protocol.SetMCPToolExposureRequest, outcome atomicOutcome) error {
	ref, err := tool.ParseRef(in.ToolID)
	server, _, ok := ref.MCP()
	if err != nil || !ok || server.Key() != in.ServerID {
		return protocol.ErrInvalidParams
	}
	reply := atomicReply(outcome.complete, func(exposure mcpapp.Exposure) ([]byte, error) {
		return encodeAtomicResult(outcome.method, new(presentExposure(exposure)))
	})
	err = s.mcp.SetToolExposure(ctx, ref, in.Version, in.Enabled, reply)
	if errors.Is(err, mcpapp.ErrDirectoryRevisionConflict) {
		err = protocol.ErrSourceChanged
	}
	return wireMCPError(err)
}

func wireMCPError(err error) error {
	if active, ok := errors.AsType[mcpapp.AuthorizationConflict](err); ok {
		return protocol.ReferencedFailure(protocol.ErrAuthInProgress, protocol.Ref{Type: "Authorization", ID: active.ID.String()}, active.Error(), err)
	}
	switch {
	case errors.Is(err, mcpapp.ErrAuthorizationOwnerUnavailable), errors.Is(err, plugin.ErrUnavailable):
		return protocol.ErrConnectorUnavailable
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
	return err
}
