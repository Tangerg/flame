package mcp

import (
	"cmp"
	"context"
	"crypto/rand"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type Exposure struct {
	Reference     tool.Ref
	Choice        tool.ExposureChoice
	ServerVersion string
	Available     bool
}

func (e Exposure) Version() string { return e.Choice.Version(e.ServerVersion, e.Reference) }

func (e Exposure) Effective() bool { return e.Available && e.Choice.Enabled }

type Conflict struct {
	Reference tool.Ref
	Authority framevalue.Digest
}

type ToolView struct {
	Reference  tool.Ref
	Authority  framevalue.Digest
	Source     mcpserver.Source
	Definition toolcontract.Definition
	Exposure   Exposure
	Conflicts  []Conflict
	ModelName  string
}

func (c *Coordinator) Tools(ctx context.Context, filter *mcpserver.ID) ([]ToolView, error) {
	servers, err := c.registry.Definitions(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[mcpserver.ID]mcpserver.Server, len(servers))
	for _, server := range servers {
		byID[server.ID()] = server
	}
	policy, err := c.exposureStore.ListExposure(ctx)
	if err != nil {
		return nil, err
	}
	// Resolve collisions before filtering by server. The same reserved
	// names and qualified aliases apply to the Run's tool manifest.
	catalog := make(map[tool.Ref]ToolView)
	var published []tool.Ref
	for _, view := range c.toolCatalog.MCPTools() {
		ref := view.Reference
		id, _, _ := ref.MCP()
		server, ok := byID[id]
		if !ok || server.Source != view.Source {
			continue
		}
		available := server.Enabled
		if id.Origin().Kind() == mcpserver.OriginUser && server.AuthorityFingerprint() != view.Authority {
			continue
		}
		view.Exposure = Exposure{Reference: ref, Choice: policy.Choice(ref), ServerVersion: server.Version(), Available: available}
		if view.Exposure.Effective() {
			published = append(published, ref)
		}
		catalog[ref] = view
	}
	for ref, choice := range policy {
		if _, ok := catalog[ref]; ok {
			continue
		}
		id, _, _ := ref.MCP()
		if server, ok := byID[id]; ok {
			catalog[ref] = ToolView{Reference: ref, Exposure: Exposure{Reference: ref, Choice: choice, ServerVersion: server.Version()}}
		}
	}
	conflicts := tool.NameConflicts(published)
	views := make([]ToolView, 0, len(catalog))
	for ref, view := range catalog {
		id, _, _ := ref.MCP()
		if filter != nil && id != *filter {
			continue
		}
		view.ModelName = ref.NameForCatalog(conflicts[ref])
		for _, other := range conflicts[ref] {
			view.Conflicts = append(view.Conflicts, Conflict{Reference: other, Authority: catalog[other].Authority})
		}
		views = append(views, view)
	}
	slices.SortFunc(views, func(a, b ToolView) int {
		first, name, _ := a.Reference.MCP()
		second, other, _ := b.Reference.MCP()
		return cmp.Or(first.Compare(second), cmp.Compare(name.String(), other.String()))
	})
	return views, nil
}

func (c *Coordinator) SetToolExposure(ctx context.Context, ref tool.Ref, version string, enabled bool, complete operation.Reply[Exposure]) error {
	server, _, ok := ref.MCP()
	if !ok {
		return ErrInvalidServerConfiguration
	}
	write, err := c.beginMutation(ctx)
	if err != nil {
		return err
	}
	defer write.close()
	views, err := c.Tools(write.requestCtx, &server)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(views, func(v ToolView) bool { return v.Reference == ref })
	if index < 0 || version != views[index].Exposure.Version() {
		return ErrDirectoryRevisionConflict
	}
	exposure := views[index].Exposure
	before := exposure.Effective()
	if exposure.Choice.Enabled == enabled && exposure.Choice.Revision != "" {
		return complete(write.requestCtx, func(context.Context) (Exposure, error) { return exposure, nil })
	}
	if err := complete(write.requestCtx, func(tx context.Context) (Exposure, error) {
		previous := exposure.Choice.Revision
		exposure.Choice = tool.ExposureChoice{Enabled: enabled, Revision: rand.Text()}
		return exposure, c.exposureStore.SetToolExposure(tx, ref, previous, exposure.Choice)
	}); err != nil {
		return err
	}
	write.unlock()
	c.invalidations.Notify(invalidation.ForMCP(server))
	if before != exposure.Effective() {
		c.invalidations.Notify(invalidation.Notice{Resource: invalidation.Tools})
	}
	return nil
}
