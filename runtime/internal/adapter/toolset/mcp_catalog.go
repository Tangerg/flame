package toolset

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type mcpCatalog struct {
	tools   []toolcontract.Tool
	pending []mcpserver.ID
}

func (r *Resolver) resolveMCPTools(ctx context.Context, retained *Retained) ([]toolcontract.Tool, []mcpserver.ID, func() error, error) {
	// Directory admission follows catalog publication for every accepted connection.
	directoryReady := r.externalDirectoryReady()
	snapshot := r.mcpSnapshot()
	if retained == nil {
		disabled, err := r.disabledMCPTools(ctx)
		if err != nil {
			return nil, nil, nil, err
		}
		tools, err := selectMCPTools(snapshot.tools, func(ref domaintool.Ref) bool {
			_, hidden := disabled[ref]
			return !hidden
		})
		return tools, slices.Clone(snapshot.pending), nil, err
	}
	users := make([]domaintool.Ref, 0, len(retained.MCP))
	var installed []domaintool.Ref
	for _, ref := range retained.MCP {
		server, _, _ := ref.MCP()
		if _, managed := server.Origin().Installation(); managed {
			installed = append(installed, ref)
		} else {
			users = append(users, ref)
		}
	}
	current, err := selectMCPTools(snapshot.tools, func(ref domaintool.Ref) bool {
		return slices.Contains(users, ref)
	})
	if err != nil {
		return nil, nil, nil, err
	}
	var pending []mcpserver.ID
	for _, ref := range users {
		source, _, _ := ref.MCP()
		resolving := !directoryReady || slices.Contains(snapshot.pending, source)
		if resolving && !slices.Contains(pending, source) {
			pending = append(pending, source)
		}
	}
	if len(installed) == 0 {
		return current, pending, nil, nil
	}
	original, release, err := r.restoreMCP(ctx, installed, cloneManifestBindings(retained.Bindings))
	if err != nil {
		if release != nil {
			err = errors.Join(err, release())
		}
		return nil, nil, nil, err
	}
	if release == nil {
		return nil, nil, nil, errors.New("toolset: original MCP restoration requires resource ownership")
	}
	if err := validateRestoredMCP(original, installed, retained.Bindings); err != nil {
		return nil, nil, nil, errors.Join(err, release())
	}
	return append(current, original...), pending, release, nil
}

func validateRestoredMCP(values []toolcontract.Tool, references []domaintool.Ref, bindings []plugin.Activation) error {
	if len(values) != len(references) {
		return fmt.Errorf("%w: original MCP tools are incomplete", plugin.ErrUnavailable)
	}
	var seen []domaintool.Ref
	for _, executable := range values {
		ref, found, err := mcp.IdentifyTool(executable)
		if err != nil {
			return err
		}
		if !found || !slices.Contains(references, ref) || slices.Contains(seen, ref) {
			return fmt.Errorf("%w: original MCP tool identity changed", plugin.ErrStale)
		}
		seen = append(seen, ref)
		dependency, installed, err := InstallationDependency(executable)
		if err != nil {
			return err
		}
		if !installed {
			return fmt.Errorf("%w: restored MCP tool is not installed", plugin.ErrInvalid)
		}
		server, _, _ := ref.MCP()
		original, err := plugins.OriginalActivation(bindings, dependency.InstallationID, dependency.Digest, server.Name())
		if err != nil {
			return err
		}
		actual, err := InstallationActivation(executable)
		if err != nil {
			return err
		}
		if !actual.Equal(original) {
			return fmt.Errorf("%w: original MCP setup binding changed", plugin.ErrStale)
		}
	}
	return nil
}

func (r *Resolver) mcpSnapshot() mcpCatalog {
	if snapshot := r.mcp.Load(); snapshot != nil {
		return *snapshot
	}
	return mcpCatalog{}
}

func selectMCPTools(values []toolcontract.Tool, includes func(domaintool.Ref) bool) ([]toolcontract.Tool, error) {
	var selected []toolcontract.Tool
	for _, executable := range values {
		ref, err := mcpToolRef(executable)
		if err != nil {
			return nil, err
		}
		if includes(ref) {
			selected = append(selected, executable)
		}
	}
	return selected, nil
}

func (r *Resolver) SetMCPTools(tools []toolcontract.Tool, pending []mcpserver.ID) {
	r.mcp.Store(&mcpCatalog{tools: slices.Clone(tools), pending: slices.Clone(pending)})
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
	snapshot := r.mcpSnapshot().tools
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
