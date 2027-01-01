package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginservices"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/compaction"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/goals"
	"github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skillauthoring"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type policyComposition struct {
	framework     *frameworkComposition
	packages      *pluginpackage.Releases
	packageSkills *pluginpackage.Skills
	invalidations notificationRelay[invalidation.Notice]
	approvals     *approvals.RuntimePolicy
	goals         goals.Store
	goalReader    *goals.Reader
}

func buildPolicyComposition(ctx context.Context, cfg assemblyConfig, lifetime *runtimeLifetime) (policyComposition, error) {
	invalidations := newNotificationRelay[invalidation.Notice]()
	packages, err := buildPluginPackages(cfg, lifetime, invalidations.publish)
	if err != nil {
		return policyComposition{}, err
	}
	packageSkills, err := pluginpackage.NewSkills(packages, cfg.stores.Installations)
	if err != nil {
		return policyComposition{}, fmt.Errorf("runtime: construct package skills: %w", err)
	}
	framework, err := buildFramework(ctx, cfg, lifetime, packages, invalidations.publish)
	if err != nil {
		return policyComposition{}, err
	}
	approvalPolicy, err := approvals.NewRuntimePolicy(
		cfg.stores.Idempotency.ActionKey(), cfg.approvalMode,
		cfg.stores.ApprovalRules,
		cfg.stores.ApprovalModes,
		cfg.stores.Sessions,
		toolset.NewAuthorities(cfg.stores.Installations, framework.connector),
		cfg.stores.Transactor,
		invalidations.publish,
	)
	if err != nil {
		return policyComposition{}, fmt.Errorf("runtime: approval policy: %w", err)
	}
	goalStore := cfg.stores.Goals
	goalReader, err := goals.NewReader(goalStore)
	if err != nil {
		return policyComposition{}, fmt.Errorf("runtime: build goal reader: %w", err)
	}
	return policyComposition{
		framework: framework, invalidations: invalidations, packages: packages,
		packageSkills: packageSkills,
		approvals:     approvalPolicy,
		goals:         goalStore,
		goalReader:    goalReader,
	}, nil
}

type workspaceComposition struct {
	scope          *workspace.Scope
	git            git.Workspace
	files          workspaceadapter.FileBrowser
	worktreeWriter string
	authoredWatch  *workspace.AuthoredWatch
	skillLibraries *workspaceadapter.SkillLibraries
	skillStore     *skillauthoring.Store
	checkpoints    *workspaceadapter.Checkpoints
}

func buildWorkspaceComposition(ctx context.Context, cfg assemblyConfig) (workspaceComposition, error) {
	scope, err := workspace.NewScope(cfg.defaultWorkspacePath, workspaceadapter.Resolver{})
	if err != nil {
		return workspaceComposition{}, fmt.Errorf("runtime: build workspace scope: %w", err)
	}
	skillStore, err := skillauthoring.NewUserStore(cfg.skillsUserDir, cfg.stores.SkillMoves(delivery.EncodeSkillMoveReceipt))
	if err != nil {
		return workspaceComposition{}, fmt.Errorf("runtime: build user skill store: %w", err)
	}
	authoredWatcher, err := workspaceadapter.NewAuthoredWatcher(cfg.userHome, skillStore)
	if err != nil {
		return workspaceComposition{}, fmt.Errorf("runtime: build authored resource watcher: %w", err)
	}
	authoredWatch, err := workspace.NewAuthoredWatch(scope, workspaceadapter.Resolver{}, authoredWatcher)
	if err != nil {
		return workspaceComposition{}, fmt.Errorf("runtime: build authored resource observation: %w", err)
	}
	skillLibraries, err := workspaceadapter.NewSkillLibraries(skillStore, filepath.Join(cfg.stores.DataDirectory, "skill-publications"))
	if err != nil {
		return workspaceComposition{}, fmt.Errorf("runtime: build skill libraries: %w", err)
	}
	var backend git.Workspace
	var writer string
	if selection := cfg.distribution.WorkspaceGit; selection != nil {
		command, err := process.Resolve(ctx, selection.Executable, cfg.userEnvironment())
		if err != nil {
			return workspaceComposition{}, err
		}
		backend = git.Workspace{Command: command}
		writer = filepath.Join(cfg.deployment.Directory(), selection.Writer)
	}
	checkpoints, err := workspaceadapter.OpenCheckpoints(ctx, cfg.checkpointDir, backend)
	if err != nil {
		return workspaceComposition{}, fmt.Errorf("runtime: open checkpoints: %w", err)
	}
	return workspaceComposition{
		scope:          scope,
		git:            backend,
		files:          workspaceadapter.FileBrowser{Git: backend},
		worktreeWriter: writer,
		authoredWatch:  authoredWatch,
		skillLibraries: skillLibraries,
		skillStore:     skillStore,
		checkpoints:    checkpoints,
	}, nil
}

type workspaceIsolation interface {
	Isolate(ctx context.Context, sessionID identity.SessionID, source session.Workspace) (session.Workspace, error)
	Discard(sessionID identity.SessionID) error
}

