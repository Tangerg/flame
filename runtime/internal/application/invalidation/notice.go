// A notice carries IDs only: a value would be a second source of truth that
// disagrees once a notice is coalesced or dropped, which this channel may do.
package invalidation

import (
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type Resource string

const (
	Resync         Resource = "resync"
	Plugins        Resource = "plugins"
	Backends       Resource = "backends"
	Bindings       Resource = "bindings"
	Sessions       Resource = "sessions"
	View           Resource = "view"
	Runs           Resource = "runs"
	Interrupts     Resource = "interrupts"
	Goals          Resource = "goals"
	Plan           Resource = "plan"
	PluginData     Resource = "pluginData"
	Hooks          Resource = "hooks"
	Skills         Resource = "skills"
	MCP            Resource = "mcp"
	Tools          Resource = "tools"
	Models         Resource = "models"
	Approvals      Resource = "approvals"
	Projects       Resource = "projects"
	TaskWorktrees  Resource = "taskWorktrees"
	Settings       Resource = "settings"
	Usage          Resource = "usage"
	Feedback       Resource = "feedback"
	Background     Resource = "background"
	Components     Resource = "components"
	Shells         Resource = "shells"
	WorkspaceFiles Resource = "workspaceFiles"
)

// Resources lists data changes. Resync is a gap in observation, independent
// of which of these resources changed.
func Resources() []Resource {
	return []Resource{Plugins, Backends, Bindings, Sessions, View, Runs, Interrupts, Goals, Plan,
		PluginData, Hooks, Skills, MCP, Tools, Models, Approvals, Projects, TaskWorktrees,
		Settings, Usage, Feedback, Background, Components, Shells, WorkspaceFiles}
}

func (r Resource) Valid() bool {
	return r == Resync || slices.Contains(Resources(), r)
}

func (r Resource) String() string {
	if !r.Valid() {
		return "invalid"
	}
	return string(r)
}

// Previous membership can invalidate a filtered list after a move or removal.
// It never authorizes disclosure of the Session at its new location.
type SessionScope struct {
	ProjectID   identity.ProjectID
	WorkspaceID string
}

func ScopeOf(s session.Session) SessionScope {
	return SessionScope{ProjectID: s.Project(), WorkspaceID: s.Workspace().ID()}
}

type Notice struct {
	Previous       SessionScope
	ProjectID      identity.ProjectID
	Resource       Resource
	SessionIDs     []identity.SessionID
	RunIDs         []identity.RunID
	Servers        []mcpserver.Name
	Source         extension.ContributionSource
	ChangedSources []extension.ContributionSource
}

func (n Notice) Clone() Notice {
	n.SessionIDs = slices.Clone(n.SessionIDs)
	n.RunIDs = slices.Clone(n.RunIDs)
	n.Servers = slices.Clone(n.Servers)
	n.ChangedSources = slices.Clone(n.ChangedSources)
	return n
}

func InSession(resource Resource, sessionID identity.SessionID, runIDs ...identity.RunID) Notice {
	return Notice{Resource: resource, SessionIDs: sessionIDs(sessionID), RunIDs: slices.Clone(runIDs)}
}

func InSessions(resource Resource, ids ...identity.SessionID) Notice {
	return Notice{Resource: resource, SessionIDs: slices.Clone(ids)}
}

func ForMCP(servers ...mcpserver.Name) Notice {
	return Notice{Resource: MCP, Servers: slices.Clone(servers)}
}

func sessionIDs(id identity.SessionID) []identity.SessionID {
	if id.IsZero() {
		return nil
	}
	return []identity.SessionID{id}
}

type Publish func(Notice)

func (p Publish) Notify(notices ...Notice) {
	for _, notice := range notices {
		p(notice.Clone())
	}
}
