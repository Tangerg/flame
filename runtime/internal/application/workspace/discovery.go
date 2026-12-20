package workspace

import (
	"context"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/samber/lo"
)

type Discovery struct {
	scope     *Scope
	sessions  workspaceCatalog
	locations workspaceLocations
	agentDocs agentDocFinder
}

type workspaceCatalog interface {
	RegisterWorkspace(context.Context, session.Workspace) error
	Workspace(context.Context, string) (session.Workspace, error)
	WorkspaceUsage(context.Context, CatalogRead) ([]SessionUsage, error)
}

type SessionUsage struct {
	Workspace    session.Workspace
	SessionCount int
	LastActiveAt time.Time
}

type workspaceLocations interface {
	Resolve(path string) (Info, error)
	Bind(path string) (session.Workspace, error)
}

func NewDiscovery(scope *Scope, sessions workspaceCatalog, locations workspaceLocations, agentDocs agentDocFinder) (*Discovery, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{name: "scope", value: scope},
		{name: "session usage reader", value: sessions},
		{name: "workspace locations", value: locations},
		{name: "agent document finder", value: agentDocs},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("workspace: discovery %s is required", required.name)
		}
	}
	return &Discovery{scope: scope, sessions: sessions, locations: locations, agentDocs: agentDocs}, nil
}

type CatalogRead struct {
	ProjectID, WorkspaceID string
	AfterID                string
	AfterActivity          int64
	Limit                  int
}

type Summary struct {
	SessionUsage
	DirectoryInspection
}

// Registration stores an address, not permission to use its future occupant.
func (d *Discovery) Resolve(ctx context.Context, rootID, path string) (Summary, error) {
	if rootID != "" {
		bound, err := d.Require(ctx, rootID)
		if err != nil {
			return Summary{}, err
		}
		if path != "" {
			if !filepath.IsLocal(path) {
				return Summary{}, ErrPathOutsideRoot
			}
			rel, err := d.scope.paths.ResolveExistingInRoot(bound.Path(), path)
			if err != nil {
				return Summary{}, err
			}
			path = filepath.Join(bound.Path(), rel)
		} else {
			path = bound.Path()
		}
	} else if path == "" {
		path = d.scope.defaultWorkspacePath
	}
	value, err := d.locations.Bind(path)
	if err != nil {
		return Summary{}, err
	}
	if rootID != "" {
		root, err := d.Require(ctx, rootID)
		if err != nil {
			return Summary{}, err
		}
		if _, err = d.scope.paths.ResolveInRoot(root.Path(), value.Path()); err != nil {
			return Summary{}, err
		}
	}
	if err := d.sessions.RegisterWorkspace(ctx, value); err != nil {
		return Summary{}, err
	}
	page, err := d.Workspaces(ctx, "", value.ID(), "", 1)
	if err != nil {
		return Summary{}, err
	}
	if len(page.Rows) != 1 {
		return Summary{}, ErrCWDUnavailable
	}
	return page.Rows[0], nil
}

func (d *Discovery) Require(ctx context.Context, id string) (session.Workspace, error) {
	if id == "" {
		return d.locations.Bind(d.scope.defaultWorkspacePath)
	}
	value, err := d.sessions.Workspace(ctx, id)
	if err != nil {
		return session.Workspace{}, err
	}
	observed, err := d.locations.Bind(value.Path())
	if err != nil {
		return session.Workspace{}, err
	}
	if observed != value {
		return session.Workspace{}, ErrPathOutsideRoot
	}
	return value, nil
}

func (d *Discovery) Workspaces(ctx context.Context, projectID, workspaceID, cursor string, limit int) (pagination.Page[Summary], error) {
	const name = "workspaces"
	filters := []string{projectID, workspaceID}
	var empty pagination.Page[Summary]
	key, err := pagination.Decode(cursor, name, filters)
	if err != nil {
		return empty, err
	}
	read := CatalogRead{ProjectID: projectID, WorkspaceID: workspaceID, Limit: limit + 1}
	if len(key) > 0 {
		if len(key) != 2 || key[1] == "" {
			return empty, pagination.ErrInvalidCursor
		}
		read.AfterActivity, err = strconv.ParseInt(key[0], 10, 64)
		if err != nil {
			return empty, pagination.ErrInvalidCursor
		}
		read.AfterID = key[1]
	}
	usage, err := d.sessions.WorkspaceUsage(ctx, read)
	if err != nil {
		return empty, err
	}
	page, err := pagination.PageOf(usage, limit, name, filters, func(u SessionUsage) []string {
		return []string{strconv.FormatInt(u.LastActiveAt.UnixNano(), 10), u.Workspace.ID()}
	})
	if err != nil {
		return empty, err
	}
	out := pagination.Page[Summary]{NextCursor: page.NextCursor, Rows: make([]Summary, 0, len(page.Rows))}
	for _, value := range page.Rows {
		observed, err := d.locations.Resolve(value.Workspace.Path())
		if err != nil && !errors.Is(err, ErrCWDUnavailable) {
			return empty, err
		}
		info := observed.DirectoryInspection
		if err != nil || !info.Missing && info.ID != value.Workspace.ID() {
			info = DirectoryInspection{Replaced: true}
		}
		out.Rows = append(out.Rows, Summary{SessionUsage: value, DirectoryInspection: info})
	}
	return out, nil
}

type AgentDoc struct {
	Path  string
	Scope AgentDocScope
}

type agentDocFinder interface {
	Find(ctx context.Context, cwd, home string) ([]AgentDocFile, error)
}

func (d *Discovery) AgentDocs(ctx context.Context, cwd string) ([]AgentDoc, error) {
	root, err := d.scope.ResolveRoot(cwd)
	if err != nil {
		return nil, err
	}
	files, err := d.agentDocs.Find(ctx, root, d.scope.userHome)
	if err != nil {
		return nil, err
	}
	if err := ValidateAgentDocumentCascade(files); err != nil {
		return nil, err
	}
	docs := make([]AgentDoc, 0, len(files))
	for _, file := range files {
		switch file.Scope {
		case AgentDocScopeHome, AgentDocScopeRepositoryRoot, AgentDocScopeCWD:
			docs = append(docs, AgentDoc{Path: file.Path, Scope: file.Scope})
		default:
			return nil, fmt.Errorf("workspace: unsupported agent document scope %q", file.Scope)
		}
	}
	return docs, nil
}
