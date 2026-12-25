package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/pluginservices"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/promptsource"
	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/goals"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	framehost "github.com/Tangerg/frame/runtime/host"
	frame "github.com/Tangerg/frame/sdk/go"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type toolEnvironment struct {
	models                modelEnvironment
	tools                 toolset.Built
	shellChanges          notificationRelay[string]
	mcp                   *mcp.Pool
	skills                *workspace.Skills
	plans                 *sessions.PlanCoordinator
	toolResults           *pluginservices.ToolResults
	pluginCalls           *pluginservices.CommandCalls
	callComposition       *pluginservices.CallComposition
	publishedServices     []frame.Implementation
	admission             framehost.Admission
	validatePluginSources func(context.Context, []plugin.Activation, []plugin.Dependency) error
	restoreUserTools      func(context.Context, []mcp.UserToolBinding) (map[tool.Ref]toolcontract.Tool, error)
}

type toolEnvironmentDependencies struct {
	framework      *frameworkComposition
	publish        invalidation.Publish
	packageSkills  promptsource.PackageSkills
	registry       *plugins.Registry
	lifetime       *runtimeLifetime
	config         assemblyConfig
	approvalPolicy *approvals.RuntimePolicy
	goalReader     *goals.Reader
	goalStore      goals.Store
	workspace      workspaceComposition
}

type toolEnvironmentBuilder func(context.Context, toolEnvironmentDependencies) (toolEnvironment, error)

func (environment *toolEnvironment) composeModels(ctx context.Context, deps toolEnvironmentDependencies, commandCalls *pluginservices.CommandCalls) error {
	cfg := deps.config
	providerAdapters := cfg.modelProviders
	if providerAdapters == nil {
		installed, err := pluginservices.NewModelProviders(pluginservices.ModelProvidersConfig{
			Lifetime: deps.lifetime.context, Framework: deps.framework.host, Admission: environment.admission, Installations: cfg.stores.Installations,
			Selections: cfg.stores.ProviderSelections, Backends: deps.framework.backends,
		})
		if err != nil {
			return err
		}
		deps.lifetime.resources = append(deps.lifetime.resources, installed.Close)
		providerAdapters = installed
	}
	modelServices, err := buildModelEnvironment(ctx, cfg, providerAdapters, deps.publish)
	if err != nil {
		return err
	}
	environment.callComposition, err = pluginservices.NewCallComposition(commandCalls, environment.admission)
	if err != nil {
		return err
	}
	independent, err := pluginservices.NewIndependentModels(environment.callComposition, modelServices.chatResolver, cfg.stores.UtilityRole, cfg.defaultSelection)
	if err != nil {
		return err
	}
	modelServices.utilityModel, err = modeladapter.NewUtilityWriter(independent.Utility())
	if err != nil {
		return err
	}
	environment.models = modelServices
	generation, generationErr := independent.Implementation()
	embedding, embeddingErr := pluginservices.EmbeddingRoleImplementation(modelServices.liveEmbedder.Resolve)
	conversation, conversationErr := pluginservices.ConversationImplementation(cfg.stores.Conversations)
	environment.publishedServices = append(environment.publishedServices, generation, embedding, conversation)
	return errors.Join(generationErr, embeddingErr, conversationErr)
}

func (environment *toolEnvironment) composeSkills(deps toolEnvironmentDependencies, reviews *pluginservices.SkillGovernance) (promptsource.SkillSources, error) {
	personalLibrary := deps.workspace.skillStore
	personalRoot := personalLibrary.Library()
	skillSource, err := promptsource.NewSkillSource(personalRoot, personalRoot)
	if err != nil {
		return promptsource.SkillSources{}, fmt.Errorf("runtime: user skill source: %w", err)
	}
	skillSources := promptsource.SkillSources{Packages: deps.packageSkills, Discover: reviews.Discover}
	skillCatalog, err := promptsource.NewSkills(personalRoot, skillSources)
	if err != nil {
		return promptsource.SkillSources{}, err
	}
	environment.skills, err = workspace.NewSkills(deps.workspace.scope, skillCatalog, personalLibrary, reviews)
	if err != nil {
		return promptsource.SkillSources{}, err
	}
	library, err := pluginservices.SkillLibraryImplementations(reviews, skillSource, personalLibrary)
	if err != nil {
		return promptsource.SkillSources{}, err
	}
	environment.publishedServices = append(environment.publishedServices, library...)
	return skillSources, nil
}

