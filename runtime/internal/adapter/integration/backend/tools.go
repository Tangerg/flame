package backend

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	sdkbackend "github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// Tool is one model Tool a backend listed. It keeps the source reference
// admitted at listing, including across model aliases.
type Tool struct {
	definition toolcontract.Definition
	reference  domaintool.Ref
	server     mcpserver.Server
	summary    string
	backends   *Backends
}

func (t Tool) Definition() toolcontract.Definition  { return t.definition }
func (t Tool) ToolRef() domaintool.Ref              { return t.reference }
func (t Tool) MCPSource() mcpserver.Source          { return t.server.Source }
func (t Tool) SourceFingerprint() framevalue.Digest { return t.server.AuthorityFingerprint() }
func (t Tool) ServerSummary() string                { return t.summary }

// Call refuses a call whose source changed after the model saw the Tool.
func (t Tool) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	lease, err := t.backends.Borrow(ctx, t.server.ID())
	if errors.Is(err, errNotEnabled) {
		return toolcontract.Result{}, rejected("source authority is no longer admitted")
	}
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer lease.Release(ctx)
	if !lease.server.SameConnection(t.server) {
		return toolcontract.Result{}, rejected("source configuration is no longer current")
	}
	if !slices.ContainsFunc(lease.tools, t.same) {
		return toolcontract.Result{}, rejected("the source no longer offers this tool")
	}
	return lease.callTool(ctx, t, invocation)
}

func (t Tool) same(other Tool) bool {
	return t.reference == other.reference && domaintool.SameDefinition(t.definition, other.definition)
}

func (l *Lease) callTool(ctx context.Context, listed Tool, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	installation, _ := l.Server().Origin().Installation()
	captured, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()})
	if err != nil {
		return toolcontract.Result{}, err
	}
	ctx, err = framecall.WithInvocation(ctx, captured)
	if err != nil {
		return toolcontract.Result{}, err
	}
	execution, err := toolContext(ctx)
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer l.backends.config.Publish.Notify(invalidation.Notice{Resource: invalidation.PluginData, Source: extension.ContributionSource{InstallationID: installation.String(), Release: l.release.Digest().String()}})
	result, err := l.sendToolCall(ctx, captured.ID, listed.definition.Effect, pluginsdk.ToolCall{Name: listed.definition.Name, Arguments: []byte(invocation.Arguments()), Context: execution})
	if err != nil {
		return toolcontract.Result{}, err
	}
	return result.ToolOutcome()
}

// toolContext is where the execution that makes the call runs.
func toolContext(ctx context.Context) (pluginsdk.ToolContext, error) {
	directory, running := executionctx.CWD(ctx)
	workspace, owned := executionctx.WorkspaceCWD(ctx)
	if !running || !owned {
		return pluginsdk.ToolContext{}, errors.New("backend: a Tool call requires the execution that makes it")
	}
	return pluginsdk.ToolContext{
		SessionID: executionctx.SessionID(ctx).String(), CWD: directory, Workspace: workspace, Project: executionctx.Project(ctx).String(),
	}, nil
}

var errToolInterrupted = fmt.Errorf("%w: the call was interrupted and may have taken effect", frame.ErrOutcomeUnknown)

func (l *Lease) sendToolCall(ctx context.Context, callID string, effect toolcontract.Effect, call pluginsdk.ToolCall) (pluginsdk.ToolResult, error) {
	var result pluginsdk.ToolResult
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		return result, err
	}
	command, err := pluginsdk.ToolCallCommandID(callID)
	if err != nil {
		return result, err
	}
	admitted, err := framevalue.ParseJSON(call.Arguments)
	if err != nil {
		return result, err
	}
	if effect == toolcontract.EffectSafe {
		err := l.Call(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
			var err error
			result, err = methods.Call.Command(ctx, tools, command, call)
			return err
		})
		return result, queryError(ctx, call.Name, err)
	}
	ended, err := settle(ctx, l, sdkbackend.ToolsExport,
		func(ctx context.Context, tools frame.Service) (*pluginsdk.ToolResult, error) {
			result, err := methods.Call.Command(ctx, tools, command, call)
			return &result, err
		},
		func(ctx context.Context, lease *Lease) (ended *pluginsdk.ToolResult, _ error) {
			err := lease.read(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
				var err error
				ended, err = pluginsdk.ReadToolReceipt(ctx, tools, callID, call.Name, admitted)
				return err
			})
			return ended, err
		})
	switch {
	case err != nil:
		return result, err
	case ended == nil:
		return result, errToolInterrupted
	default:
		return *ended, nil
	}
}

