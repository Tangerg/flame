package toolset

import (
	"context"
	"slices"
	"sync/atomic"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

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

// A new connection must replace the executable handles even when its public
// tool definitions are identical. Only a changed catalog invalidates readers.
func replaceTools(current *atomic.Pointer[[]mcp.Tool], next []mcp.Tool) bool {
	previous := current.Swap(&next)
	if previous == nil {
		return len(next) != 0
	}
	return !slices.EqualFunc(*previous, next, func(before, after mcp.Tool) bool {
		return before.ToolRef() == after.ToolRef() &&
			before.MCPSource() == after.MCPSource() &&
			before.SourceFingerprint() == after.SourceFingerprint() &&
			tool.SameDefinition(before.Definition(), after.Definition())
	})
}

func (r *Resolver) SetExternalTools(tools []mcp.Tool) bool {
	return replaceTools(&r.externalTools, slices.Clone(tools))
}

func (r *Resolver) SetBackendTools(tools []backend.Tool) bool {
	snapshot := make([]mcp.Tool, len(tools))
	for index, tool := range tools {
		snapshot[index] = tool
	}
	return replaceTools(&r.backendTools, snapshot)
}

func (r *Resolver) MCPTools() []mcpapp.ToolView {
	var views []mcpapp.ToolView
	for _, executable := range r.mcpSnapshot() {
		views = append(views, mcpapp.ToolView{Reference: executable.ToolRef(), Authority: executable.SourceFingerprint(), Source: executable.MCPSource(), Definition: executable.Definition()})
	}
	return views
}
