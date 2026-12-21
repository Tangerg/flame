package delivery

import (
	"context"

	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func parseMCPServerID(key string) (mcpserver.ID, error) {
	id, err := mcpserver.ParseKey(key)
	if err != nil {
		return mcpserver.ID{}, protocol.ErrInvalidParams
	}
	return id, nil
}

func mcpTarget(in protocol.MCPServerTarget) (mcpapp.DirectoryTarget, error) {
	id, err := parseMCPServerID(in.ServerID)
	if err != nil || in.Version == "" {
		return mcpapp.DirectoryTarget{}, protocol.ErrInvalidParams
	}
	return mcpapp.DirectoryTarget{Server: id, Version: in.Version}, nil
}

func (s *Handler) mcpDraft(ctx context.Context, in protocol.MCPServerDraft) (mcpapp.ServerInput, error) {
	name, err := mcpserver.ParseServerName(in.Name)
	if err != nil {
		return mcpapp.ServerInput{}, protocol.InvalidParameters(err)
	}
	connection, err := s.mcpConnection(ctx, in.Connection)
	if err != nil {
		return mcpapp.ServerInput{}, err
	}
	return mcpapp.ServerInput{Name: name, Enabled: in.Enabled, Description: in.Description, Connection: connection, HandshakeMS: in.HandshakeMS}, nil
}

func (s *Handler) mcpConnection(ctx context.Context, in protocol.MCPConnectionWrite) (mcpserver.ConnectionChange, error) {
	var change mcpserver.ConnectionChange
	switch in.Transport {
	case protocol.MCPTransportHTTP:
		change.Transport = mcpserver.TransportStreamableHTTP
		change.URL = in.URL
		if in.Authorization != nil {
			slot, err := s.mcpSlot(*in.Authorization)
			if err != nil {
				return change, err
			}
			change.Authorization = &slot
		}
		slots, err := s.mcpSlots(in.Headers)
		if err != nil {
			return change, err
		}
		change.Headers = slots
	case protocol.MCPTransportStdio:
		if _, delegated := operation.ActorFrom(ctx); delegated {
			return change, protocol.ErrLaunchForbidden
		}
		if in.Executable == nil || in.Args == nil {
			return change, protocol.ErrInvalidParams
		}
		change.Transport = mcpserver.TransportStdio
		var dir string
		if in.WorkspaceID != "" {
			workspace, err := s.workspaceDiscovery.Require(ctx, in.WorkspaceID)
			if err != nil {
				return change, protocol.ErrLaunchForbidden
			}
			dir = workspace.Path()
		}
		process, err := s.mcp.Process(ctx, in.Executable.ID, in.Executable.Version, in.Args, in.WorkspaceID, dir)
		if err != nil {
			return change, wireMCPError(err)
		}
		change.Process = process
		slots, err := s.mcpSlots(in.Env)
		if err != nil {
			return change, err
		}
		change.Environment = slots
	default:
		return change, protocol.ErrInvalidParams
	}
	return change, nil
}

func (s *Handler) mcpSlots(in map[string]protocol.SecretEdit) (map[string]mcpserver.SlotEdit, error) {
	edits := make(map[string]mcpserver.SlotEdit, len(in))
	for name, edit := range in {
		slot, err := s.mcpSlot(edit)
		if err != nil {
			return nil, err
		}
		edits[name] = slot
	}
	return edits, nil
}

func (s *Handler) mcpSlot(edit protocol.SecretEdit) (mcpserver.SlotEdit, error) {
	switch edit.Op {
	case protocol.SecretSet:
		if edit.Value != nil {
			return mcpserver.SlotEdit{Value: new(secret.Plain(*edit.Value))}, nil
		}
	case protocol.SecretReference:
		if edit.SecretID != "" {
			return mcpserver.SlotEdit{Value: new(s.managedSecrets.Reference(edit.SecretID))}, nil
		}
	case protocol.SecretClear:
		if edit.Value == nil {
			return mcpserver.SlotEdit{}, nil
		}
	}
	return mcpserver.SlotEdit{}, protocol.ErrSecretInvalid
}
