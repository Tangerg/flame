package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type AuthoringContext struct{ runtime *Connection }

func (a *AuthoringContext) Documents(ctx context.Context, workspacePath string) ([]protocol.AgentDoc, error) {
	r := a.runtime
	page, err := r.client.ListAgentDocs(ctx, protocol.WorkspaceQuery{
		Workspace: protocol.WorkspaceRef{Path: workspacePath},
	}, r.callOptions())
	if err != nil {
		return nil, classifyError(err)
	}
	documents, err := requireCompletePage("list agent documents", page)
	if err != nil {
		return nil, err
	}
	if err := requireUniqueIdentities("list agent documents", documents, func(document protocol.AgentDoc) string {
		return document.Path
	}); err != nil {
		return nil, err
	}
	previousPhase := -1
	for _, document := range documents {
		phase := agentDocumentRenderPhase(document.Scope)
		if phase < previousPhase {
			return nil, runtimeContractViolation(
				"list agent documents returned scope %q after a later render phase",
				document.Scope,
			)
		}
		previousPhase = phase
	}
	return documents, nil
}

func agentDocumentRenderPhase(scope protocol.AgentDocScope) int {
	switch scope {
	case protocol.AgentDocScopeHome:
		return 0
	case protocol.AgentDocScopeRepositoryRoot:
		return 1
	case protocol.AgentDocScopeCWD:
		return 2
	default:
		return -1
	}
}
