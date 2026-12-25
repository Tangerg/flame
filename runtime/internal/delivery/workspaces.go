package delivery

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (e *Endpoint) CaptureRoots(paths []string) (*operation.ReadGrant, error) {
	return e.target.workspaceDiscovery.CaptureRoots(paths)
}

func (s *Handler) ResolveWorkspace(ctx context.Context, in protocol.ResolveWorkspaceRequest) (*protocol.Workspace, error) {
	locator := in.Locator
	switch locator.Kind {
	case protocol.LocatorDefault:
		if locator.RootID != "" || locator.Path != "" {
			return nil, protocol.ErrInvalidParams
		}
	case protocol.LocatorHostPath:
		if locator.RootID != "" {
			return nil, protocol.ErrInvalidParams
		}
		if !filepath.IsAbs(locator.Path) {
			return nil, protocol.NewFailure(protocol.ErrWorkspaceUnavailable, "the path has to be absolute")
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
	out, err := s.presentWorkspace(ctx, resolved)
	return &out, err
}

func (s *Handler) ListWorkspaces(ctx context.Context, in protocol.ListWorkspacesRequest) (*protocol.Page[protocol.Workspace], error) {
	limit, position, err := s.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	page, err := s.workspaceDiscovery.Workspaces(ctx, in.ProjectID, in.WorkspaceID, position, limit)
	if err != nil {
		return nil, wireWorkspaceError(wirePageError(err))
	}
	out := make([]protocol.Workspace, len(page.Rows))
	for i, value := range page.Rows {
		out[i], err = s.presentWorkspace(ctx, value)
		if err != nil {
			return nil, err
		}
	}
	return protocol.NewPageWithCursor(out, s.pageCursor(ctx, page.NextCursor)), nil
}

func (s *Handler) presentWorkspace(ctx context.Context, value workspaceapp.Summary) (protocol.Workspace, error) {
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
	if operation.GrantFrom(ctx) != nil {
		out.Root.HostPath = ""
	} else {
		state, err := s.taskWorktrees.Classify(value.Workspace)
		if err != nil {
			return protocol.Workspace{}, err
		}
		if state != 0 {
			out.Kind = protocol.WorkspaceTask
			switch state {
			case workspaceapp.Released:
				out.State = protocol.WorkspaceReleased
			case workspaceapp.Ready:
			default:
				out.State = protocol.WorkspaceUnavailable
			}
		}
		out.IsolationAvailable = s.features.isolation && out.State == protocol.WorkspaceReady
	}
	out.Version = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s/%s/%s/%s/%t/%d/%d", id, out.Kind, out.State, out.RepositoryID, out.IsolationAvailable, out.SessionCount, value.LastActiveAt.UnixNano())))
	return out, nil
}
