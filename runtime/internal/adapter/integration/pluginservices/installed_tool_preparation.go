package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"

	frame "github.com/Tangerg/frame/sdk/go"
)

func InstalledToolPreparation(memory *Memory) backend.ToolPreparation {
	return func(ctx context.Context, selected plugin.Release, server mcpserver.ServerName, tool string) (pluginsdk.ToolContext, []frame.Implementation, func() error, error) {
		cwd, attached := executionctx.CWD(ctx)
		if !attached {
			return pluginsdk.ToolContext{}, nil, nil, errors.New("plugin tools: Run working directory is required")
		}
		captured := pluginsdk.ToolContext{SessionID: executionctx.SessionID(ctx).String(), CWD: cwd, Project: executionctx.Project(ctx).String()}
		if !selected.HasImplementation(server, memory.contract) {
			return captured, nil, nil, nil
		}
		captured.WorkspaceCWD, attached = executionctx.WorkspaceCWD(ctx)
		if !attached {
			return pluginsdk.ToolContext{}, nil, nil, errors.New("memory: Run workspace is required")
		}
		if tool != memorycontract.SearchToolName {
			return captured, nil, nil, nil
		}
		embedder, enabled, err := memory.embedder(ctx)
		if err != nil {
			return pluginsdk.ToolContext{}, nil, nil, err
		}
		scoped, err := MemoryServices(nil, embedder)
		if !enabled {
			return captured, scoped, nil, err
		}
		if err != nil {
			return pluginsdk.ToolContext{}, nil, nil, errors.Join(err, embedder.Close(ctx))
		}
		captured.EmbeddingSpace = embedder.ID()
		return captured, scoped, func() error { return embedder.Close(ctx) }, nil
	}
}