type executionComposition struct {
	hooks             *hooks.Catalog
	models            modelEnvironment
	tools             toolEnvironment
	isolation         workspaceIsolation
	workingContexts   *execution.WorkingContextComposer
	transientSessions *execution.TransientSessionState
	executor          *execution.InteractionExecutor
	compactor         *execution.SessionCompactor
	contexts          *execution.SessionContextReader
	runMaintenance    *pluginservices.RunMaintenance
}

func buildWorkspaceIsolation(cfg assemblyConfig, lifetime *runtimeLifetime) (workspaceIsolation, error) {
	if cfg.sandboxDir == "" {
		return workspaceadapter.NoIsolation{}, nil
	}
	isolator, err := workspaceadapter.NewIsolator(cfg.userHome, cfg.sandboxDir, cfg.sandboxReadOnlyPaths)
	if err != nil {
		return nil, fmt.Errorf("runtime: build isolated workspace manager: %w", err)
	}
	lifetime.onClose(isolator.Close)
	return isolator, nil
}

func buildExecutionComposition(
	ctx context.Context,
	cfg assemblyConfig,
	lifetime *runtimeLifetime,
	buildTools toolEnvironmentBuilder,
	policy policyComposition,
	workspaceServices workspaceComposition,
) (executionComposition, error) {
	isolation, err := buildWorkspaceIsolation(cfg, lifetime)
	if err != nil {
		return executionComposition{}, err
	}
	toolRuntime, err := buildTools(ctx, toolEnvironmentDependencies{
		framework: policy.framework, packageSkills: policy.packageSkills,
		lifetime:       lifetime,
		config:         cfg,
		approvalPolicy: policy.approvals,
		publish:        policy.invalidations.publish,
		goalReader:     policy.goalReader,
		goalStore:      policy.goals,
		workspace:      workspaceServices,
	})
	if err != nil {
		return executionComposition{}, err
	}
	hookResolver, err := newHookResolver(cfg.userHome, cfg.stores.Trust, toolRuntime.pluginCalls)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build hook resolver: %w", err)
	}
	hookCatalog, err := hooks.NewCatalog(hookResolver, cfg.stores.Trust, policy.invalidations.publish)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build hook management: %w", err)
	}
	modelServices := toolRuntime.models
	workingContexts, err := execution.NewWorkingContextComposer(execution.WorkingContextConfig{
		DistributionInstructions: cfg.distribution.Instructions,
		Now:                      time.Now,
		Projects:                 cfg.stores.Projects,
		Plugins:                  toolRuntime.pluginCalls,
		Plan:                     cfg.stores.Plan,
		ApprovalMode:             policy.approvals.Mode,
		CallBudget:               cfg.stores.ModelCalls.Budget,
		Goal:                     policy.goalReader,
		Shells:                   toolRuntime.tools.Shells,
		Hooks:                    hookResolver,
	})
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build working context: %w", err)
	}
	transientSessions, err := execution.NewTransientSessionState(
		toolRuntime.tools.Resolver,
		toolRuntime.tools.Shells,
	)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build transient session state: %w", err)
	}
	toolAuthorizer, err := execution.NewToolAuthorizer(policy.approvals, modelServices.utilityModel)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: tool authorizer: %w", err)
	}
	runMaintenance, err := pluginservices.NewRunMaintenance(toolRuntime.pluginCalls, cfg.stores.Runs)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build the maintenance of completed runs: %w", err)
	}
	compactor, err := compaction.New(
		cfg.stores.Conversations,
		modelServices.utilityModel,
		toolRuntime.pluginCalls.CompactionInstructions,
	)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build compactor: %w", err)
	}
	sessionCompactor, err := execution.NewSessionCompactor(compactor, workingContexts)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build session compactor: %w", err)
	}
	sessionContexts, err := execution.NewSessionContextReader(cfg.stores.ModelCalls, cfg.stores.Conversations, modelServices.chatModels)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build session context reader: %w", err)
	}
	interactionConfig := execution.InteractionExecutorConfig{
		Lifetime:               lifetime.context,
		ExecutionTrees:         cfg.stores.ExecutorCheckpoints,
		OriginalToolResults:    toolRuntime.toolResults,
		Framework:              policy.framework.host,
		BuildID:                cfg.buildID,
		ChatResolver:           modelServices.chats,
		CallComposition:        toolRuntime.callComposition,
		ToolAuthorizer:         toolAuthorizer,
		Compactor:              compactor,
		WorkingContexts:        workingContexts,
		ToolResolver:           toolRuntime.tools.Resolver,
		ToolResultOffloadBytes: cfg.toolResultOffloadThreshold,
	}
	interactionExecutor, err := execution.NewInteractionExecutor(interactionConfig)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: interaction executor: %w", err)
	}
	if err := policy.framework.host.Admission().RegisterUseOwner(interactionExecutor.UseOwner()); err != nil {
		return executionComposition{}, err
	}
	lifetime.executor = interactionExecutor
	return executionComposition{
		hooks:             hookCatalog,
		models:            modelServices,
		tools:             toolRuntime,
		isolation:         isolation,
		workingContexts:   workingContexts,
		transientSessions: transientSessions,
		executor:          interactionExecutor,
		compactor:         sessionCompactor,
		contexts:          sessionContexts,
		runMaintenance:    runMaintenance,
	}, nil
}
