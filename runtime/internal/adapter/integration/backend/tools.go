package backend

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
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

// Tool is one model Tool a backend instance listed. It keeps the source
// reference admitted at listing, including across model aliases.
type Tool struct {
	definition toolcontract.Definition
	reference  domaintool.Ref
	server     mcpserver.Server
	summary    string
	backends   *Backends
	// instance is the live instance that listed the Tool; held is the original
	// binding a restored Tool calls instead.
	instance *instance
	held     *Lease
}

func (t Tool) Definition() toolcontract.Definition  { return t.definition }
func (t Tool) ToolRef() domaintool.Ref              { return t.reference }
func (t Tool) MCPSource() mcpserver.Source          { return t.server.Source }
func (t Tool) SourceFingerprint() framevalue.Digest { return t.server.AuthorityFingerprint() }
func (t Tool) ServerSummary() string                { return t.summary }

func (t Tool) InstallationActivation() (plugin.Activation, error) {
	if t.held != nil {
		return t.held.activation, nil
	}
	return t.instance.activation, nil
}

func (t Tool) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	if err := t.admit(ctx); err != nil {
		return toolcontract.Result{}, err
	}
	if t.held != nil {
		return t.held.callTool(ctx, t, invocation)
	}
	lease, err := t.backends.borrowInstance(ctx, t.server.ID(), t.instance)
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer lease.Release(ctx)
	return lease.callTool(ctx, t, invocation)
}

// CallActivation calls the Tool through the original binding a waiting
// execution captured, provided that binding still lists the same contract.
func (t Tool) CallActivation(ctx context.Context, activation plugin.Activation, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	lease, err := t.backends.BorrowActivation(ctx, t.server.ID(), activation)
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer lease.Release(ctx)
	if lease.fingerprint != t.server.AuthorityFingerprint() {
		return toolcontract.Result{}, plugin.ErrStale
	}
	tools, err := lease.tools(ctx, t.server)
	if err != nil {
		return toolcontract.Result{}, err
	}
	index := slices.IndexFunc(tools, func(candidate Tool) bool { return candidate.reference == t.reference })
	if index < 0 {
		return toolcontract.Result{}, ErrUnavailable
	}
	if !domaintool.SameDefinition(t.definition, tools[index].definition) {
		return toolcontract.Result{}, plugin.ErrStale
	}
	original := tools[index]
	original.held = lease
	return original.Call(ctx, invocation)
}

// admit refuses a call whose source authority or connection changed after
// the model saw the Tool.
func (t Tool) admit(ctx context.Context) error {
	current, found, err := t.backends.config.Servers.Definition(ctx, t.server.ID())
	if err != nil {
		return fmt.Errorf("current source authority could not be verified: %w", err)
	}
	if !found || !current.Enabled {
		return rejected("source authority is no longer admitted")
	}
	if !t.server.SameConnection(current) {
		return rejected("source configuration is no longer current")
	}
	if t.held != nil {
		return nil
	}
	t.backends.mu.Lock()
	live := t.backends.entries[t.server.ID()]
	listed := live != nil && live.live == t.instance
	t.backends.mu.Unlock()
	if !listed {
		return rejected("source connection is no longer current")
	}
	return nil
}

func (l *Lease) callTool(ctx context.Context, listed Tool, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	installation, _ := l.id.Origin().Installation()
	captured, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()})
	if err != nil {
		return toolcontract.Result{}, err
	}
	ctx, err = framecall.WithInvocation(ctx, captured)
	if err != nil {
		return toolcontract.Result{}, err
	}
	snapshot, _, err := enabledUnit(ctx, l.backends.config.Installations, l.root, plugins.BackendServer)
	if err != nil {
		return toolcontract.Result{}, plugins.FrameworkError(err)
	}
	execution, err := toolContext(ctx)
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer l.backends.config.Publish.Notify(invalidation.Notice{Resource: invalidation.PluginData, Source: extension.ContributionSource{InstallationID: installation.String(), Release: snapshot.Selected.Digest().String()}})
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

