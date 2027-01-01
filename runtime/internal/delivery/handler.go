package delivery

import (
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/agent/feedback"
	"github.com/Tangerg/flame/runtime/internal/application/agent/projects"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/agent/tools"
	"github.com/Tangerg/flame/runtime/internal/application/goals"
	"github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// A receipt, its staged bytes, caller scope and action credentials all
// belong to the same leased store.
type CommandStore interface {
	operation.ReplayStore
	operation.ContentStore
	ValidateStorage() error
	StoreIdentity() operation.StoreIdentity
	ActionKey() [32]byte
	NextCommandChange() <-chan struct{}
	CommandsChanged()
	ActiveDispatch(string) <-chan struct{}
	TrackDispatch(string) func()
}

type Config struct {
	ManagedSecrets   secret.Registry
	Sessions         *sessions.Coordinator
	SessionShells    sessionShells
	SessionContexts  sessionContexts
	MCP              *mcpapp.Coordinator
	Plugins          *plugins.Coordinator
	PluginBindings   *plugins.Bindings
	PluginCalls      pluginCallUseCases
	PluginBrowser    pluginbrowser.Service
	Approvals        *approvals.RuntimePolicy
	Models           *models.Coordinator
	Tools            *tools.Catalog
	Runs             *runs.Coordinator
	RunOpenings      *runs.Openings
	RunCancellations *runs.Cancellations
	RunStreams       *runs.Segments
	Queries          *sessions.QueryCoordinator
	Projects         *projects.Coordinator
	Feedback         *feedback.Recorder

	FileChanges  func(func(workspace.FileChangeNotice))
	ShellChanges func(func(string))

	Store CommandStore

	Invalidations func(func(invalidation.Notice))

	Goals *goals.Driver

	WorkspaceFiles         *workspace.Files
	WorkspaceVCS           *workspace.VCS
	WorkspaceDiscovery     *workspace.Discovery
	TaskWorktrees          *workspace.TaskWorktrees
	WorktreeForks          *sessions.WorktreeForks
	WorkspaceSkills        *workspace.Skills
	Hooks                  *hooks.Catalog
	WorkspaceWatch         *workspace.Watch
	WorkspaceAuthoredWatch *workspace.AuthoredWatch

	GitAvailable       bool
	IsolationAvailable bool
}

type handler struct {
	Config
	server        protocol.ServerInfo
	actions       actionKey
	runtimeEvents *runtimeEventHub
	views         *sessionViews
}

func (c Config) validate() error {
	return dependency.Require("delivery", dependency.Set{
		"sessions":                 c.Sessions,
		"store":                    c.Store,
		"session shells":           c.SessionShells,
		"session contexts":         c.SessionContexts,
		"MCP":                      c.MCP,
		"plugins":                  c.Plugins,
		"plugin bindings":          c.PluginBindings,
		"plugin calls":             c.PluginCalls,
		"plugin browser":           c.PluginBrowser,
		"approvals":                c.Approvals,
		"models":                   c.Models,
		"tools":                    c.Tools,
		"runs":                     c.Runs,
		"run openings":             c.RunOpenings,
		"run cancellations":        c.RunCancellations,
		"run streams":              c.RunStreams,
		"queries":                  c.Queries,
		"projects":                 c.Projects,
		"feedback":                 c.Feedback,
		"goals":                    c.Goals,
		"workspace files":          c.WorkspaceFiles,
		"workspace VCS":            c.WorkspaceVCS,
		"workspace discovery":      c.WorkspaceDiscovery,
		"task worktrees":           c.TaskWorktrees,
		"worktree forks":           c.WorktreeForks,
		"workspace skills":         c.WorkspaceSkills,
		"hooks":                    c.Hooks,
		"workspace watch":          c.WorkspaceWatch,
		"workspace authored watch": c.WorkspaceAuthoredWatch,
		"file changes":             c.FileChanges,
		"shell changes":            c.ShellChanges,
		"invalidations":            c.Invalidations,
	})
}

func (h *handler) featureKeys() []string {
	keys := slices.DeleteFunc(protocol.FeatureKeys(), func(key string) bool {
		switch key {
		case protocol.FeatureGit, protocol.FeatureCheckpoints:
			return !h.GitAvailable
		case protocol.FeatureIsolation:
			return !h.IsolationAvailable
		}
		return false
	})
	slices.Sort(keys)
	return keys
}
