package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/Tangerg/flame/packages/go-sdk/identity"

	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginpackage"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginservices"
	executionadapter "github.com/Tangerg/flame/runtime/internal/adapter/run/execution"
	"github.com/Tangerg/flame/runtime/internal/adapter/run/maintenance"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/goals"
	apphooks "github.com/Tangerg/flame/runtime/internal/application/integration/hooks"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/skillauthoring"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	gitprocess "github.com/Tangerg/flame/runtime/internal/infra/git/process"
)

type policyComposition struct {
	framework     *frameworkComposition
	packages      *pluginpackage.Releases
	packageSkills *pluginpackage.Skills
	registry      *plugins.Registry
	invalidations notificationRelay[invalidation.Notice]
	approvals     *approvals.RuntimePolicy
	goals         goals.Store
	goalReader    *goals.Reader
}

func buildPolicyComposition(ctx context.Context, cfg assemblyConfig, lifetime *runtimeLifetime, callbacks *pluginmcp.Callbacks) (policyComposition, error) {
	invalidations := newNotificationRelay[invalidation.Notice]()
	packages, err := buildPluginPackages(cfg, lifetime)
	if err != nil {
		return policyComposition{}, err
	}
	packageSkills, err := pluginpackage.NewSkills(packages, cfg.stores.Installations)
	if err != nil {
		return policyComposition{}, fmt.Errorf("runtime: construct package skills: %w", err)
	}
	framework, err := buildFramework(ctx, cfg, lifetime, packages, callbacks, invalidations.publish)
	if err != nil {
		return policyComposition{}, err
	}
	registry := framework.registry.WithExternalDirectory(framework.external)
	approvalPolicy, err := approvals.NewRuntimePolicy(
		cfg.approvalMode,
		cfg.stores.ApprovalRules,
		cfg.stores.ApprovalModes,
		cfg.stores.Sessions,
		toolset.NewAuthorities(registry.Definition),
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
		framework: framework, invalidations: invalidations, packages: packages, registry: registry,
		packageSkills: packageSkills,
		approvals:     approvalPolicy,
		goals:         goalStore,
		goalReader:    goalReader,
	}, nil
}

type workspaceComposition struct {
	scope           *workspace.Scope
	git             git.Workspace
	files           workspaceadapter.FileBrowser
	worktreeWriter  string
	worktreeBackend string
	authoredWatch   *workspace.AuthoredWatch
	skillLibraries  *workspaceadapter.SkillLibraries
	skillStore      *skillauthoring.Store
	checkpoints     *workspaceadapter.Checkpoints
}

func buildWorkspaceComposition(cfg assemblyConfig) (workspaceComposition, error) {
	scope, err := workspace.NewScope(cfg.defaultWorkspacePath, cfg.userHome, workspaceadapter.Resolver{})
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
	var writer, backendID string
	if selection := cfg.distribution.WorkspaceGit; selection != nil {
		command, err := gitprocess.Resolve(selection.Executable)
		if err != nil {
			return workspaceComposition{}, err
		}
		backend = git.Workspace{Command: command}
		writer = filepath.Join(cfg.deployment.Directory(), selection.Writer)
		if command.Path() != "" {
			backendID, err = nativeBackendID(command.Path(), writer)
			if err != nil {
				return workspaceComposition{}, fmt.Errorf("runtime: bind Git workspace backend: %w", err)
			}
		}
	}
	return workspaceComposition{
		scope:           scope,
		git:             backend,
		files:           workspaceadapter.FileBrowser{Git: backend},
		worktreeWriter:  writer,
		worktreeBackend: backendID,
		authoredWatch:   authoredWatch,
		skillLibraries:  skillLibraries,
		skillStore:      skillStore,
		checkpoints:     workspaceadapter.NewCheckpoints(cfg.checkpointDir, backend),
	}, nil
}

type workspaceIsolation interface {
	Workspace(ctx context.Context, sessionID identity.SessionID, repositoryRoot string) (string, error)
	Discard(sessionID identity.SessionID) error
}

type executionComposition struct {
	hooks             *apphooks.Catalog
	conversation      conversationEnvironment
	models            modelEnvironment
	tools             toolEnvironment
	isolation         workspaceIsolation
	workingContexts   *executionadapter.WorkingContextComposer
	transientSessions *executionadapter.TransientSessionState
	executor          *executionadapter.InteractionExecutor
	maintainers       *pluginservices.RunMaintenance
	toolRegistry      toolset.DiagnosticRegistry
}

func buildWorkspaceIsolation(cfg assemblyConfig, lifetime *runtimeLifetime) (workspaceIsolation, error) {
	if cfg.sandboxDir == "" {
		return workspaceadapter.NoIsolation{}, nil
	}
	isolator, err := workspaceadapter.NewIsolator(cfg.userHome, cfg.sandboxDir, cfg.sandboxReadOnlyPaths)
	if err != nil {
		return nil, fmt.Errorf("runtime: build isolated workspace manager: %w", err)
	}
	lifetime.toolResources = append(lifetime.toolResources, terminalStep(func(context.Context) error {
		return isolator.Close()
	}))
	return isolator, nil
}

