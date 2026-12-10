package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/samber/lo"
)

type InstalledToolPreparationConfig struct {
	Installations plugins.Store
	Embeddings    func(context.Context) (*modeladapter.Embedder, bool, error)
	Invalidations invalidation.Publish
}

func NewInstalledToolPreparation(config InstalledToolPreparationConfig) (backend.ToolPreparation, error) {
	memoryContract, err := plugincontract.ParseCapability([]byte(memorycontract.CapabilityJSON))
	if err != nil {
		return nil, err
	}
	if lo.IsNil(config.Installations) || config.Embeddings == nil || config.Invalidations == nil {
		return nil, errors.New("plugin tools: installations, embedding resolver and invalidations are required")
	}
	return func(ctx context.Context, server mcpserver.ID, tool string) (pluginsdk.ToolContext, []frame.Implementation, func() error, error) {
		installation, managed := server.Origin().Installation()
		if !managed {
			return pluginsdk.ToolContext{}, nil, nil, plugin.ErrInvalid
		}
		snapshot, found, err := config.Installations.Get(ctx, installation)
		if err != nil {
			return pluginsdk.ToolContext{}, nil, nil, err
		}
		if !found || !snapshot.Installation.ServerEnabled(server.Name()) {
			return pluginsdk.ToolContext{}, nil, nil, plugin.ErrUnavailable
		}
		settled := func() error {
			config.Invalidations.Notify(invalidation.Notice{Resource: invalidation.PluginData})
			return nil
		}
		if snapshot.Selected.HasImplementation(server.Name(), memoryContract) {
			return prepareMemoryTool(ctx, tool, config.Embeddings, settled)
		}
		cwd, attached := executionctx.CWD(ctx)
		if !attached {
			return pluginsdk.ToolContext{}, nil, nil, errors.New("plugin tools: Run working directory is required")
		}
		return pluginsdk.ToolContext{CWD: cwd, Project: executionctx.Project(ctx).String()}, nil, settled, nil
	}, nil
}

// prepareMemoryTool grants memory search the Run's embedding space; other
// memory Tools see only the Run's workspace.
func prepareMemoryTool(ctx context.Context, tool string, embeddings func(context.Context) (*modeladapter.Embedder, bool, error), settled func() error) (pluginsdk.ToolContext, []frame.Implementation, func() error, error) {
	cwd, attached := executionctx.WorkspaceCWD(ctx)
	if !attached {
		return pluginsdk.ToolContext{}, nil, nil, errors.New("memory: Run workspace is required")
	}
	captured := pluginsdk.ToolContext{CWD: cwd, Project: executionctx.Project(ctx).String()}
	if tool != memorycontract.SearchToolName {
		return captured, nil, settled, nil
	}
	embedder, embeds, err := embeddings(ctx)
	if err != nil {
		return pluginsdk.ToolContext{}, nil, nil, err
	}
	if !embeds {
		scoped, err := MemoryServices(nil, nil)
		return captured, scoped, settled, err
	}
	release := func() error { return errors.Join(embedder.Close(ctx), settled()) }
	scoped, err := MemoryServices(nil, embedder)
	if err != nil {
		return pluginsdk.ToolContext{}, nil, nil, errors.Join(err, release())
	}
	captured.EmbeddingSpace = embedder.ID()
	return captured, scoped, release, nil
}
