package backend

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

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

// ConcurrencyPolicy lets calls of a Tool that changes no state overlap.
func (t Tool) ConcurrencyPolicy() func(toolcontract.Invocation) (string, bool) {
	if t.definition.Effect != toolcontract.EffectSafe {
		return nil
	}
	return func(toolcontract.Invocation) (string, bool) { return "", true }
}

func (t Tool) InstallationActivation() (plugin.Activation, error) {
	if t.held != nil {
		return t.held.activation, nil
	}
	return t.instance.activation, nil
}

func (t Tool) Call(ctx context.Context, invocation toolcontract.Invocation) (_ toolcontract.Result, err error) {
	if err := t.admit(ctx); err != nil {
		return toolcontract.Result{}, err
	}
	lease := t.held
	if lease == nil {
		if lease, err = t.borrowListed(ctx); err != nil {
			return toolcontract.Result{}, err
		}
		defer func() { err = errors.Join(err, lease.Close()) }()
	}
	return lease.callTool(ctx, t, invocation)
}

// CallActivation calls the Tool through the original binding a waiting
// execution captured, provided that binding still lists the same contract.
func (t Tool) CallActivation(ctx context.Context, activation plugin.Activation, invocation toolcontract.Invocation) (_ toolcontract.Result, err error) {
	lease, err := t.backends.BorrowActivation(ctx, t.server.ID(), activation)
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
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
	if !sameContract(t.definition, tools[index].definition) {
		return toolcontract.Result{}, plugin.ErrStale
	}
	original := tools[index]
	original.held = lease
	return original.Call(ctx, invocation)
}

func (t Tool) borrowListed(ctx context.Context) (*Lease, error) {
	lease, err := t.backends.borrowBinding(ctx, t.server.ID(), t.instance.plan, t.instance.activation)
	if err != nil {
		return nil, unavailable(t.server.ID(), err)
	}
	if lease.process.ID != t.instance.ID {
		return nil, unavailable(t.server.ID(), errors.Join(ErrUnavailable, lease.Close()))
	}
	return lease, nil
}

// admit refuses a call whose source authority or connection changed after
// the model saw the Tool.
func (t Tool) admit(ctx context.Context) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	current, found, err := t.backends.config.Servers.Dispatchable(ctx, t.server.ID())
	if cause := frame.ContextError(ctx); cause != nil {
		return errors.Join(err, cause)
	}
	if err != nil {
		return failed(err, "current source authority could not be verified")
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

func (l *Lease) callTool(ctx context.Context, listed Tool, invocation toolcontract.Invocation) (_ toolcontract.Result, err error) {
	installation, _ := l.id.Origin().Installation()
	captured, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()})
	if err != nil {
		return toolcontract.Result{}, err
	}
	ctx, err = framecall.WithInvocation(ctx, captured)
	if err != nil {
		return toolcontract.Result{}, err
	}
	l.backends.mu.Lock()
	prepare := l.backends.prepare
	l.backends.mu.Unlock()
	if prepare == nil {
		return toolcontract.Result{}, errors.New("backend: Tool calls are not prepared")
	}
	snapshot, server, err := enabledUnit(ctx, l.backends.config.Installations, l.root, plugins.BackendServer)
	if err != nil {
		return toolcontract.Result{}, plugins.FrameworkError(err)
	}
	toolContext, scoped, release, err := prepare(ctx, snapshot.Selected, server, listed.definition.Name)
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer l.backends.config.Publish.Notify(invalidation.Notice{Resource: invalidation.PluginData})
	if release != nil {
		defer func() { err = errors.Join(err, release()) }()
	}
	id, err := pluginsdk.ToolCallCommandID(captured.ID)
	if err != nil {
		return toolcontract.Result{}, err
	}
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		return toolcontract.Result{}, err
	}
	var result pluginsdk.ToolResult
	err = l.Call(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
		var err error
		result, err = methods.Call.Command(ctx, tools, id, pluginsdk.ToolCall{Name: listed.definition.Name, Arguments: invocation.Arguments(), Context: toolContext})
		return err
	}, scoped...)
	if err != nil {
		return toolcontract.Result{}, err
	}
	return result.ToolOutcome()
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
	err = l.Call(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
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

func sameContract(original, current toolcontract.Definition) bool {
	left, leftErr := framevalue.EncodeJSON(original)
	right, rightErr := framevalue.EncodeJSON(current)
	return leftErr == nil && rightErr == nil && left == right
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
		server, found, err := b.config.Servers.Dispatchable(ctx, source)
		if err != nil {
			return nil, nil, err
		}
		if !found || !server.Enabled {
			return nil, nil, fmt.Errorf("%w: original backend %s was withdrawn", plugin.ErrStale, source)
		}
		installation, _ := source.Origin().Installation()
		release, _, _ := server.Source.Release()
		activation, err := plugins.OriginalActivation(activations, installation, release, source.Name())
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
	failure, err := toolcontract.NewFailure(toolcontract.FailureConfig{Kind: toolcontract.FailureKindRejected, Output: toolcontract.NewTextOutput(reason)})
	if err != nil {
		return err
	}
	return failure
}

func failed(cause error, reason string) error {
	failure, err := toolcontract.NewFailure(toolcontract.FailureConfig{Kind: toolcontract.FailureKindFailed, Cause: cause, Output: toolcontract.NewTextOutput(reason)})
	if err != nil {
		return err
	}
	return failure
}