func buildToolEnvironment(ctx context.Context, deps toolEnvironmentDependencies) (toolEnvironment, error) {
	cfg := deps.config
	admission := cfg.stores.Admission
	commands := deps.framework.commands
	mcpPool, err := mcp.Open(ctx, deps.lifetime.context, cfg.stores.MCPAuthorization(), deps.registry, cfg.mcpExecutables, deps.publish)
	if err != nil {
		return toolEnvironment{}, fmt.Errorf("runtime: open MCP connections: %w", err)
	}
	deps.framework.pool = mcpPool
	environment := toolEnvironment{mcp: mcpPool, shellChanges: newNotificationRelay[string]()}
	environment.admission = admission
	environment.validatePluginSources = func(ctx context.Context, bindings []plugin.Activation, resources []plugin.Dependency) error {
		return plugins.ValidateExecutionSourcesUnder(ctx, deps.framework.host, deps.framework.backends.ValidateCapturedBindingUnder, bindings, resources)
	}
	reserved, err := hostOperations()
	if err != nil {
		return environment, err
	}
	commandCalls, err := pluginservices.NewCommandCalls(pluginservices.CommandCallsConfig{
		Host: deps.framework.host, HostOperations: reserved, Installations: cfg.stores.Installations,
		Selections: cfg.stores.ProviderSelections, Compositions: cfg.stores.PluginCompositions,
		Backends: deps.framework.backends, Routing: commands, Running: cfg.stores.Idempotency, Publish: deps.publish,
	})
	if err != nil {
		return environment, err
	}
	environment.plans, err = sessions.NewPlanCoordinator(sessions.PlanDependencies{
		Store: cfg.stores.Plan, Workflow: commandCalls, Now: time.Now, Invalidations: deps.publish,
	})
	if err != nil {
		return environment, err
	}
	environment.pluginCalls = commandCalls
	if err := environment.composeModels(ctx, deps, commandCalls); err != nil {
		return environment, err
	}
	environment.restoreUserTools = mcpPool.RestoreUserTools
	reviews, err := pluginservices.NewSkillGovernance(commandCalls, deps.workspace.skillLibraries)
	if err != nil {
		return environment, err
	}
	skillSources, err := environment.composeSkills(deps, reviews)
	if err != nil {
		return environment, err
	}
	environment.toolResults, err = pluginservices.NewToolResults(cfg.stores.Installations, deps.framework.backends)
	if err != nil {
		return environment, err
	}
	var shellBackend string
	if cfg.distribution.Shell != "" {
		shellBackend, err = nativeBackendID(cfg.distribution.Shell)
		if err != nil {
			return environment, fmt.Errorf("runtime: bind Shell backend: %w", err)
		}
	}
	buildConfig := toolset.BuildConfig{
		Lifetime:      deps.lifetime.context,
		UserHome:      cfg.userHome,
		SkillsUserDir: cfg.skillsUserDir, SkillSources: skillSources,
		CodeIntelligence:  commandCalls,
		GoalAvailable:     commandCalls.GoalAvailable,
		PlanAvailable:     commandCalls.PlanAvailable,
		ProposalAvailable: reviews.ProposalAvailable,
		ResolveScript:     commandCalls.ResolveScriptTool,
		Plan:              environment.plans,
		ListMCPExposure:   cfg.stores.MCPServers.ListExposure,
		RestoreInstalledMCP: func(ctx context.Context, refs []tool.Ref, activations []plugin.Activation) ([]toolcontract.Tool, func() error, error) {
			return deps.framework.backends.RestoreInstalledTools(ctx, refs, activations)
		},
		SkillProposals:       environment.skills,
		SandboxShell:         cfg.sandboxShell,
		SandboxReadOnlyPaths: cfg.sandboxReadOnlyPaths,
		ShellProgram:         cfg.distribution.Shell,
		ShellChanges:         environment.shellChanges.publish,
		ShellBackend:         shellBackend,
		Files:                deps.workspace.files,

		CodingWorkspaceTools: cfg.distribution.WorkspaceTools == workspaceToolsCoding,
	}
	buildConfig.SkillUsage = deps.workspace.skillStore
	buildConfig.PlanMode = deps.approvalPolicy
	buildConfig.ToolResults = cfg.stores.ToolResults
	buildConfig.GoalReader = deps.goalReader
	buildConfig.GoalReporter, err = goals.NewOutcomeReporter(deps.goalStore, commandCalls, deps.publish)
	if err != nil {
		return environment, err
	}
	builtToolset, err := toolset.Build(buildConfig)
	if err != nil {
		return environment, fmt.Errorf("runtime: build tools: %w", err)
	}
	deps.lifetime.onClose(builtToolset.Shells.Close)
	if err := mcpPool.SetToolSink(builtToolset.Resolver.SetExternalTools); err != nil {
		return environment, err
	}
	if err := deps.framework.backends.SetToolSink(builtToolset.Resolver.SetBackendTools); err != nil {
		return environment, err
	}
	environment.tools = builtToolset
	return environment, nil
}
