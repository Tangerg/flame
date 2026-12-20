package toolset

import (
	"context"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"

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
	policy, err := r.listMCPExposure(ctx)
	if err != nil {
		return nil, err
	}
	var selected []toolcontract.Tool
	for _, executable := range r.mcpSnapshot() {
		if policy.Choice(executable.ToolRef()).Enabled {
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

func (r *Resolver) MCPTools() []mcpapp.ToolView {
	var views []mcpapp.ToolView
	for _, executable := range r.mcpSnapshot() {
		views = append(views, mcpapp.ToolView{Reference: executable.ToolRef(), Authority: executable.SourceFingerprint(), Source: executable.MCPSource(), Definition: executable.Definition()})
	}
	return views
}
