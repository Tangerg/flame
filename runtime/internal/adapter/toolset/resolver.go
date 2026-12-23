package toolset

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	"github.com/Tangerg/flame/runtime/internal/adapter/toolset/builtin"
	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/promptsource"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/keylock"
	toolcontract "github.com/Tangerg/scope/core/tool"
	oteltool "github.com/Tangerg/scope/otel/tool"
	"github.com/samber/lo"
)

type Resolver struct {
	goalAvailable     func(context.Context) (bool, error)
	telemetry         oteltool.Middleware
	skillSources      promptsource.SkillSources
	skillsUserDir     string
	skillUsage        builtin.SkillUsageRecorder
	codeIntel         CodeIntelligence
	readTracker       *readTracker
	pathLocker        *keylock.Set
	shell             []toolcontract.Tool
	shellBackend      string
	files             workspace.FileBrowser
	planAvailable     func(context.Context) (bool, error)
	inPlanMode        func(context.Context) (bool, error)
	proposalAvailable func(context.Context) (bool, error)
	staticSpecs       []staticSpec
	resolveScript     ScriptResolver

	codingWorkspaceTools bool

	lateMu     sync.RWMutex
	createGoal toolcontract.Tool

	// Installed backends and external servers publish their catalogs independently.
	backendTools  atomic.Pointer[[]mcp.Tool]
	externalTools atomic.Pointer[[]mcp.Tool]

	listMCPExposure     func(context.Context) (domaintool.ExposurePolicy, error)
	restoreInstalledMCP func(context.Context, []domaintool.Ref, []plugin.Activation) ([]toolcontract.Tool, func() error, error)
}

type audience uint8

const (
	audienceBoth audience = iota
	audienceRoot
)

func (a audience) includes(group domaintool.Group) bool {
	return a == audienceBoth || group == domaintool.GroupRoot
}

type placement uint8

const (
	afterSkill placement = iota
	interactionTail
	rootTail
)

type availability uint8

const (
	alwaysAvailable availability = iota
	whenPlanAvailable
	whenExitUnplanned
	whenProposalAvailable
	goalRunsOnly
)

func (a availability) admits(ctx context.Context, offers workflowOffers) bool {
	switch a {
	case whenPlanAvailable:
		return offers.Plan
	case whenExitUnplanned:
		return offers.UnplannedExit
	case whenProposalAvailable:
		return offers.ProposeSkill
	case goalRunsOnly:
		_, owned := executionctx.GoalIncarnationID(ctx)
		return owned
	default:
		return true
	}
}

type staticSpec struct {
	tool         toolcontract.Tool
	audience     audience
	placement    placement
	availability availability
	deferred     bool
}

type resolverDeps struct {
	GoalAvailable       func(context.Context) (bool, error)
	PlanAvailable       func(context.Context) (bool, error)
	InPlanMode          func(context.Context) (bool, error)
	ProposalAvailable   func(context.Context) (bool, error)
	SkillSources        promptsource.SkillSources
	SkillsUserDir       string
	SkillUsage          builtin.SkillUsageRecorder
	Shell               []toolcontract.Tool
	ShellBackend        string
	Files               workspace.FileBrowser
	AskUser             toolcontract.Tool
	EnterPlan           toolcontract.Tool
	ExitPlan            toolcontract.Tool
	UnplannedExit       toolcontract.Tool
	Plan                toolcontract.Tool
	ToolResult          toolcontract.Tool
	ResolveScript       ScriptResolver
	GoalGet             toolcontract.Tool
	GoalReport          toolcontract.Tool
	ProposeSkill        toolcontract.Tool
	CodeIntel           CodeIntelligence
	ReadTracker         *readTracker
	ListMCPExposure     func(context.Context) (domaintool.ExposurePolicy, error)
	RestoreInstalledMCP func(context.Context, []domaintool.Ref, []plugin.Activation) ([]toolcontract.Tool, func() error, error)

	CodingWorkspaceTools bool
}

