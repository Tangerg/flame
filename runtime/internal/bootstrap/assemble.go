package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginservices"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset/builtin"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/application/agent/projects"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/goals"
	mcpapp "github.com/Tangerg/flame/runtime/internal/application/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/application/integration/models"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/sandbox"
	framehost "github.com/Tangerg/frame/runtime/host"
)

func assemble(ctx context.Context, cfg assemblyConfig, lifetime *runtimeLifetime, buildTools toolEnvironmentBuilder) (_ *Instance, err error) {
	defer func() {
		if err != nil {
			if rollbackErr := lifetime.awaitShutdown(context.WithoutCancel(ctx)); rollbackErr != nil {
				err = errors.Join(err, fmt.Errorf("runtime: rollback assembly: %w", rollbackErr))
			}
		}
	}()
	if err := validateAssemblyConfig(cfg); err != nil {
		return nil, err
	}
	policy, err := buildPolicyComposition(ctx, cfg, lifetime)
	if err != nil {
		return nil, err
	}
	workspaceServices, err := buildWorkspaceComposition(ctx, cfg)
	if err != nil {
		return nil, err
	}
	execution, err := buildExecutionComposition(
		ctx,
		cfg,
		lifetime,
		buildTools,
		policy,
		workspaceServices,
	)
	if err != nil {
		return nil, err
	}
	// The first release replacement seals Frame's set of retention owners.
	// Register the model and execution owners before admitting that change.
	if err := policy.framework.recovery.restore(ctx); err != nil && !errors.Is(err, framehost.ErrRecoveryRequired) {
		return nil, err
	}
	return buildAssemblyCore(ctx, cfg, lifetime, policy, workspaceServices, execution)
}

