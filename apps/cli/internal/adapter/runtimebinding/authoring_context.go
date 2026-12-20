package runtimebinding

import (
	"context"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) ListAgentDocuments(ctx context.Context, workspaceID string) ([]protocol.Guidance, error) {
	documents, err := catalogItems(func(q protocol.PageQuery) (*protocol.Page[protocol.Guidance], error) {
		return r.client.ListGuidance(ctx, protocol.ListGuidanceRequest{WorkspaceID: workspaceID, PageQuery: q})
	}, func(document protocol.Guidance) string { return document.Path })
	if err != nil {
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

func agentDocumentRenderPhase(scope protocol.GuidanceScope) int {
	switch scope {
	case protocol.GuidanceScopeHome:
		return 0
	case protocol.GuidanceScopeRepositoryRoot:
		return 1
	case protocol.GuidanceScopeCWD:
		return 2
	default:
		return -1
	}
}
