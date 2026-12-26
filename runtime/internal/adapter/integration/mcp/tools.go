package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	"github.com/Tangerg/scope/agent/interaction"
	toolcontract "github.com/Tangerg/scope/core/tool"
	scopemcp "github.com/Tangerg/scope/mcp"
)

func sourceTools(ctx context.Context, owner *connections, descriptor mcpserver.Server, session *sdk.ClientSession) ([]listedTool, error) {
	ctx, cancel := answering(ctx, descriptor)
	defer cancel()
	server := descriptor.Name
	source := scopemcp.ToolSource{Name: server.String(), Session: session}
	tools := scopemcp.DiscoverTools(ctx, []scopemcp.ToolSource{source}, scopemcp.ToolDiscoveryConfig{
		// An external server's annotation is an untrusted hint.
		EffectPolicy: func(string, string, sdk.ToolAnnotations) toolcontract.Effect {
			return toolcontract.EffectUnsafe
		},
		ConcurrencyPolicy: scopemcp.AnnotatedReadOnlyConcurrencyPolicy,
	})
	captured, authority := descriptor.Clone(), descriptor.AuthorityFingerprint()
	var instructions string
	if initialized := session.InitializeResult(); initialized != nil {
		instructions = initialized.Instructions
	}
	var result []listedTool
	for executable, err := range tools {
		if err != nil {
			return nil, errors.Join(authorizationFailure(descriptor, err), frame.ContextError(ctx))
		}
		if err := domaintool.ValidateCount(len(result) + 1); err != nil {
			return nil, fmt.Errorf("mcp: validate tools from server %q: %w", server, err)
		}
		_, name := executable.Identity()
		ref, err := domaintool.MCP(server, name)
		if err != nil {
			return nil, fmt.Errorf("mcp: validate tools from server %q: %w", server, err)
		}
		definition := executable.Definition()
		if err := domaintool.ValidateDefinition(definition); err != nil {
			return nil, fmt.Errorf("mcp: validate tools from server %q: %w", server, err)
		}
		declaration, err := framevalue.EncodeJSON(definition)
		if err != nil {
			return nil, fmt.Errorf("mcp: encode tool %q from server %q: %w", name, server, err)
		}
		result = append(result, listedTool{
			Tool: executable, identity: domaintool.Identity{Ref: ref, Authority: authority}, declaration: declaration, instructions: instructions,
			server: captured, owner: owner, session: session,
		})
	}
	return result, nil
}

// listedTool is a Tool as one session of its server listed it.
type listedTool struct {
	toolcontract.Tool
	identity       domaintool.Identity
	declaration    framevalue.JSON
	instructions   string
	server         mcpserver.Server
	owner          *connections
	session        *sdk.ClientSession
	catalogVersion uint64
}

func (t listedTool) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	result, err := t.Tool.Call(ctx, invocation)
	// External clients advertise no form support. Run prompts have a different continuation contract.
	if err == nil && result.InputRequest != nil {
		return toolcontract.Result{}, scopemcp.ErrIncompleteResult
	}
	return result, err
}

func (t listedTool) sameDispatchContract(current listedTool, invocation toolcontract.Invocation) bool {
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

func (t listedTool) ConcurrencyPolicy() func(toolcontract.Invocation) (string, bool) {
	if declared, ok := t.Tool.(interaction.ConcurrentTool); ok {
		return declared.ConcurrencyPolicy()
	}
	return nil
}
