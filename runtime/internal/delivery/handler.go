package delivery

import (
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/agent/feedback"
	"github.com/Tangerg/flame/runtime/internal/application/agent/projects"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/agent/tools"
	"github.com/Tangerg/flame/runtime/internal/application/goals"
	apphooks "github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	modelapp "github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/integration/pluginbrowser"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/secret"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/samber/lo"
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
	MCP              *mcpapp.Coordinator
	Plugins          *plugins.Coordinator
	PluginBindings   *plugins.Bindings
	PluginCalls      pluginCallUseCases
	PluginBrowser    pluginbrowser.Service
	Approvals        *approvals.RuntimePolicy
	Models           *modelapp.Coordinator
	Tools            *tools.Catalog
	Runs             *runs.Coordinator
	RunOpenings      *runs.Openings
	RunCancellations *runs.Cancellations
	RunStreams       *runs.Segments
	Queries          *sessions.QueryCoordinator
	Projects         *projects.Coordinator
	Usage            *sessions.UsageReporter
	Feedback         *feedback.Recorder

	FileChanges  func(func(workspaceapp.FileChangeNotice))
	ShellChanges func(func(string))

	Store CommandStore

	Invalidations func(func(invalidation.Notice))

	Goals *goals.Driver

	WorkspaceFiles         *workspaceapp.Files
	WorkspaceVCS           *workspaceapp.VCS
	WorkspaceDiscovery     *workspaceapp.Discovery
	TaskWorktrees          *workspaceapp.TaskWorktrees
	WorktreeForks          *sessions.WorktreeForks
	WorkspaceSkills        *workspaceapp.Skills
	Hooks                  *apphooks.Catalog
	WorkspaceWatch         *workspaceapp.Watch
	WorkspaceAuthoredWatch *workspaceapp.AuthoredWatch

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
	for _, required := range []struct {
		name  string
		value any
	}{
		{name: "Sessions", value: c.Sessions},
		{name: "Store", value: c.Store},
		{name: "SessionShells", value: c.SessionShells},
		{name: "MCP", value: c.MCP},
		{name: "Plugins", value: c.Plugins},
		{name: "PluginBindings", value: c.PluginBindings},
		{name: "PluginCalls", value: c.PluginCalls},
		{name: "PluginBrowser", value: c.PluginBrowser},
		{name: "Approvals", value: c.Approvals},
		{name: "Models", value: c.Models},
		{name: "Tools", value: c.Tools},
		{name: "Runs", value: c.Runs},
		{name: "RunOpenings", value: c.RunOpenings},
		{name: "RunCancellations", value: c.RunCancellations},
		{name: "RunStreams", value: c.RunStreams},
		{name: "Queries", value: c.Queries},
		{name: "Projects", value: c.Projects},
		{name: "Usage", value: c.Usage},
		{name: "Feedback", value: c.Feedback},
		{name: "Goals", value: c.Goals},
		{name: "WorkspaceFiles", value: c.WorkspaceFiles},
		{name: "WorkspaceVCS", value: c.WorkspaceVCS},
		{name: "WorkspaceDiscovery", value: c.WorkspaceDiscovery},
		{name: "TaskWorktrees", value: c.TaskWorktrees},
		{name: "WorktreeForks", value: c.WorktreeForks},
		{name: "WorkspaceSkills", value: c.WorkspaceSkills},
		{name: "Hooks", value: c.Hooks},
		{name: "WorkspaceWatch", value: c.WorkspaceWatch},
		{name: "WorkspaceAuthoredWatch", value: c.WorkspaceAuthoredWatch},
		{name: "FileChanges", value: c.FileChanges},
		{name: "ShellChanges", value: c.ShellChanges},
		{name: "Invalidations", value: c.Invalidations},
	} {
		if lo.IsNil(required.value) {
			return fmt.Errorf("delivery: %s is required", required.name)
		}
	}
	return nil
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
