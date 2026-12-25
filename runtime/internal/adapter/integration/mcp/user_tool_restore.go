package mcp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var ErrOriginalCatalogChanged = errors.New("mcp: original tool catalog changed")

type UserToolBinding struct {
	Reference tool.Ref          `json:"reference"`
	Authority framevalue.Digest `json:"authority"`
}

func (b UserToolBinding) Validate() error {
	source, _, ok := b.Reference.MCP()
	if !ok || source.Origin().Kind() != mcpserver.OriginUser {
		return errors.New("mcp: retained tool requires a user source")
	}
	return b.Reference.ValidateFingerprint(b.Authority)
}

// RestoreUserTools finds the Tools that a waiting execution was given. It fails
// with a NotConnectedError while a server that offers one is not connected.
func (p *Pool) RestoreUserTools(ctx context.Context, bindings []UserToolBinding) (map[tool.Ref]toolcontract.Tool, error) {
	type retainedSource struct {
		authority framevalue.Digest
		refs      []tool.Ref
	}
	sourceBindings := make(map[mcpserver.ID]retainedSource)
	var sources []mcpserver.ID
	for _, binding := range bindings {
		source, _, _ := binding.Reference.MCP()
		group, found := sourceBindings[source]
		if !found {
			group.authority = binding.Authority
			sources = append(sources, source)
		}
		if group.authority != binding.Authority {
			return nil, fmt.Errorf("%w: retained authority differs across Tool groups for %s", ErrOriginalCatalogChanged, source)
		}
		group.refs = append(group.refs, binding.Reference)
		sourceBindings[source] = group
	}
	slices.SortFunc(sources, mcpserver.ID.Compare)
	if len(sources) > 0 && !p.externalDirectoryReady.Load() {
		return nil, &mcpserver.NotConnectedError{Server: sources[0].Name()}
	}

	tools := make(map[tool.Ref]toolcontract.Tool, len(bindings))
	var pending *mcpserver.NotConnectedError
	for _, source := range sources {
		expected := sourceBindings[source]
		definition, found, err := p.registry.Definition(ctx, source)
		if err != nil {
			return nil, fmt.Errorf("mcp: read original user source %s: %w", source, err)
		}
		if !found || !definition.Enabled || definition.AuthorityFingerprint() != expected.authority {
			return nil, fmt.Errorf("%w: the authority for %s was replaced or withdrawn", ErrOriginalCatalogChanged, source)
		}
		catalog, err := p.inner.userCatalog(ctx, definition)
		if missing, ok := errors.AsType[*mcpserver.NotConnectedError](err); ok {
			pending = cmp.Or(pending, missing)
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, executable := range catalog {
			ref := executable.reference
			if slices.Contains(expected.refs, ref) {
				tools[ref] = authorizedTool{source: executable, pool: p}
			}
		}
		for _, ref := range expected.refs {
			if _, found := tools[ref]; !found {
				return nil, fmt.Errorf("%w: current catalog omits %s", ErrOriginalCatalogChanged, ref)
			}
		}
	}
	if pending != nil {
		return nil, pending
	}
	return tools, nil
}

func (c *connections) userCatalog(ctx context.Context, definition mcpserver.Server) ([]Executable, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.cancellationErr(ctx); err != nil {
		return nil, err
	}
	if c.closed {
		return nil, errConnectionsClosed
	}
	current := c.verifiedCatalogLocked(definition.ID())
	// An admitted empty catalog proves absence. A failed attempt never observed the tools.
	if current == nil || !current.config.SameConnection(definition) {
		return nil, &mcpserver.NotConnectedError{Server: definition.Name}
	}
	return slices.Clone(current.tools), nil
}
