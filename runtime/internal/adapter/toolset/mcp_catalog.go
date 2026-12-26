package toolset

import (
	"context"
	"slices"
	"sync/atomic"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

// A waiting execution keeps the Tools that it was given, whatever the user has
// turned off since.
func (r *Resolver) resolveMCPTools(ctx context.Context, retained *Retained, tools *manifestBuilder) error {
	if retained == nil {
		disabled, err := r.disabledTools(ctx)
		if err != nil {
			return err
		}
		for _, executable := range r.mcpSnapshot() {
			if disabled[executable.ToolRef()] {
				tools.disabled = append(tools.disabled, executable)
			} else {
				tools.deferred = append(tools.deferred, executable)
			}
		}
		return nil
	}
	for _, binding := range retained.UserMCP {
		tools.deferred = append(tools.deferred, retained.UserTools[binding.Reference])
	}
	original, err := r.restoreInstalledMCP(ctx, retained.InstalledMCP, retained.Plugins)
	if err != nil {
		return err
	}
	tools.deferred = append(tools.deferred, original...)
	return nil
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
