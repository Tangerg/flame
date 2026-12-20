package toolset

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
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

func (r *Resolver) mcpSnapshot() []mcp.Tool {
	var snapshot []mcp.Tool
	if installed := r.backendTools.Load(); installed != nil {
		snapshot = append(snapshot, *installed...)
	}
	if external := r.externalTools.Load(); external != nil {
		snapshot = append(snapshot, *external...)
	}
	return snapshot
}

func (r *Resolver) exposedMCPTools(ctx context.Context) ([]toolcontract.Tool, error) {
	disabled, err := r.disabledMCPTools(ctx)
	if err != nil {
		return nil, err
	}
	var selected []toolcontract.Tool
	for _, executable := range r.mcpSnapshot() {
		if _, hidden := disabled[executable.ToolRef()]; !hidden {
			selected = append(selected, executable)
		}
	}
	return selected, nil
}

func (r *Resolver) SetExternalTools(tools []mcp.Tool) {
	snapshot := slices.Clone(tools)
	r.externalTools.Store(&snapshot)
}

func (r *Resolver) SetBackendTools(tools []backend.Tool) {
	snapshot := make([]mcp.Tool, len(tools))
	for index, tool := range tools {
		snapshot[index] = tool
	}
	r.backendTools.Store(&snapshot)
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

func (r *Resolver) MCPTools(ctx context.Context, server *mcpserver.ID) ([]mcpapp.ToolView, error) {
	snapshot := r.mcpSnapshot()
	refs := make([]domaintool.Ref, 0, len(snapshot))
	var views []mcpapp.ToolView
	for _, executable := range snapshot {
		ref := executable.ToolRef()
		refs = append(refs, ref)
		source, _, _ := ref.MCP()
		if server == nil || source == *server {
			views = append(views, mcpapp.ToolView{Reference: ref, Authority: executable.SourceFingerprint(), Definition: executable.Definition()})
		}
	}
	if len(views) == 0 {
		return nil, nil
	}
	disabled, err := r.disabledMCPTools(ctx)
	if err != nil {
		return nil, err
	}
	exposed := slices.DeleteFunc(refs, func(ref domaintool.Ref) bool {
		_, hidden := disabled[ref]
		return hidden
	})
	conflicts := domaintool.NameConflicts(exposed)
	for i := range views {
		views[i].Conflicts = conflicts[views[i].Reference]
	}
	return views, nil
}
