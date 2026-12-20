package delivery

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"path/filepath"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (s *Handler) ResolveWorkspace(ctx context.Context, in protocol.ResolveWorkspaceRequest) (*protocol.Workspace, error) {
	locator := in.Locator
	switch locator.Kind {
	case protocol.LocatorDefault:
		if locator.RootID != "" || locator.Path != "" {
			return nil, protocol.ErrInvalidParams
		}
	case protocol.LocatorHostPath:
		if locator.RootID != "" || !filepath.IsAbs(locator.Path) {
			return nil, protocol.ErrWorkspaceUnavailable
		}
	case protocol.LocatorRoot:
		if locator.RootID == "" {
			return nil, protocol.ErrInvalidParams
		}
	default:
		return nil, protocol.ErrInvalidParams
	}
	resolved, err := s.workspaceDiscovery.Resolve(ctx, locator.RootID, locator.Path)
	if err != nil {
		return nil, wireWorkspaceError(err)
	}
	out := s.presentWorkspace(resolved)
	return &out, nil
}

func (s *Handler) ListWorkspaces(ctx context.Context, in protocol.ListWorkspacesRequest) (*protocol.Page[protocol.Workspace], error) {
	limit, err := pagination.PageSize(in.Limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	page, err := s.workspaceDiscovery.Workspaces(ctx, in.ProjectID, in.WorkspaceID, in.Cursor, limit)
	if err != nil {
		return nil, wirePageError(err)
	}
	out := make([]protocol.Workspace, len(page.Rows))
	for i, value := range page.Rows {
		out[i] = s.presentWorkspace(value)
	}
	return protocol.NewPageWithCursor(out, page.NextCursor), nil
}

func (s *Handler) presentWorkspace(value workspaceapp.Summary) protocol.Workspace {
	id, path := value.Workspace.ID(), value.Workspace.Path()
	name := filepath.Base(path)
	out := protocol.Workspace{
		ID: id, Name: name, Root: protocol.Root{ID: id, Label: name, HostPath: path},
		Kind: protocol.WorkspaceLocal, State: protocol.WorkspaceReady,
		RepositoryID: value.RepositoryID, SessionCount: value.SessionCount,
	}
	if !value.LastActiveAt.IsZero() {
		out.LastActiveAt = &value.LastActiveAt
	}
	if value.Missing {
		out.State = protocol.WorkspaceStateMissing
	}
	if value.Replaced {
		out.State = protocol.WorkspaceUnavailable
	}
	out.IsolationAvailable = s.features.isolation && out.State == protocol.WorkspaceReady
	out.Version = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s/%s/%s/%s/%t/%d/%d", id, out.Kind, out.State, out.RepositoryID, out.IsolationAvailable, out.SessionCount, value.LastActiveAt.UnixNano())))
	return out
}