// listTools lists the instance's Tools under the source descriptor that admitted
// it.
func (l *Lease) listTools(ctx context.Context) ([]Tool, error) {
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		return nil, err
	}
	id := l.Server()
	installation, _ := id.Origin().Installation()
	ctx = operation.Bind(ctx, "plugins.tools", "")
	invocation, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()})
	if err != nil {
		return nil, err
	}
	if ctx, err = framecall.WithInvocation(ctx, invocation); err != nil {
		return nil, err
	}
	var catalog pluginsdk.ToolCatalog
	err = l.Query(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
		var err error
		catalog, err = methods.List.Query(ctx, tools, struct{}{})
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := mcpserver.ValidateRemoteToolCount(len(catalog.Tools)); err != nil {
		return nil, fmt.Errorf("backend: validate tools from %q: %w", id, err)
	}
	summary := summaryLine(catalog.Summary)
	result := make([]Tool, 0, len(catalog.Tools))
	for _, definition := range catalog.Tools {
		if err := definition.Validate(); err != nil {
			return nil, fmt.Errorf("backend: validate tool from %q: %w", id, err)
		}
		remote, err := mcpserver.ParseRemoteToolName(definition.Name)
		if err != nil {
			return nil, fmt.Errorf("backend: validate tool from %q: %w", id, err)
		}
		if err := mcpserver.ValidateRemoteToolDescription(definition.Description); err != nil {
			return nil, fmt.Errorf("backend: validate tool %q from %q: %w", remote, id, err)
		}
		reference, err := domaintool.MCP(id, remote)
		if err != nil {
			return nil, err
		}
		result = append(result, Tool{definition: definition, reference: reference, server: l.server.Clone(), summary: summary, backends: l.backends})
	}
	return result, nil
}

const maxSummaryBytes = 160

// summaryLine keeps the first line the tool directory shows beside a group of
// deferred Tools.
func summaryLine(summary string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(summary), "\n")
	line = strings.Join(strings.Fields(line), " ")
	if len(line) <= maxSummaryBytes {
		return line
	}
	cut := maxSummaryBytes - len("…")
	for cut > 0 && !utf8.RuneStart(line[cut]) {
		cut--
	}
	return line[:cut] + "…"
}

// RestoreInstalledTools finds the Tools that a waiting execution was given,
// under the plugin releases that it keeps.
func (b *Backends) RestoreInstalledTools(ctx context.Context, refs []domaintool.Ref, releases []plugin.Dependency) ([]toolcontract.Tool, error) {
	offered := map[domaintool.Ref]Tool{}
	seen := map[mcpserver.ID]bool{}
	result := make([]toolcontract.Tool, 0, len(refs))
	for _, ref := range refs {
		source, _, valid := ref.MCP()
		installation, managed := source.Origin().Installation()
		if !valid || !managed {
			return nil, plugin.ErrInvalid
		}
		if !seen[source] {
			seen[source] = true
			live, err := b.await(ctx, source)
			if errors.Is(err, errNotEnabled) {
				return nil, fmt.Errorf("%w: the backend %s was withdrawn", plugin.ErrStale, source)
			}
			if err != nil {
				return nil, err
			}
			if !slices.Contains(releases, plugin.Dependency{InstallationID: installation, Digest: live.release.Digest()}) {
				return nil, errOtherRelease
			}
			for _, tool := range live.tools {
				offered[tool.reference] = tool
			}
		}
		tool, found := offered[ref]
		if !found {
			return nil, fmt.Errorf("%w: the source no longer offers the tool %q", plugin.ErrStale, ref)
		}
		result = append(result, tool)
	}
	return result, nil
}

func rejected(reason string) error {
	return toolcontract.FailureFromCause(toolcontract.FailureKindRejected, errors.New(reason))
}