func buildExecutionComposition(
	ctx context.Context,
	cfg assemblyConfig,
	callbacks *pluginmcp.Callbacks,
	lifetime *runtimeLifetime,
	buildTools toolEnvironmentBuilder,
	policy policyComposition,
	workspaceServices workspaceComposition,
) (executionComposition, error) {
	conversation, err := buildConversationEnvironment(cfg.stores.Conversations, cfg.stores.ConversationCompactions())
	if err != nil {
		return executionComposition{}, err
	}
	isolation, err := buildWorkspaceIsolation(cfg, lifetime)
	if err != nil {
		return executionComposition{}, err
	}
	toolRuntime, err := buildTools(ctx, toolEnvironmentDependencies{
		framework: policy.framework, registry: policy.registry, packageSkills: policy.packageSkills,
		lifetime:       lifetime.context,
		config:         cfg,
		approvalPolicy: policy.approvals,
		callbacks:      callbacks,
		publish:        policy.invalidations.publish,
		goalReader:     policy.goalReader,
		goalStore:      policy.goals,
		workspace:      workspaceServices,
	})
	lifetime.toolResources = append(lifetime.toolResources, toolRuntime.closers...)
	if err != nil {
		return executionComposition{}, err
	}
	hookResolver, err := newHookResolver(cfg.userHome, cfg.stores.Trust, toolRuntime.pluginCalls)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build hook resolver: %w", err)
	}
	hooks, err := apphooks.NewCatalog(workspaceServices.scope, hookResolver, cfg.stores.Trust, policy.invalidations.publish)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build hook management: %w", err)
	}
	modelServices := toolRuntime.models
	workingContexts, err := executionadapter.NewWorkingContextComposer(executionadapter.WorkingContextConfig{
		DistributionInstructions: cfg.distribution.Instructions,
		UserHome:                 cfg.userHome,
		Projects:                 cfg.stores.Projects,
		AgentMemory:              toolRuntime.memory,
		Plan:                     cfg.stores.Plan,
		Goal:                     policy.goalReader,
		Hooks:                    hookResolver,
	})
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build working context: %w", err)
	}
	transientSessions, err := executionadapter.NewTransientSessionState(
		toolRuntime.tools.Resolver,
		toolRuntime.tools.Shells,
	)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build transient Session state: %w", err)
	}
	toolInterpreter, err := toolset.NewInterpreter(toolRuntime.plans)
	if err != nil {
		return executionComposition{}, err
	}
	toolAuthorizer, err := executionadapter.NewToolAuthorizer(policy.approvals, toolInterpreter)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: Tool authorizer: %w", err)
	}
	maintainers, err := pluginservices.NewRunMaintenance(toolRuntime.pluginCalls, toolRuntime.memory,
		toolRuntime.skillLearning, cfg.stores.Runs, cfg.stores.Sessions, conversation.store)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build installed maintainers: %w", err)
	}
	modelContextCompactor, err := maintenance.NewCompactor(
		conversation.messages,
		modelServices.utilityModel,
		maintenance.NewLiveStateSnapshotter(toolRuntime.tools.Shells),
		toolRuntime.pluginCalls.CompactionInstructions,
		maintenance.CompactionPolicyValues{},
	)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: build compactor: %w", err)
	}
	var runMaintenance executionadapter.RunMaintenance = maintainers
	if cfg.maintenance != nil {
		runMaintenance = cfg.maintenance
	}
	interactionConfig := executionadapter.InteractionExecutorConfig{
		Lifetime:               lifetime.context,
		ExecutionTrees:         cfg.stores.ExecutorCheckpoints,
		OriginalToolResults:    toolRuntime.toolResults,
		Admission:              toolRuntime.admission,
		ValidatePluginSources:  toolRuntime.validatePluginSources,
		BuildID:                cfg.buildID,
		ChatResolver:           modelServices.chatResolver,
		ModelEvidence:          cfg.stores.ModelInvocations,
		CallComposition:        toolRuntime.callComposition,
		StreamModelResponses:   true,
		ToolInterpreter:        toolInterpreter,
		ToolPresenter:          toolset.Presenter{},
		ToolAuthorizer:         toolAuthorizer,
		ToolHooks:              workingContexts,
		Maintenance:            runMaintenance,
		ModelContextCompactor:  modelContextCompactor,
		ModelContextState:      workingContexts,
		CompactionHook:         workingContexts,
		ToolResolver:           toolRuntime.tools.Resolver,
		RestoreUserTools:       toolRuntime.restoreUserTools,
		ToolResultOffloadBytes: cfg.toolResultOffloadThreshold,
	}
	interactionExecutor, err := executionadapter.NewInteractionExecutor(interactionConfig)
	if err != nil {
		return executionComposition{}, fmt.Errorf("runtime: Interaction executor: %w", err)
	}
	if err := cfg.stores.Admission.RegisterUseOwner(interactionExecutor.UseOwner()); err != nil {
		return executionComposition{}, err
	}
	lifetime.executor = interactionExecutor
	toolRegistry, err := toolset.NewDiagnosticRegistry(cfg.defaultWorkspacePath, workspaceServices.files)
	if err != nil {
		return executionComposition{}, err
	}
	return executionComposition{
		hooks:             hooks,
		conversation:      conversation,
		models:            modelServices,
		tools:             toolRuntime,
		isolation:         isolation,
		workingContexts:   workingContexts,
		transientSessions: transientSessions,
		executor:          interactionExecutor,
		maintainers:       maintainers,
		toolRegistry:      toolRegistry,
	}, nil
}
