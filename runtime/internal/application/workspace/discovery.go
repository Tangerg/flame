package workspace

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/pagination"

	"github.com/samber/lo"
)

type Discovery struct {
	defaultRoot session.Workspace
	scope       *Scope
	sessions    workspaceCatalog
	locations   workspaceLocations
	agentDocs   agentDocFinder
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
	d := &Discovery{scope: scope, sessions: sessions, locations: locations, agentDocs: agentDocs}
	root, err := locations.Bind(scope.defaultWorkspacePath)
	if errors.Is(err, ErrCWDUnavailable) {
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	d.defaultRoot = root
	return d, nil
}

func (d *Discovery) CaptureRoots(paths []string) (*operation.ReadGrant, error) {
	roots := make([]session.Workspace, 0, len(paths))
	seen := make(map[string]bool)
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return nil, errors.New("workspace: authorized roots must be absolute directories")
		}
		value, err := d.locations.Bind(path)
		if err != nil {
			return nil, err
		}
		if seen[value.ID()] {
			return nil, errors.New("workspace: duplicate authorized root")
		}
		seen[value.ID()] = true
		roots = append(roots, value)
	}
	return operation.NewReadGrant(roots), nil
}

type CatalogRead struct {
	Roots                  []session.Workspace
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
		root, err := d.Require(ctx, "")
		if err != nil {
			return Summary{}, err
		}
		path = root.Path()
		rootID = root.ID()
	} else if operation.GrantFrom(ctx) != nil {
		return Summary{}, ErrPathOutsideRoot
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
	if value.ID() != rootID && d.captured(ctx, value.ID()).Empty() {
		if err := d.sessions.RegisterWorkspace(ctx, value); err != nil {
			return Summary{}, err
		}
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

func (d *Discovery) DefaultRoot(ctx context.Context) session.Workspace {
	if grant := operation.GrantFrom(ctx); grant != nil {
		for root := range grant.Roots() {
			return root
		}
		return session.Workspace{}
	}
	return d.defaultRoot
}

// Startup and grant capture must stay read-only during crash recovery.
// A root's authority comes from its captured directory, even before the
// first session in that directory has been recorded.
func (d *Discovery) captured(ctx context.Context, id string) session.Workspace {
	if grant := operation.GrantFrom(ctx); grant != nil {
		for root := range grant.Roots() {
			if root.ID() == id {
				return root
			}
		}
	} else if id == d.defaultRoot.ID() {
		return d.defaultRoot
	}
	return session.Workspace{}
}

// Check the granted ancestor as well as the requested directory. An old
// descendant ID must not authorize a replacement tree at the same address.
func (d *Discovery) checkRoot(grant *operation.ReadGrant, value session.Workspace) error {
	for root := range grant.Roots() {
		if _, err := d.scope.paths.ResolveInRoot(root.Path(), value.Path()); err != nil {
			if !errors.Is(err, ErrPathOutsideRoot) {
				return err
			}
			continue
		}
		current, err := d.locations.Bind(root.Path())
		if err != nil {
			return err
		}
		if current == root {
			return nil
		}
	}
	return ErrPathOutsideRoot
}

func (d *Discovery) Require(ctx context.Context, id string) (session.Workspace, error) {
	if id == "" {
		root := d.DefaultRoot(ctx)
		if root.Empty() {
			if operation.GrantFrom(ctx) != nil {
				return session.Workspace{}, ErrPathOutsideRoot
			}
			return session.Workspace{}, ErrCWDUnavailable
		}
		id = root.ID()
	}
	value := d.captured(ctx, id)
	if value.Empty() {
		var err error
		value, err = d.sessions.Workspace(ctx, id)
		if err != nil {
			return session.Workspace{}, err
		}
		if grant := operation.GrantFrom(ctx); grant != nil {
			if err := d.checkRoot(grant, value); err != nil {
				return session.Workspace{}, err
			}
		}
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
	read := CatalogRead{ProjectID: projectID, WorkspaceID: workspaceID, Limit: limit + 1}
	grant := operation.GrantFrom(ctx)
	if grant != nil {
		if projectID != "" {
			return empty, ErrPathOutsideRoot
		}
		if workspaceID != "" {
			root, err := d.Require(ctx, workspaceID)
			if err != nil {
				return empty, err
			}
			read.Roots = []session.Workspace{root}
		} else {
			read.Roots = []session.Workspace{}
			for root := range grant.Roots() {
				read.Roots = append(read.Roots, root)
			}
		}
	} else if workspaceID != "" && workspaceID == d.defaultRoot.ID() {
		read.Roots = []session.Workspace{d.defaultRoot}
	}
	key, err := pagination.Decode(cursor, name, filters)
	if err != nil {
		return empty, err
	}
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
		var at int64
		if !u.LastActiveAt.IsZero() {
			at = u.LastActiveAt.UnixNano()
		}
		return []string{strconv.FormatInt(at, 10), u.Workspace.ID()}
	})
	if err != nil {
		return empty, err
	}
	out := pagination.Page[Summary]{NextCursor: page.NextCursor, Rows: make([]Summary, 0, len(page.Rows))}
	for _, value := range page.Rows {
		if grant != nil {
			bound, err := d.locations.Bind(value.Workspace.Path())
			if err != nil && !errors.Is(err, ErrCWDUnavailable) {
				return empty, err
			}
			info := DirectoryInspection{ID: value.Workspace.ID(), Replaced: err != nil || bound != value.Workspace}
			out.Rows = append(out.Rows, Summary{SessionUsage: value, DirectoryInspection: info})
			continue
		}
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

type agentDocFinder interface {
	Find(ctx context.Context, cwd, home string) (Guidance, error)
}

func (d *Discovery) Guidance(ctx context.Context, workspaceID string) (Guidance, error) {
	location, err := d.Require(ctx, workspaceID)
	if err != nil {
		return Guidance{}, err
	}
	return d.agentDocs.Find(ctx, location.Path(), d.scope.userHome)
}
