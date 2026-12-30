package toolset

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/samber/lo"
)

// sourcedTool is a Tool that a plugin or an MCP server offers.
type sourcedTool interface {
	toolcontract.Tool
	Identity() tool.Identity
	SourceTitle() string
	SourceSummary() string
}

func sourced[T sourcedTool](tools []T) []sourcedTool {
	return lo.Map(tools, func(offered T, _ int) sourcedTool { return offered })
}

func (r *Resolver) SetPluginTools(tools []backendadapter.Tool) bool {
	return publish(&r.pluginTools, sourced(tools))
}

func (r *Resolver) SetMCPTools(tools []mcp.Tool) bool {
	return publish(&r.mcpTools, sourced(tools))
}

// A new connection must replace the executable handles even when its public
// tool definitions are identical. Only a changed catalog invalidates readers.
func publish(current *atomic.Pointer[[]sourcedTool], next []sourcedTool) bool {
	previous := current.Swap(&next)
	if previous == nil {
		return len(next) != 0
	}
	return !slices.EqualFunc(*previous, next, func(before, after sourcedTool) bool {
		return before.Identity() == after.Identity() && tool.SameDefinition(before.Definition(), after.Definition())
	})
}

func (r *Resolver) offered() []sourcedTool {
	var offered []sourcedTool
	for _, published := range []*atomic.Pointer[[]sourcedTool]{&r.pluginTools, &r.mcpTools} {
		if tools := published.Load(); tools != nil {
			offered = append(offered, *tools...)
		}
	}
	return offered
}

// Offers says whether a source has exactly this Tool right now.
func (r *Resolver) Offers(wanted tool.Identity) bool {
	return slices.ContainsFunc(r.offered(), func(offered sourcedTool) bool { return offered.Identity() == wanted })
}

// A waiting execution keeps the Tools that it was given, whatever the user has
// turned off since.
func (r *Resolver) resolveSourcedTools(ctx context.Context, retained *Retained, tools *manifestBuilder) error {
	var offered []sourcedTool
	var disabled map[tool.Ref]bool
	var err error
	if retained != nil {
		offered, err = r.restore(ctx, retained.Tools)
	} else {
		disabled, err = r.disabledTools(ctx)
		offered = r.offered()
	}
	if err != nil {
		return err
	}
	for _, executable := range offered {
		identity := executable.Identity()
		if err := identity.Validate(); err != nil {
			return fmt.Errorf("toolset: invalid tool source: %w", err)
		}
		entry := &Offer{Tool: executable, Identity: identity, definition: executable.Definition()}
		if disabled[identity.Ref] {
			tools.disabled = append(tools.disabled, entry)
		} else {
			tools.Deferred = append(tools.Deferred, entry)
		}
	}
	return nil
}

// restore finds the Tools that an execution was given. It asks every source:
// one that cannot answer yet says nothing about another that was replaced.
func (r *Resolver) restore(ctx context.Context, given []tool.Identity) ([]sourcedTool, error) {
	type origin struct {
		source    tool.Source
		authority framevalue.Digest
	}
	restored := make([]sourcedTool, 0, len(given))
	var failures []error
	for _, wanted := range lo.PartitionBy(given, func(identity tool.Identity) origin {
		return origin{source: identity.Ref.Source(), authority: identity.Authority}
	}) {
		current, err := r.unchangedTools(ctx, wanted[0])
		if err != nil {
			failures = append(failures, err)
			continue
		}
		offered := lo.KeyBy(current, sourcedTool.Identity)
		for _, identity := range wanted {
			executable, found := offered[identity]
			if !found {
				failures = append(failures, fmt.Errorf("%w: %s", tool.ErrWithdrawn, identity.Ref))
				continue
			}
			restored = append(restored, executable)
		}
	}
	return restored, errors.Join(failures...)
}

// unchangedTools lists the source of a Tool while it is what it was when it
// offered the Tool.
func (r *Resolver) unchangedTools(ctx context.Context, offered tool.Identity) ([]sourcedTool, error) {
	if release, installed := plugin.ToolRelease(offered); installed {
		tools, err := r.releaseTools(ctx, release)
		return sourced(tools), err
	}
	server, _ := offered.Ref.Source().MCP()
	tools, err := r.serverTools(ctx, server, offered.Authority)
	return sourced(tools), err
}
