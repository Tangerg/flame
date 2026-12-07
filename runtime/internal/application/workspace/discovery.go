package workspace

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/samber/lo"
)

type Discovery struct {
	scope     *Scope
	sessions  sessionUsageReader
	locations workspaceLocations
	agentDocs agentDocFinder
}

type sessionUsageReader interface {
	// Discovery presents this order directly. Equal activity times use stored path order.
	WorkspaceUsage(ctx context.Context) ([]SessionUsage, error)
}

type SessionUsage struct {
	Workspace    session.Workspace
	SessionCount int
	LastActiveAt time.Time
}

type workspaceLocations interface {
	directoryInspector
	Resolve(path string) (Info, error)
}

func NewDiscovery(scope *Scope, sessions sessionUsageReader, locations workspaceLocations, agentDocs agentDocFinder) (*Discovery, error) {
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

type Summary struct {
	Workspace    Info
	Name         string
	SessionCount int
	LastActiveAt time.Time
}

func (d *Discovery) Resolve(path string) (Info, error) {
	if path == "" {
		path = d.scope.defaultWorkspacePath
	}
	return d.locations.Resolve(path)
}

func (d *Discovery) Workspaces(ctx context.Context) ([]Summary, error) {
	usage, err := d.sessions.WorkspaceUsage(ctx)
	if err != nil {
		return nil, err
	}
	workspaces := make([]Summary, 0, len(usage))
	for _, value := range usage {
		path := value.Workspace.Path()
		inspection, err := d.locations.Inspect(path)
		if err != nil {
			return nil, err
		}
		workspaces = append(workspaces, Summary{
			Workspace:    Info{Path: path, DirectoryInspection: inspection},
			Name:         filepath.Base(path),
			SessionCount: value.SessionCount,
			LastActiveAt: value.LastActiveAt,
		})
	}
	return workspaces, nil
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
