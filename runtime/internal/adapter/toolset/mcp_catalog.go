package toolset

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

func (r *Resolver) resolveMCPTools(ctx context.Context, retained *Retained) ([]toolcontract.Tool, func() error, error) {
	if retained == nil {
		tools, err := r.exposedMCPTools(ctx)
		return tools, nil, err
	}
	current := make([]toolcontract.Tool, 0, len(retained.UserMCP)+len(retained.InstalledMCP))
	for _, binding := range retained.UserMCP {
		current = append(current, retained.UserTools[binding.Reference])
	}
	if len(retained.InstalledMCP) == 0 {
		return current, nil, nil
	}
	original, release, err := r.restoreInstalledMCP(ctx, retained.InstalledMCP, retained.Bindings)
	if err != nil {
		return nil, nil, err
	}
	return append(current, original...), release, nil
}

func (r *Resolver) mcpSnapshot() []toolcontract.Tool {
	if snapshot := r.mcp.Load(); snapshot != nil {
		return *snapshot
	}
	return nil
}

func (r *Resolver) exposedMCPTools(ctx context.Context) ([]toolcontract.Tool, error) {
	disabled, err := r.disabledMCPTools(ctx)
	if err != nil {
		return nil, err
	}
	var selected []toolcontract.Tool
	for _, executable := range r.mcpSnapshot() {
		ref, err := mcpToolRef(executable)
		if err != nil {
			return nil, err
		}
		if _, hidden := disabled[ref]; !hidden {
			selected = append(selected, executable)
		}
	}
	return selected, nil
}

func (r *Resolver) SetMCPTools(tools []toolcontract.Tool) {
	snapshot := slices.Clone(tools)
	r.mcp.Store(&snapshot)
}

func (r *Resolver) disabledMCPTools(ctx context.Context) (map[domaintool.Ref]struct{}, error) {
	refs, err := r.listMCPExposure(ctx)
	if err != nil {
		return nil, fmt.Errorf("toolset: read MCP exposure: %w", err)
	}
	disabled := make(map[domaintool.Ref]struct{}, len(refs))
	for _, ref := range refs {
		disabled[ref] = struct{}{}
	}
	return disabled, nil
}

func mcpToolRef(executable toolcontract.Tool) (domaintool.Ref, error) {
	ref, found, err := mcp.IdentifyTool(executable)
	if err != nil {
		return domaintool.Ref{}, fmt.Errorf("toolset: resolve MCP tool identity: %w", err)
	}
	if !found {
		return domaintool.Ref{}, errors.New("toolset: MCP tool has no source identity")
	}
	return ref, nil
}

func (r *Resolver) MCPTools(ctx context.Context, server *mcpserver.ID) ([]mcpserver.AdvertisedTool, map[domaintool.Ref][]domaintool.Ref, error) {
	snapshot := r.mcpSnapshot()
	refs := make([]domaintool.Ref, 0, len(snapshot))
	advertised := make([]mcpserver.AdvertisedTool, 0, len(snapshot))
	for _, executable := range snapshot {
		ref, err := mcpToolRef(executable)
		if err != nil {
			return nil, nil, err
		}
		refs = append(refs, ref)
		source, remote, _ := ref.MCP()
		if server != nil && source != *server {
			continue
		}
		advertised = append(advertised, mcpserver.AdvertisedTool{Server: source, Name: remote, Definition: executable.Definition()})
	}
	if len(advertised) == 0 {
		return nil, nil, nil
	}
	disabled, err := r.disabledMCPTools(ctx)
	if err != nil {
		return nil, nil, err
	}
	exposed := slices.DeleteFunc(refs, func(ref domaintool.Ref) bool {
		_, hidden := disabled[ref]
		return hidden
	})
	return advertised, domaintool.NameConflicts(exposed), nil
}