func newResolver(d resolverDeps) (*Resolver, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{"read tracker", d.ReadTracker}, {"code intelligence", d.CodeIntel}, {"Skill usage recorder", d.SkillUsage},
		{"Goal availability", d.GoalAvailable}, {"Plan availability", d.PlanAvailable}, {"Plan mode", d.InPlanMode}, {"Skill proposal availability", d.ProposalAvailable},
		{"MCP exposure policy", d.ListMCPExposure}, {"installed MCP restoration", d.RestoreInstalledMCP},
		{"ask_user", d.AskUser}, {"enter_plan_mode", d.EnterPlan}, {"exit_plan_mode", d.ExitPlan}, {"exit_plan_mode without a plan", d.UnplannedExit}, {"set_plan", d.Plan},
		{"read_tool_result", d.ToolResult}, {"script engine resolver", d.ResolveScript}, {"get_goal", d.GoalGet}, {"report_goal_outcome", d.GoalReport}, {"propose_skill", d.ProposeSkill},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("toolset: resolver %s is required", required.name)
		}
	}
	if err := d.SkillSources.Validate(); err != nil {
		return nil, fmt.Errorf("toolset: %w", err)
	}
	telemetry, err := oteltool.NewMiddleware(oteltool.MiddlewareConfig{})
	if err != nil {
		return nil, fmt.Errorf("toolset: instrument tool calls: %w", err)
	}
	resolver := &Resolver{
		telemetry:     telemetry,
		skillsUserDir: d.SkillsUserDir, skillSources: d.SkillSources,
		skillUsage:        d.SkillUsage,
		shell:             slices.Clone(d.Shell),
		shellBackend:      d.ShellBackend,
		files:             d.Files,
		goalAvailable:     d.GoalAvailable,
		resolveScript:     d.ResolveScript,
		planAvailable:     d.PlanAvailable,
		inPlanMode:        d.InPlanMode,
		proposalAvailable: d.ProposalAvailable,
		staticSpecs: []staticSpec{
			{tool: d.AskUser, audience: audienceBoth, placement: interactionTail},
			{tool: d.EnterPlan, audience: audienceRoot, placement: interactionTail, availability: whenPlanAvailable},
			{tool: d.ExitPlan, audience: audienceRoot, placement: interactionTail, availability: whenPlanAvailable},
			{tool: d.UnplannedExit, audience: audienceRoot, placement: interactionTail, availability: whenExitUnplanned},
			{tool: d.Plan, audience: audienceRoot, placement: afterSkill, availability: whenPlanAvailable},
			{tool: d.ToolResult, audience: audienceBoth, placement: afterSkill},
			{tool: d.ProposeSkill, audience: audienceRoot, placement: afterSkill, availability: whenProposalAvailable, deferred: true},
			{tool: d.GoalGet, audience: audienceRoot, placement: rootTail},
			{tool: d.GoalReport, audience: audienceRoot, placement: rootTail, availability: goalRunsOnly},
		},
		codeIntel:           d.CodeIntel,
		readTracker:         d.ReadTracker,
		pathLocker:          keylock.NewSet(),
		listMCPExposure:     d.ListMCPExposure,
		restoreInstalledMCP: d.RestoreInstalledMCP,

		codingWorkspaceTools: d.CodingWorkspaceTools,
	}
	return resolver, nil
}

func (r *Resolver) appendStatic(ctx context.Context, into *manifestBuilder, at placement, group domaintool.Group) {
	for _, spec := range r.staticSpecs {
		if spec.placement != at || !spec.audience.includes(group) || !spec.availability.admits(ctx, into.workflows) {
			continue
		}
		if spec.deferred {
			into.deferTools(spec.tool)
		} else {
			into.direct(spec.tool)
		}
	}
}

func (r *Resolver) UseCreateGoalTool(tool toolcontract.Tool) {
	r.lateMu.Lock()
	defer r.lateMu.Unlock()
	r.createGoal = tool
}

func (r *Resolver) createGoalTool() toolcontract.Tool {
	r.lateMu.RLock()
	defer r.lateMu.RUnlock()
	return r.createGoal
}

// A replaced or compacted context must earn fresh read-before-write authority.
func (r *Resolver) ForgetSessionContext(sessionID identity.SessionID) {
	r.readTracker.forgetSession(sessionID)
}