// tools lists the instance's Tools under the source descriptor that admitted it.
func (l *Lease) tools(ctx context.Context, server mcpserver.Server) ([]Tool, error) {
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		return nil, err
	}
	installation, _ := l.id.Origin().Installation()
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
		return nil, fmt.Errorf("backend: validate tools from %q: %w", l.id, err)
	}
	summary := summaryLine(catalog.Summary)
	result := make([]Tool, 0, len(catalog.Tools))
	for _, definition := range catalog.Tools {
		if err := definition.Validate(); err != nil {
			return nil, fmt.Errorf("backend: validate tool from %q: %w", l.id, err)
		}
		remote, err := mcpserver.ParseRemoteToolName(definition.Name)
		if err != nil {
			return nil, fmt.Errorf("backend: validate tool from %q: %w", l.id, err)
		}
		if err := mcpserver.ValidateRemoteToolDescription(definition.Description); err != nil {
			return nil, fmt.Errorf("backend: validate tool %q from %q: %w", remote, l.id, err)
		}
		reference, err := domaintool.MCP(l.id, remote)
		if err != nil {
			return nil, err
		}
		result = append(result, Tool{definition: definition, reference: reference, server: server.Clone(), summary: summary, backends: l.backends})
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

// RestoreInstalledTools rebuilds the Tools a waiting execution captured on
// their original bindings. Release closes those bindings.
func (b *Backends) RestoreInstalledTools(ctx context.Context, refs []domaintool.Ref, activations []plugin.Activation) (_ []toolcontract.Tool, _ func() error, err error) {
	sources, requested, err := restoredSources(refs)
	if err != nil {
		return nil, nil, err
	}
	var leases []*Lease
	release := sync.OnceValue(func() error {
		var closeErr error
		for index := len(leases) - 1; index >= 0; index-- {
			closeErr = errors.Join(closeErr, leases[index].Close())
		}
		return closeErr
	})
	defer func() {
		if err != nil {
			err = errors.Join(err, release())
		}
	}()
	restored := make(map[domaintool.Ref]toolcontract.Tool, len(refs))
	for _, source := range sources {
		server, found, err := b.config.Servers.Definition(ctx, source)
		if err != nil {
			return nil, nil, err
		}
		if !found || !server.Enabled {
			return nil, nil, fmt.Errorf("%w: original backend %s was withdrawn", plugin.ErrStale, source)
		}
		release, _, _ := server.Source.Release()
		activation, err := plugins.OriginalActivation(activations, source, release)
		if err != nil {
			return nil, nil, err
		}
		lease, err := b.BorrowActivation(ctx, source, activation)
		if err != nil {
			return nil, nil, err
		}
		leases = append(leases, lease)
		if lease.fingerprint != server.AuthorityFingerprint() {
			return nil, nil, plugin.ErrStale
		}
		tools, err := lease.tools(ctx, server)
		if err != nil {
			return nil, nil, err
		}
		for _, candidate := range tools {
			if _, wanted := requested[candidate.reference]; wanted {
				candidate.held = lease
				restored[candidate.reference] = candidate
			}
		}
	}
	result := make([]toolcontract.Tool, 0, len(refs))
	for _, ref := range refs {
		value, found := restored[ref]
		if !found {
			return nil, nil, fmt.Errorf("%w: original tool %q is absent", plugin.ErrStale, ref)
		}
		result = append(result, value)
	}
	return result, release, nil
}

func restoredSources(refs []domaintool.Ref) ([]mcpserver.ID, map[domaintool.Ref]struct{}, error) {
	var sources []mcpserver.ID
	requested := make(map[domaintool.Ref]struct{}, len(refs))
	for _, ref := range refs {
		source, _, valid := ref.MCP()
		if _, managed := source.Origin().Installation(); !valid || !managed {
			return nil, nil, plugin.ErrInvalid
		}
		if _, duplicate := requested[ref]; duplicate {
			return nil, nil, plugin.ErrInvalid
		}
		requested[ref] = struct{}{}
		if !slices.Contains(sources, source) {
			sources = append(sources, source)
		}
	}
	return sources, requested, nil
}

func rejected(reason string) error {
	return toolcontract.FailureFromCause(toolcontract.FailureKindRejected, errors.New(reason))
}
