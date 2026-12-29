package toolset

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	builtinadapter "github.com/Tangerg/flame/runtime/internal/adapter/toolset/builtin"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/skillcatalog"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/infra/shell"
	"github.com/Tangerg/flame/sdk/go/sandbox"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type BuildConfig struct {
	GoalAvailable     func(context.Context) (bool, error)
	Lifetime          context.Context
	UserHome          string
	SkillSources      skillcatalog.Sources
	SkillsUserDir     string
	CodeIntelligence  CodeIntelligence
	PlanAvailable     func(context.Context) (bool, error)
	ProposalAvailable func(context.Context) (bool, error)
	ResolveScript     ScriptResolver
	Plan              builtinadapter.PlanUseCases
	PlanMode          builtinadapter.PlanModePolicy
	ToolResults       builtinadapter.ToolResultStore
	SkillUsage        builtinadapter.SkillUsageRecorder
	SkillProposals    builtinadapter.SkillProposalSubmitter
	GoalReader        builtinadapter.GoalReader
	GoalReporter      builtinadapter.GoalOutcomeReporter

	DisabledTools func(context.Context) (map[tool.Ref]bool, error)
	// ReleaseTools and ServerTools list what a source offers while it still is
	// that release or that connection.
	ReleaseTools func(context.Context, plugin.Dependency) ([]backendadapter.Tool, error)
	ServerTools  func(context.Context, mcpserver.Name, framevalue.Digest) ([]mcp.Tool, error)

	SandboxShell         bool
	SandboxReadOnlyPaths []string
	ShellProgram         string
	ShellEnvironment     []string
	ShellBackend         string
	ShellChanges         func(string)
	Files                workspaceadapter.FileBrowser

	CodingWorkspaceTools bool
}

type Built struct {
	Resolver *Resolver
	Shells   *shell.Registry
}

func Build(config BuildConfig) (_ Built, err error) {
	if config.Lifetime == nil {
		return Built{}, errors.New("toolset: lifetime is required")
	}
	if config.UserHome == "" {
		return Built{}, errors.New("toolset: user home is required")
	}
	if !filepath.IsAbs(config.UserHome) {
		return Built{}, errors.New("toolset: user home must be absolute")
	}
	tracker := newReadTracker()

	confiner, confErr := sandbox.NewConfiner(config.UserHome, config.SandboxReadOnlyPaths)
	shells, err := shell.NewRegistry(shell.Config{
		Program: config.ShellProgram, Environment: config.ShellEnvironment,
		Confiner: confiner, Unconfinable: confErr, AlwaysJail: config.SandboxShell, Changed: config.ShellChanges,
	})
	if err != nil {
		return Built{}, fmt.Errorf("toolset: build shells: %w", err)
	}
	cleanupOnError := true
	defer func() {
		if cleanupOnError {
			err = errors.Join(err, shells.Close())
		}
	}()
	var shellTools []toolcontract.Tool
	if config.ShellProgram != "" {
		shellTools, err = builtinadapter.BuildShell(shells)
		if err != nil {
			return Built{}, fmt.Errorf("toolset: build shell tools: %w", err)
		}
	}

	askUserTool, err := builtinadapter.NewAskUser()
	if err != nil {
		return Built{}, fmt.Errorf("toolset: build ask_user: %w", err)
	}

	planFamily, err := builtinadapter.BuildPlan(config.PlanMode, config.Plan)
	if err != nil {
		return Built{}, fmt.Errorf("toolset: build plan family: %w", err)
	}
	toolResultTool, err := builtinadapter.NewToolResultReader(config.ToolResults)
	if err != nil {
		return Built{}, fmt.Errorf("toolset: build read_tool_result: %w", err)
	}
	goalGetTool, err := builtinadapter.NewGet(config.GoalReader)
	if err != nil {
		return Built{}, fmt.Errorf("toolset: build get_goal: %w", err)
	}
	goalReportTool, err := builtinadapter.NewReport(config.GoalReporter)
	if err != nil {
		return Built{}, fmt.Errorf("toolset: build report_goal_outcome: %w", err)
	}
	proposeSkillTool, err := builtinadapter.NewProposal(config.SkillProposals)
	if err != nil {
		return Built{}, fmt.Errorf("toolset: build propose_skill: %w", err)
	}
	resolver, err := newResolver(resolverDeps{
		SkillUsage:    config.SkillUsage,
		SkillsUserDir: config.SkillsUserDir, SkillSources: config.SkillSources,
		Shell:         shellTools,
		ShellBackend:  config.ShellBackend,
		Files:         config.Files,
		AskUser:       askUserTool,
		GoalAvailable: config.GoalAvailable,
		PlanAvailable: config.PlanAvailable,
		InPlanMode: func(ctx context.Context) (bool, error) {
			return config.PlanMode.InPlanMode(ctx, executionctx.SessionID(ctx))
		},
		ProposalAvailable: config.ProposalAvailable,
		EnterPlan:         planFamily.Enter,
		ExitPlan:          planFamily.Exit,
		UnplannedExit:     planFamily.UnplannedExit,
		Plan:              planFamily.Set,
		ToolResult:        toolResultTool,
		ResolveScript:     config.ResolveScript,
		GoalGet:           goalGetTool,
		GoalReport:        goalReportTool,
		ProposeSkill:      proposeSkillTool,
		CodeIntel:         config.CodeIntelligence,
		ReadTracker:       tracker,
		DisabledTools:     config.DisabledTools,
		ReleaseTools:      config.ReleaseTools,
		ServerTools:       config.ServerTools,

		CodingWorkspaceTools: config.CodingWorkspaceTools,
	})
	if err != nil {
		return Built{}, fmt.Errorf("toolset: build resolver: %w", err)
	}
	cleanupOnError = false
	return Built{
		Resolver: resolver,
		Shells:   shells,
	}, nil
}