// Sessions may share a working tree, so invalidating only the requesting Session
// would leave sibling authority stale.
func (r *Resolver) ForgetWorkspace(root string) {
	r.readTracker.forgetWorkspace(root)
}

func (r *Resolver) toolsForCWD(cwd string) (cwdTools, error) {
	return openCWDTools(cwd, r.files, r.codeIntel, r.readTracker, r.pathLocker)
}

func (r *Resolver) Manifest(ctx context.Context, group domaintool.Group, retained *Retained, restrictions *domaintool.Restrictions) (Manifest, error) {
	if err := retained.validate(); err != nil {
		return Manifest{}, err
	}
	capture := &promptsource.SkillCapture{}
	if retained != nil {
		capture.Restore = true
		capture.Command = retained.SkillDiscovery
	}
	resolved, err := r.resolve(ctx, group, resolution{retained: retained, restrictions: restrictions, capture: capture})
	if err != nil {
		return Manifest{}, err
	}
	manifest, err := resolved.manifest(r.telemetry)
	if err == nil {
		err = retained.validateManifest(manifest)
	}
	if err != nil {
		return Manifest{}, errors.Join(err, resolved.close())
	}
	return manifest, nil
}

func (r *Resolver) workflowOffers(ctx context.Context, restrictions *domaintool.Restrictions, createGoal toolcontract.Tool, retained *Retained) (workflowOffers, error) {
	if retained != nil {
		return retained.Workflows, nil
	}
	var offers workflowOffers
	if restrictions == nil || restrictions.Allows(builtincontract.SetPlan) {
		available, err := r.planAvailable(ctx)
		if err != nil {
			return workflowOffers{}, err
		}
		offers.Plan = available
	}
	if restrictions == nil && !offers.Plan {
		// A withdrawn Plan provider must not leave the Session read-only forever.
		inPlanMode, err := r.inPlanMode(ctx)
		if err != nil {
			return workflowOffers{}, err
		}
		offers.UnplannedExit = inPlanMode
	}
	if restrictions == nil || restrictions.Allows(builtincontract.ProposeSkill) {
		available, err := r.proposalAvailable(ctx)
		if err != nil {
			return workflowOffers{}, err
		}
		offers.ProposeSkill = available
	}
	if createGoal != nil {
		available, err := r.goalAvailable(ctx)
		if err != nil {
			return workflowOffers{}, err
		}
		offers.CreateGoal = available
	}
	return offers, nil
}

// A catalog query has no execution capture, restrictions or retained bindings.
type resolution struct {
	retained     *Retained
	restrictions *domaintool.Restrictions
	capture      *promptsource.SkillCapture
}