func buildAssemblyCore(
	ctx context.Context,
	cfg assemblyConfig,
	lifetime *runtimeLifetime,
	policy policyComposition,
	workspaceServices workspaceComposition,
	execution executionComposition,
) (*Instance, error) {
	fileChanges := newNotificationRelay[workspace.FileChangeNotice]()
	goalRuns, err := goals.NewRunSettler(cfg.stores.Goals, policy.invalidations.publish)
	if err != nil {
		return nil, fmt.Errorf("runtime: Goal Run settler: %w", err)
	}
	sessionParts, err := assembleSessions(cfg, policy, workspaceServices, execution)
	if err != nil {
		return nil, err
	}
	modelCoordinator, err := assembleModels(cfg, policy, execution)
	if err != nil {
		return nil, err
	}
	retirer, admissionGate, sessionStores := sessionParts.retirer, sessionParts.admissions, sessionParts.stores
	sessionCoordinator, goalMutations := sessionParts.coordinator, sessionParts.goalMutations
	readServices, err := assembleReadServices(cfg, lifetime, workspaceServices, execution, sessionStores, admissionGate, policy.invalidations.publish)
	if err != nil {
		return nil, err
	}
	runUseCases, err := assembleRuns(cfg, lifetime, policy, workspaceServices, execution, runFoundation{
		sessions: sessionCoordinator, queries: readServices.queries, admissions: admissionGate, fileChanges: fileChanges.publish,
	})
	if err != nil {
		return nil, err
	}
	runCoordinator := runUseCases.coordinator
	lifetime.runSegments = runUseCases.segments

	toolCoordinator, err := workspace.NewDiagnosticTools(execution.toolRegistry, workspaceServices.scope)
	if err != nil {
		return nil, fmt.Errorf("runtime: build diagnostic tools: %w", err)
	}

	coordinators, err := assembleIntegrations(cfg, lifetime, policy, execution)
	if err != nil {
		return nil, err
	}
	mcpCoordinator, pluginCoordinator := coordinators.mcp, coordinators.plugins

	goalDriver, err := goals.NewDriver(
		policy.goals,
		runUseCases.openings,
		runUseCases.cancellations,
		cfg.stores.Sessions,
		goalMutations,
		policy.invalidations.publish,
		execution.tools.pluginCalls, func(ctx context.Context, sessionID identity.SessionID) error {
			return goalRuns.Drain(ctx, policy.goals, execution.tools.pluginCalls, sessionID)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("runtime: construct Goal driver: %w", err)
	}
	lifetime.goalDriver = goalDriver
	// Must precede Run recovery: it is part of the Deployment configuration that
	// validates a durable executor checkpoint.
	createGoalTool, newCreateErr := builtin.NewCreate(goalDriver, cfg.stores.Transactor)
	if newCreateErr != nil {
		return nil, fmt.Errorf("runtime: build create_goal: %w", newCreateErr)
	}
	execution.tools.tools.Resolver.UseCreateGoalTool(createGoalTool)

	recoveryPersistence, ownershipRecovery, err := assembleBootRecovery(cfg, execution, runUseCases.cancellations, admissionGate, goalDriver, policy)
	if err != nil {
		return nil, err
	}
	projectCoordinator, err := projects.New(projects.Config{
		Store: cfg.stores.Projects, NewID: newProjectID, Now: time.Now, Invalidations: policy.invalidations.publish,
	})
	if err != nil {
		return nil, fmt.Errorf("runtime: construct Project coordinator: %w", err)
	}
	taskWorktreeBackend, err := workspaceadapter.NewTaskWorktrees(ctx, cfg.stores.DataDirectory, workspaceServices.worktreeWriter, workspaceServices.git, cfg.sandboxReadOnlyPaths)
	if err != nil {
		return nil, fmt.Errorf("runtime: prepare task worktree storage: %w", err)
	}
	taskWorktrees := workspace.NewTaskWorktrees(workspaceServices.scope, taskWorktreeBackend, admissionGate,
		cfg.stores.Sessions, sessionStores.WorktreeForkPending, policy.invalidations.publish)
	worktreeForks := sessions.NewWorktreeForks(sessionCoordinator, taskWorktrees, sessionStores,
		taskWorktreeBackend, delivery.ForkReceipt(cfg.stores.Idempotency), delivery.EncodeTaskRefusal)
	recoverUncertain := startupRunRecovery(cfg.stores, policy.packages.Sweep, runCoordinator, recoveryPersistence, execution.executor, ownershipRecovery)
	releaseCheckEvery := cfg.releaseCheckEvery
	if releaseCheckEvery <= 0 {
		releaseCheckEvery = 15 * time.Minute
	}
	host := &Instance{
		application: &runtimeApplication{
			pluginControl: policy.framework.control,
			pluginsReady:  policy.framework.recovery.ready,
			delivery: delivery.HandlerConfig{
				ManagedSecrets:         cfg.managedSecrets,
				IdempotencyStore:       cfg.stores.Idempotency,
				ActionKey:              cfg.stores.Idempotency.ActionKey(),
				Sessions:               sessionCoordinator,
				SessionShells:          execution.tools.tools.Shells,
				MCP:                    mcpCoordinator,
				Plugins:                pluginCoordinator,
				PluginBindings:         coordinators.bindings,
				PluginCalls:            execution.tools.pluginCalls,
				PluginBrowser:          policy.framework.browser,
				Approvals:              policy.approvals,
				Models:                 modelCoordinator,
				Tools:                  toolCoordinator,
				Runs:                   runCoordinator,
				RunOpenings:            runUseCases.openings,
				RunCancellations:       runUseCases.cancellations,
				RunStreams:             runUseCases.segments,
				FileChanges:            fileChanges.observe,
				ShellChanges:           execution.tools.shellChanges.observe,
				Invalidations:          policy.invalidations.observe,
				Queries:                readServices.queries,
				Projects:               projectCoordinator,
				Usage:                  readServices.usage,
				Feedback:               readServices.feedback,
				WorkspaceFiles:         readServices.workspaceFiles,
				WorkspaceVCS:           readServices.workspaceVCS,
				WorkspaceDiscovery:     readServices.workspaceDiscovery,
				TaskWorktrees:          taskWorktrees,
				WorktreeForks:          worktreeForks,
				WorkspaceSkills:        execution.tools.skills,
				Hooks:                  execution.hooks,
				WorkspaceWatch:         readServices.workspaceWatch,
				WorkspaceAuthoredWatch: workspaceServices.authoredWatch,
				Goals:                  goalDriver,
				GitAvailable:           workspaceServices.git.Command.Path() != "",
				IsolationAvailable:     sandbox.Available(),
			},
			sessions:   sessionCoordinator,
			retirer:    retirer,
			admissions: admissionGate,
			workers: runtimeWorkers{
				expireStagedContent: cfg.stores.ExpireStagedContent,
				recovery:            ownershipRecovery,
				maintainRuns:        execution.runMaintenance.RunWorker,
				followReleases: func(ctx context.Context) {
					pluginCoordinator.RunReleaseTracking(ctx, releaseCheckEvery)
				},
			},
			modelInvocations:           cfg.stores.ModelInvocations,
			hostUnits:                  policy.framework.hostUnits,
			publishedServices:          execution.tools.publishedServices,
			recoverUncertainExecutions: recoverUncertain,
		},
		lifetime: lifetime,
	}
	policy.invalidations.follow(func(notice invalidation.Notice) {
		switch notice.Resource {
		case invalidation.Plugins, invalidation.Resync:
			policy.framework.external.SourcesChanged()
		}
	})
	policy.invalidations.follow(func(notice invalidation.Notice) {
		switch notice.Resource {
		case invalidation.Runs, invalidation.Resync:
			execution.runMaintenance.Wake()
		}
	})
	mcpCoordinator.RestoreExternal(lifetime.context, policy.framework.recovery.ready)
	return host, nil
}

type sessionAssembly struct {
	retirer       *sessions.ResourceRetirer
	admissions    *ownership.Gate
	stores        *persistence.SessionStores
	coordinator   *sessions.Coordinator
	goalMutations *goals.SessionMutations
}

func assembleSessions(cfg assemblyConfig, policy policyComposition, workspaceServices workspaceComposition, execution executionComposition) (sessionAssembly, error) {
	retirer, err := sessions.NewResourceRetirer(cfg.stores.ResourceRetirements, sessionResourceCleanups(workspaceServices.checkpoints, execution.isolation)...)
	if err != nil {
		return sessionAssembly{}, fmt.Errorf("runtime: session resource retirement: %w", err)
	}
	workspacePaths := workspaceadapter.Resolver{}
	admissionGate, err := ownership.NewGate(ownership.GateConfig{
		TreesOverlap: filesystem.PathsOverlap, ResolveTree: workspacePaths.CanonicalPath,
		SettleRetirement: retirer.SettleSession, WorkspaceRollbackPending: cfg.stores.WorkspaceMutations.SessionPending,
	})
	if err != nil {
		return sessionAssembly{}, fmt.Errorf("runtime: session admission: %w", err)
	}
	sessionStores, err := cfg.stores.SessionStores(execution.conversation.messages)
	if err != nil {
		return sessionAssembly{}, fmt.Errorf("runtime: session write-set stores: %w", err)
	}
	sessionDependencies := sessions.Dependencies{
		Sessions:              cfg.stores.Sessions,
		Transcript:            cfg.stores.Transcript,
		Interrupts:            cfg.stores.Interrupts,
		Runs:                  cfg.stores.Runs,
		Snapshots:             sessionStores,
		Material:              sessionStores,
		Writes:                sessionStores,
		TransientState:        execution.transientSessions,
		ExecutionReleaser:     execution.executor,
		Paths:                 workspacePaths,
		Projects:              cfg.stores.Projects,
		Models:                execution.models.capabilities,
		DefaultModelSelection: cfg.defaultSelection,
		Checkpoints:           workspaceServices.checkpoints,
		Admissions:            admissionGate,
		Invalidations:         policy.invalidations.publish,
		RollbackReceipts:      delivery.RollbackReceipt(cfg.stores.Idempotency),
		Now:                   time.Now,
		NewID:                 newSessionID,
		NewRunID:              newRunID,
		NewItemID:             newItemID,
	}
	sessionDependencies.Plan = sessions.PlanServices{
		Boundaries: cfg.stores.Plan, Replacements: execution.tools.plans,
	}
	sessionDependencies.Mutations = cfg.stores.WorkspaceMutations
	sessionDependencies.Retirer = retirer
	sessionDependencies.Sandbox = execution.isolation
	goalMutations := goals.NewSessionMutations()
	sessionDependencies.Goals = goalMutations
	sessionCoordinator, err := sessions.New(sessionDependencies)
	if err != nil {
		return sessionAssembly{}, fmt.Errorf("runtime: construct Session coordinator: %w", err)
	}
	return sessionAssembly{retirer: retirer, admissions: admissionGate, stores: sessionStores, coordinator: sessionCoordinator, goalMutations: goalMutations}, nil
}

func assembleModels(cfg assemblyConfig, policy policyComposition, execution executionComposition) (*models.Coordinator, error) {
	modelCapabilities := execution.models.capabilities
	modelCoordinator, err := models.New(models.Config{
		Providers:          execution.models.registry,
		Catalog:            modelCapabilities,
		Prober:             modelCapabilities,
		Lister:             modelCapabilities,
		UtilityRole:        execution.models.utilityRole,
		UtilityValidator:   execution.models.chatResolver,
		EmbeddingRole:      cfg.stores.EmbeddingRole,
		EmbeddingValidator: execution.models.embeddingResolver,
		Invalidations:      policy.invalidations.publish,
	})
	if err != nil {
		return nil, fmt.Errorf("runtime: construct model coordinator: %w", err)
	}
	return modelCoordinator, nil
}

type integrationAssembly struct {
	mcp      *mcpapp.Coordinator
	plugins  *plugins.Coordinator
	bindings *plugins.Bindings
}

func assembleIntegrations(cfg assemblyConfig, lifetime *runtimeLifetime, policy policyComposition, execution executionComposition) (integrationAssembly, error) {
	mcpCoordinator, err := mcpapp.New(mcpapp.Config{
		Registry:      policy.registry,
		Directory:     policy.framework.external,
		ExposureStore: cfg.stores.MCPServers,
		External:      policy.framework.external,
		Connections:   execution.tools.mcp,
		Backends:      policy.framework.backends,
		ToolCatalog:   execution.tools.tools.Resolver,
		Invalidations: policy.invalidations.publish,
	})
	if err != nil {
		return integrationAssembly{}, fmt.Errorf("runtime: construct MCP coordinator: %w", err)
	}
	lifetime.mcpCoordinator = mcpCoordinator
	pluginBindings, err := plugins.NewBindings(plugins.BindingsConfig{Connector: mcpCoordinator, Backends: policy.framework.backends,
		SelectionResources: pluginservices.SelectionResources,
		Host:               policy.framework.host, Selections: cfg.stores.ProviderSelections,
		Store: cfg.stores.PluginCompositions, Installations: cfg.stores.Installations,
		Publish: policy.invalidations.publish,
	})
	if err != nil {
		return integrationAssembly{}, err
	}

	pluginCoordinator, err := plugins.New(lifetime.context, policy.framework.definitions, cfg.stores.Installations, cfg.stores.PluginReleases, policy.packages, policy.framework.catalogs, mcpCoordinator, policy.framework.backends, pluginBindings, cfg.stores.Transactor, policy.invalidations.publish)
	if err != nil {
		return integrationAssembly{}, err
	}
	return integrationAssembly{mcp: mcpCoordinator, plugins: pluginCoordinator, bindings: pluginBindings}, nil
}

func assembleBootRecovery(cfg assemblyConfig, execution executionComposition, cancellations *runs.Cancellations, admissionGate *ownership.Gate, goalDriver *goals.Driver, policy policyComposition) (*persistence.RecoveryStore, *ownership.RecoveryCoordinator, error) {
	recoveryPersistence := cfg.stores.Recovery()
	bootRecovery, err := runs.NewRecovery(
		recoveryPersistence,
		cancellations,
		execution.executor,
		admissionGate,
		policy.invalidations.publish,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime: boot recovery: %w", err)
	}

	ownershipRecovery, err := ownership.NewRecovery(bootRecovery, goalDriver, admissionGate)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime: ownership recovery: %w", err)
	}
	// Parked and pending executions depend on their original sources, so a
	// source change may settle or lose them.
	policy.invalidations.follow(func(notice invalidation.Notice) {
		switch notice.Resource {
		case invalidation.MCP, invalidation.Plugins, invalidation.Bindings, invalidation.Models, invalidation.Resync:
			ownershipRecovery.Wake()
		}
	})
	return recoveryPersistence, ownershipRecovery, nil
}

func sessionResourceCleanups(checkpoints *workspaceadapter.Checkpoints, isolation workspaceIsolation) []sessions.Cleanup {
	return []sessions.Cleanup{
		{Resource: "checkpoints", Retire: checkpoints.DropSession},
		{Resource: "sandbox", Retire: func(_ context.Context, id identity.SessionID) error { return isolation.Discard(id) }},
	}
}
