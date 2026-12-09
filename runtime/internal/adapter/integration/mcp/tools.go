package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/agent/interaction"
	"github.com/Tangerg/scope/core/metadata"
	toolcontract "github.com/Tangerg/scope/core/tool"
	scopemcp "github.com/Tangerg/scope/mcp"
)

// A Tool keeps the source reference admitted at discovery, including across model aliases.
type Tool interface {
	toolcontract.Tool
	ToolRef() domaintool.Ref
	MCPSource() mcpserver.Source
	SourceFingerprint() framevalue.Digest
}

func sourceTools(ctx context.Context, owner *connections, descriptor mcpserver.Server, session *sdk.ClientSession) ([]Executable, error) {
	if descriptor.OnDemand {
		return nil, nil
	}
	server := descriptor.ID()
	source := scopemcp.ToolSource{Name: descriptor.Name.String(), Session: session}
	callKey := &sourceCallMetadata{}
	tools, err := scopemcp.DiscoverTools(ctx, []scopemcp.ToolSource{source}, scopemcp.ToolDiscoveryConfig{
		// An installed package's read-only declaration is its own Tool contract;
		// any other server's annotation is an untrusted hint.
		EffectPolicy: func(_, _ string, annotations sdk.ToolAnnotations) toolcontract.Effect {
			if _, installed := server.Origin().Installation(); installed && annotations.ReadOnlyHint {
				return toolcontract.EffectSafe
			}
			return toolcontract.EffectUnsafe
		},
		ConcurrencyPolicy: scopemcp.AnnotatedReadOnlyConcurrencyPolicy,
		RequestMeta: func(ctx context.Context, _ toolcontract.Invocation) sdk.Meta {
			captured, _ := ctx.Value(callKey).(sdk.Meta)
			return sdk.Meta(metadata.Map(captured).Clone())
		},
	})
	if err != nil {
		return nil, err
	}
	if err := mcpserver.ValidateRemoteToolCount(len(tools)); err != nil {
		return nil, fmt.Errorf("mcp: validate tools from server %q: %w", server, err)
	}
	captured := descriptor.Clone()
	summary := serverSummary(session)
	result := make([]Executable, 0, len(tools))
	for _, executable := range tools {
		identity, ok := executable.(interface{ MCPToolIdentity() (string, string) })
		if !ok {
			return nil, fmt.Errorf("mcp: tool from server %q has no remote identity", server)
		}
		_, name := identity.MCPToolIdentity()
		remote, err := mcpserver.ParseRemoteToolName(name)
		if err != nil {
			return nil, fmt.Errorf("mcp: validate tool from server %q: %w", server, err)
		}
		ref, err := domaintool.MCP(server, remote)
		if err != nil {
			return nil, err
		}
		definition := executable.Definition()
		if err := mcpserver.ValidateRemoteToolDescription(definition.Description); err != nil {
			return nil, fmt.Errorf("mcp: validate tool %q from server %q: %w", remote, server, err)
		}
		declaration, err := framevalue.EncodeJSON(definition)
		if err != nil {
			return nil, fmt.Errorf("mcp: encode tool %q from server %q: %w", remote, server, err)
		}
		result = append(result, Executable{
			Tool: executable, reference: ref, declaration: declaration, summary: summary,
			server: captured, owner: owner, session: session, callKey: callKey,
		})
	}
	return result, nil
}

const maxServerSummaryBytes = 160

// The tool directory shows a server's own first instruction line so a model can
// tell what a group of deferred tools is for before loading any of them.
func serverSummary(session *sdk.ClientSession) string {
	if session == nil {
		return ""
	}
	initialized := session.InitializeResult()
	if initialized == nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(initialized.Instructions), "\n")
	line = strings.Join(strings.Fields(line), " ")
	if len(line) <= maxServerSummaryBytes {
		return line
	}
	cut := maxServerSummaryBytes - len("…")
	for cut > 0 && !utf8.RuneStart(line[cut]) {
		cut--
	}
	return line[:cut] + "…"
}

type sourceCallMetadata struct{ _ byte }

type Executable struct {
	toolcontract.Tool
	reference      domaintool.Ref
	declaration    framevalue.JSON
	summary        string
	server         mcpserver.Server
	owner          *connections
	session        *sdk.ClientSession
	held           *BorrowedSession
	catalogVersion uint64
	callKey        *sourceCallMetadata
	callMetadata   sdk.Meta
}

func (t Executable) Call(ctx context.Context, invocation toolcontract.Invocation) (_ toolcontract.Result, err error) {
	borrowed, err := t.BorrowSession(ctx)
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer func() { err = errors.Join(err, borrowed.Close()) }()
	callCtx := borrowed.Context()
	if t.callKey != nil {
		callCtx = context.WithValue(callCtx, t.callKey, t.callMetadata)
	}
	return t.Tool.Call(callCtx, invocation)
}

func (t Executable) Current() bool {
	if t.held != nil {
		return t.held.ctx.Err() == nil
	}
	return t.owner != nil && t.owner.current(t.server.ID(), t.session, t.catalogVersion)
}

func (t Executable) sameDispatchContract(current Executable, invocation toolcontract.Invocation) bool {
	if t.declaration != current.declaration {
		return false
	}
	originalPolicy, currentPolicy := t.ConcurrencyPolicy(), current.ConcurrencyPolicy()
	if originalPolicy == nil || currentPolicy == nil {
		return originalPolicy == nil && currentPolicy == nil
	}
	originalKey, originalConcurrent := originalPolicy(invocation)
	currentKey, currentConcurrent := currentPolicy(invocation)
	return originalKey == currentKey && originalConcurrent == currentConcurrent
}

func (t Executable) WithCallMetadata(params sdk.ParamsBase) Executable {
	combined := metadata.Map(t.callMetadata).Clone()
	if combined == nil {
		combined = make(metadata.Map)
	}
	for key, value := range params.Meta {
		combined[key] = append([]byte(nil), value...)
	}
	t.callMetadata = sdk.Meta(combined)
	return t
}

func (t Executable) ToolRef() domaintool.Ref     { return t.reference }
func (t Executable) MCPSource() mcpserver.Source { return t.server.Source }
func (t Executable) ServerSummary() string       { return t.summary }

func (t Executable) ConcurrencyPolicy() func(toolcontract.Invocation) (string, bool) {
	if declared, ok := t.Tool.(interaction.ConcurrentTool); ok {
		return declared.ConcurrencyPolicy()
	}
	return nil
}

func (t Executable) SourceFingerprint() framevalue.Digest { return t.server.AuthorityFingerprint() }

func (t Executable) BorrowSession(ctx context.Context) (*BorrowedSession, error) {
	if t.held != nil {
		if t.held.ctx.Err() != nil {
			return nil, ErrUnavailable
		}
		work, err := t.held.managed.use.Lifetime().Enter(ctx)
		if err != nil {
			return nil, err
		}
		borrowed := &BorrowedSession{ctx: work.Context(), session: t.session, work: work, managed: t.held.managed}
		borrowed.ctx = context.WithValue(borrowed.ctx, borrowContextKey{}, borrowed)
		return borrowed, nil
	}
	if !t.Current() {
		return nil, ErrUnavailable
	}
	return t.owner.borrowSession(ctx, t.session)
}

func (t Executable) InstallationActivation() (plugin.Activation, error) {
	if t.held != nil {
		return t.held.Activation()
	}
	if t.owner == nil {
		return plugin.Activation{}, ErrUnavailable
	}
	return t.owner.activation(t.session)
}