func (r *Resolver) resolve(ctx context.Context, group domaintool.Group, request resolution) (_ manifestBuilder, err error) {
	retained, restrictions := request.retained, request.restrictions
	if !group.Valid() {
		return manifestBuilder{}, fmt.Errorf("toolset: unsupported Tool group %q", group)
	}
	cwd, attached := executionctx.CWD(ctx)
	if !attached {
		return manifestBuilder{}, errors.New("toolset: resolve Tools without an attached Run workspace")
	}
	var createGoal toolcontract.Tool
	var offers workflowOffers
	if group == domaintool.GroupRoot {
		if restrictions == nil {
			createGoal = r.createGoalTool()
		}
		offers, err = r.workflowOffers(ctx, restrictions, createGoal, retained)
		if err != nil {
			return manifestBuilder{}, err
		}
	}
	localTools, err := r.toolsForCWD(cwd)
	if err != nil {
		return manifestBuilder{}, err
	}
	release := localTools.close
	defer func() {
		if err != nil {
			err = errors.Join(err, release())
		}
	}()
	codingWorkspaceTools := r.codingWorkspaceTools
	if retained != nil {
		codingWorkspaceTools = retained.CodingWorkspaceTools
	}
	tools := manifestBuilder{
		close: localTools.close, workflows: offers, codingWorkspaceTools: codingWorkspaceTools,
	}
	if restrictions != nil {
		offer := func(candidate toolcontract.Tool) {
			if candidate != nil && restrictions.Allows(builtincontract.Name(candidate.Definition().Name)) {
				tools.direct(candidate)
			}
		}
		for _, candidate := range localTools.readSearch {
			offer(candidate)
		}
		if codingWorkspaceTools {
			offer(localTools.edit)
			offer(localTools.applyPatch)
		}
		for _, spec := range r.staticSpecs {
			if spec.audience.includes(group) && spec.availability.admits(ctx, tools.workflows) {
				offer(spec.tool)
			}
		}
		return tools, tools.bindDiscovery()
	}
	if err := r.resolveSkillTools(ctx, cwd, request, &tools); err != nil {
		return manifestBuilder{}, err
	}
	tools.direct(localTools.readSearch...)
	if codingWorkspaceTools {
		tools.direct(localTools.edit, localTools.applyPatch)
	}
	mcpTools, closeMCP, err := r.resolveMCPTools(ctx, retained)
	if err != nil {
		return manifestBuilder{}, err
	}
	if closeMCP != nil {
		release = sync.OnceValue(func() error { return errors.Join(closeMCP(), localTools.close()) })
		tools.close = release
	}
	tools.deferred = append(tools.deferred, mcpTools...)
	if retained != nil && retained.ShellBackend != "" && retained.ShellBackend != r.shellBackend {
		return manifestBuilder{}, fmt.Errorf("%w: the captured Shell backend is unavailable", plugin.ErrStale)
	}
	if codingWorkspaceTools && (retained == nil || retained.ShellBackend != "") {
		tools.shellBackend = r.shellBackend
		tools.direct(r.shell...)
	}
	var scriptSource extension.ContributionSource
	var activations []plugin.Activation
	if retained != nil {
		scriptSource = retained.ScriptEngine
		activations = retained.Bindings
	}
	if retained == nil || scriptSource != (extension.ContributionSource{}) {
		engine, err := r.resolveScript(ctx, scriptSource, activations)
		if err != nil {
			return manifestBuilder{}, err
		}
		tools.script = engine
	}
	r.appendStatic(ctx, &tools, afterSkill, group)
	tools.direct(tools.script.Tool)
	r.appendStatic(ctx, &tools, interactionTail, group)
	if group == domaintool.GroupRoot {
		if tools.workflows.CreateGoal {
			tools.direct(createGoal)
		}
		r.appendStatic(ctx, &tools, rootTail, group)
	}
	if err := tools.bindDiscovery(); err != nil {
		return manifestBuilder{}, err
	}
	return tools, nil
}

func (m *manifestBuilder) bindDiscovery() error {
	if err := m.bindModelNames(); err != nil {
		return err
	}
	if len(m.deferred) == 0 {
		return nil
	}
	search, err := newDiscovery(m.deferred, m.skillDirectory)
	if err != nil {
		return fmt.Errorf("toolset: resolve search_tools: %w", err)
	}
	m.direct(search)
	m.discovery = search
	return nil
}

func (r *Resolver) resolveSkillTools(ctx context.Context, cwd string, request resolution, tools *manifestBuilder) error {
	var resources []plugin.Dependency
	sources := r.skillSources
	if request.retained != nil {
		resources = append([]plugin.Dependency{}, request.retained.Resources...)
	}
	sources.Capture = request.capture
	readers, err := builtin.BuildReaders(ctx, cwd, r.skillsUserDir, r.skillUsage, sources, resources)
	if err != nil {
		return fmt.Errorf("toolset: resolve skill tools: %w", err)
	}
	if request.capture != nil {
		tools.skillDiscovery = *request.capture
	}
	for _, reader := range readers.Tools {
		described, err := describeSkillTool(reader)
		if err != nil {
			return err
		}
		name := builtincontract.Name(described.Definition().Name)
		if len(readers.Summaries) > 0 && (name == builtincontract.LoadSkill || name == builtincontract.ReadSkillResource) {
			tools.direct(described)
		} else {
			tools.deferTools(described)
		}
	}
	tools.installations = readers.Dependencies
	tools.skillDirectory = skillDirectory(readers.Summaries)

	return nil
}
