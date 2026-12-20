package delivery

import (
	"context"
	"errors"
	"fmt"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ListGuidance(ctx context.Context, in protocol.ListGuidanceRequest) (*protocol.Page[protocol.Guidance], error) {

	size, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	guidance, err := s.workspaceDiscovery.Guidance(ctx, in.WorkspaceID)
	if errors.Is(err, workspaceapp.ErrCWDUnavailable) {
		return nil, protocol.ErrNotFound
	}
	if err != nil {
		return nil, wireWorkspaceError(err)
	}
	// Keep the original source order across pages and reject mixing two cascades.
	filter := []string{in.WorkspaceID, protocol.ContentDigest([]byte(guidance.Text))}
	return frozenPage(ctx, s, guidanceList, filter, in.Cursor, size, func() ([]protocol.Guidance, error) {
		rows := make([]protocol.Guidance, 0, len(guidance.Files))
		for _, doc := range guidance.Files {
			scope, ok := presentAgentDocScope(doc.Scope)
			if !ok {
				return nil, fmt.Errorf("guidance.list: unsupported document scope %q", doc.Scope)
			}
			rows = append(rows, protocol.Guidance{RootID: doc.RootID, Path: doc.Path, Scope: scope, Version: protocol.ContentDigest([]byte(doc.Content)), Active: true})
		}
		return rows, nil
	})
}

func presentAgentDocScope(scope workspaceapp.AgentDocScope) (protocol.GuidanceScope, bool) {
	switch scope {
	case workspaceapp.AgentDocScopeCWD:
		return protocol.GuidanceScopeCWD, true
	case workspaceapp.AgentDocScopeRepositoryRoot:
		return protocol.GuidanceScopeRepositoryRoot, true
	case workspaceapp.AgentDocScopeHome:
		return protocol.GuidanceScopeHome, true
	default:
		return "", false
	}
}
