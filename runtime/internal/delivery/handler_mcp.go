package delivery

import (
	"context"
	"errors"
	"strconv"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (h *handler) ListExecutables(ctx context.Context, in protocol.PageQuery) (*protocol.Page[protocol.Executable], error) {

	programs, err := h.MCP.Programs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.Executable, 0, len(programs))
	for _, program := range programs {
		out = append(out, presentProgram(program.Program, program.Enabled))
	}
	return catalogPage(ctx, h, out, hostExecutables, in, nil, func(v protocol.Executable) string { return v.ID })
}

func (h *handler) ListMCPServers(ctx context.Context, in protocol.ListMCPServersRequest) (*protocol.Page[protocol.MCPServer], error) {
	var only *mcpserver.Name
	if in.Server != "" {
		name, err := mcpserver.ParseName(in.Server)
		if err != nil {
			return nil, protocol.InvalidParameters(err)
		}
		only = &name
	}
	servers, err := h.MCP.Servers(ctx, only)
	if err != nil {
		return nil, wireMCPError(err)
	}
	out := make([]protocol.MCPServer, 0, len(servers))
	for _, server := range servers {
		value, err := presentMCPServer(server)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return catalogPage(ctx, h, out, MCPServersList, in.PageQuery, []string{in.Server}, func(v protocol.MCPServer) string { return v.Name })
}

func (h *handler) createMCPServer(ctx context.Context, in protocol.MCPServerDraft, submission operation.WorkflowSubmission) error {
	input, err := h.mcpDraft(ctx, in)
	if err != nil {
		return err
	}
	return h.MCP.CreateServer(ctx, input, submission)
}

func (h *handler) updateMCPServer(ctx context.Context, in protocol.UpdateMCPServerRequest, submission operation.WorkflowSubmission) error {
	target, err := mcpTarget(in.MCPServerTarget)
	if err != nil {
		return err
	}
	patch := mcpapp.ServerPatch{Enabled: in.Enabled, Description: in.Description, HandshakeMS: in.HandshakeMS}
	if in.Connection != nil {
		change, err := h.mcpConnection(ctx, *in.Connection)
		if err != nil {
			return err
		}
		patch.Connection = &change
	}
	return h.MCP.UpdateServer(ctx, target, patch, submission)
}

func (h *handler) deleteMCPServer(ctx context.Context, in protocol.MCPServerTarget, submission operation.WorkflowSubmission) error {
	target, err := mcpTarget(in)
	if err != nil {
		return err
	}
	return h.MCP.DeleteServer(ctx, target, submission)
}

func (h *handler) testMCPServer(ctx context.Context, in protocol.TestMCPServerRequest) (*protocol.MCPStatus, error) {
	var target mcpapp.DirectoryTarget
	var draft *mcpapp.ServerInput
	var err error
	if in.Draft != nil {
		input, err := h.mcpDraft(ctx, *in.Draft)
		if err != nil {
			return nil, err
		}
		draft = &input
	} else {
		target, err = mcpTarget(protocol.MCPServerTarget{Server: in.Server, Version: in.Version})
		if err != nil {
			return nil, err
		}
	}
	status, err := h.MCP.TestServer(ctx, target, draft)
	if err != nil {
		return nil, wireMCPError(err)
	}
	return new(presentMCPStatus(status)), nil
}

func (h *handler) commitMCPReconnect(ctx context.Context, in protocol.MCPServerTarget, outcome atomicOutcome) error {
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
	return wireMCPError(h.MCP.ReconnectServer(ctx, target, reply))
}

func (h *handler) GetMCPAuthorization(ctx context.Context, in protocol.MCPAuthorizationRequest) (*protocol.MCPAuthDetail, error) {
	attempt, err := h.MCP.AuthorizationAttempt(ctx, in.AttemptID)
	if err != nil {
		return nil, wireMCPError(err)
	}
	out, err := presentMCPAuthorization(attempt)
	if err != nil {
		return nil, err
	}
	return &protocol.MCPAuthDetail{Attempt: out, AuthorizationURL: attempt.URL}, nil
}

func (h *handler) ListMCPResources(ctx context.Context, in protocol.ListMCPResourcesRequest) (*protocol.MCPResources, error) {
	server, err := mcpserver.ParseName(in.Server)
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	page, err := h.MCP.Resources(ctx, server, in.From)
	if err != nil {
		return nil, wireMCPError(err)
	}
	out := &protocol.MCPResources{Resources: make([]protocol.MCPResource, 0, len(page.Resources)), Next: page.Next}
	for _, resource := range page.Resources {
		if resource.URI == "" && resource.URITemplate == "" {
			continue
		}
		offered := protocol.MCPResource{
			URI: resource.URI, URITemplate: resource.URITemplate, Name: resource.Name, Title: resource.Title,
			Description: resource.Description, MediaType: resource.MediaType,
		}
		if resource.Size > 0 {
			offered.Bytes = strconv.FormatInt(resource.Size, 10)
		}
		out.Resources = append(out.Resources, offered)
	}
	return out, nil
}

func (h *handler) ReadMCPResource(ctx context.Context, in protocol.ReadMCPResourceRequest) (*protocol.MCPResourceContents, error) {
	server, err := mcpserver.ParseName(in.Server)
	if err != nil {
		return nil, protocol.InvalidParameters(err)
	}
	contents, err := h.MCP.ReadResource(ctx, server, in.URI)
	if err != nil {
		return nil, wireMCPError(err)
	}
	out := &protocol.MCPResourceContents{Contents: make([]protocol.MCPResourceContent, 0, len(contents))}
	for _, content := range contents {
		part := protocol.MCPResourceContent{URI: content.URI, MediaType: content.MediaType, Data: content.Data}
		if content.Data == nil {
			part.Text = &content.Text
		}
		out.Contents = append(out.Contents, part)
	}
	return out, nil
}

func wireMCPError(err error) error {
	if failed, ok := errors.AsType[*mcpserver.RequestError](err); ok {
		kind := protocol.ErrServerUnavailable
		if failed.Refused {
			kind = protocol.ErrServerRefused
		}
		return protocol.NewFailure(kind, failed.Server.String()+" "+failed.Reason, err)
	}
	if active, ok := errors.AsType[mcpapp.AuthorizationConflict](err); ok {
		return protocol.ReferencedFailure(protocol.ErrAuthInProgress, protocol.Ref{Type: "Authorization", ID: active.ID.String()}, active.Error(), err)
	}
	switch {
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
	return wirePluginProviderError(err, protocol.ErrPluginRefused)
}
