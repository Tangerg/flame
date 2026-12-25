package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/agent/interaction"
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
	ctx, cancel := answering(ctx, descriptor)
	defer cancel()
	server := descriptor.ID()
	source := scopemcp.ToolSource{Name: descriptor.Name.String(), Session: session}
	tools := scopemcp.DiscoverTools(ctx, []scopemcp.ToolSource{source}, scopemcp.ToolDiscoveryConfig{
		// An external server's annotation is an untrusted hint.
		EffectPolicy: func(string, string, sdk.ToolAnnotations) toolcontract.Effect {
			return toolcontract.EffectUnsafe
		},
		ConcurrencyPolicy: scopemcp.AnnotatedReadOnlyConcurrencyPolicy,
	})
	captured := descriptor.Clone()
	summary := serverSummary(session)
	var result []Executable
	for executable, err := range tools {
		if err != nil {
			return nil, errors.Join(authorizationFailure(descriptor, err), frame.ContextError(ctx))
		}
		if err := mcpserver.ValidateRemoteToolCount(len(result) + 1); err != nil {
			return nil, fmt.Errorf("mcp: validate tools from server %q: %w", server, err)
		}
		_, name := executable.Identity()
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
			server: captured, owner: owner, session: session,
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

type Executable struct {
	toolcontract.Tool
	reference      domaintool.Ref
	declaration    framevalue.JSON
	summary        string
	server         mcpserver.Server
	owner          *connections
	session        *sdk.ClientSession
	catalogVersion uint64
}

func (t Executable) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	result, err := t.Tool.Call(ctx, invocation)
	// External clients advertise no form support. Run prompts have a different continuation contract.
	if err == nil && result.InputRequest != nil {
		return toolcontract.Result{}, scopemcp.ErrIncompleteResult
	}
	return result, err
}

func (t Executable) Current() bool {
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
