package delivery

import (
	"errors"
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

type HandlerConfig struct {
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

	ServerInfo       protocol.ServerInfo
	IdempotencyStore operation.ReplayStore
	ActionKey        [32]byte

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

type Handler struct {
	managedSecrets secret.Registry
	serverInfo     protocol.ServerInfo

	sessions         *sessions.Coordinator
	sessionShells    sessionShells
	mcp              *mcpapp.Coordinator
	plugins          *plugins.Coordinator
	pluginBindings   *plugins.Bindings
	pluginCalls      pluginCallUseCases
	pluginBrowser    pluginbrowser.Service
	approvals        *approvals.RuntimePolicy
	models           *modelapp.Coordinator
	tools            *tools.Catalog
	runs             *runs.Coordinator
	runOpenings      *runs.Openings
	runCancellations *runs.Cancellations
	runStreams       *runs.Segments
	queries          *sessions.QueryCoordinator
	projects         *projects.Coordinator
	usage            *sessions.UsageReporter
	feedback         *feedback.Recorder

	goals *goals.Driver

	workspaceFiles         *workspaceapp.Files
	workspaceVCS           *workspaceapp.VCS
	workspaceDiscovery     *workspaceapp.Discovery
	taskWorktrees          *workspaceapp.TaskWorktrees
	worktreeForks          *sessions.WorktreeForks
	workspaceSkills        *workspaceapp.Skills
	hooks                  *apphooks.Catalog
	workspaceWatch         *workspaceapp.Watch
	workspaceAuthoredWatch *workspaceapp.AuthoredWatch

	features featureAvailability

	storeIdentity operation.StoreIdentity
	commands      operation.CommandReader
	content       operation.ContentStore

	runtimeEvents *runtimeEventHub
	views         *sessionViews
}

type featureAvailability struct {
	git       bool
	isolation bool
}

func NewHandler(cfg HandlerConfig) (*Handler, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	handler := newHandler(cfg)
	handler.observeNotificationSources(cfg)
	return handler, nil
}

func (c HandlerConfig) validate() error {
	if c.ActionKey == ([32]byte{}) {
		return errors.New("delivery: action key is required")
	}
	for _, required := range []struct {
		name  string
		value any
	}{
		{name: "Sessions", value: c.Sessions},
		{name: "IdempotencyStore", value: c.IdempotencyStore},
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
	if c.ServerInfo.Build == "" {
		return errors.New("delivery: ServerInfo.Build is required")
	}
	if err := ValidateInstanceID(c.ServerInfo.InstanceID); err != nil {
		return fmt.Errorf("delivery: ServerInfo.InstanceID: %w", err)
	}
	return nil
}

func newHandler(cfg HandlerConfig) *Handler {
	return &Handler{
		sessions:               cfg.Sessions,
		sessionShells:          cfg.SessionShells,
		mcp:                    cfg.MCP,
		plugins:                cfg.Plugins,
		pluginBindings:         cfg.PluginBindings,
		pluginCalls:            cfg.PluginCalls,
		pluginBrowser:          cfg.PluginBrowser,
		approvals:              cfg.Approvals,
		models:                 cfg.Models,
		tools:                  cfg.Tools,
		runs:                   cfg.Runs,
		runOpenings:            cfg.RunOpenings,
		runCancellations:       cfg.RunCancellations,
		runStreams:             cfg.RunStreams,
		queries:                cfg.Queries,
		projects:               cfg.Projects,
		usage:                  cfg.Usage,
		feedback:               cfg.Feedback,
		serverInfo:             cfg.ServerInfo,
		managedSecrets:         cfg.ManagedSecrets,
		runtimeEvents:          newRuntimeEventHub(),
		views:                  newSessionViews(cfg.ServerInfo.InstanceID, cfg.ActionKey),
		goals:                  cfg.Goals,
		workspaceFiles:         cfg.WorkspaceFiles,
		workspaceVCS:           cfg.WorkspaceVCS,
		workspaceDiscovery:     cfg.WorkspaceDiscovery,
		taskWorktrees:          cfg.TaskWorktrees,
		worktreeForks:          cfg.WorktreeForks,
		workspaceSkills:        cfg.WorkspaceSkills,
		hooks:                  cfg.Hooks,
		workspaceWatch:         cfg.WorkspaceWatch,
		workspaceAuthoredWatch: cfg.WorkspaceAuthoredWatch,
		features:               featureAvailability{git: cfg.GitAvailable, isolation: cfg.IsolationAvailable},
		commands:               cfg.IdempotencyStore,
		content:                cfg.IdempotencyStore,
		storeIdentity:          cfg.IdempotencyStore.StoreIdentity(),
	}
}

func (s *Handler) observeNotificationSources(cfg HandlerConfig) {
	cfg.ShellChanges(func(sessionID string) {
		for _, topic := range CatalogTopics(invalidation.Shells) {
			s.runtimeEvents.publish(catalogChange{name: topic, session: sessionID})
		}
	})
	s.observeFileChanges(cfg.FileChanges)
	s.observeInvalidations(cfg.Invalidations)
}

func (features featureAvailability) keys() []string {
	keys := slices.DeleteFunc(protocol.FeatureKeys(), func(key string) bool {
		switch key {
		case protocol.FeatureGit, protocol.FeatureCheckpoints:
			return !features.git
		case protocol.FeatureIsolation:
			return !features.isolation
		}
		return false
	})
	slices.Sort(keys)
	return keys
}
