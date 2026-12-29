package toolset

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/adapter/integration/mcp"
	builtinadapter "github.com/Tangerg/flame/runtime/internal/adapter/toolset/builtin"
	workspaceadapter "github.com/Tangerg/flame/runtime/internal/adapter/workspace"
	"github.com/Tangerg/flame/runtime/internal/adapter/workspace/skillcatalog"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/keylock"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
	oteltool "github.com/Tangerg/scope/otel/tool"
)

type Resolver struct {
	goalAvailable     func(context.Context) (bool, error)
	telemetry         oteltool.Middleware
	skillSources      skillcatalog.Sources
	skillsUserDir     string
	skillUsage        builtinadapter.SkillUsageRecorder
	codeIntel         CodeIntelligence
	readTracker       *readTracker
	pathLocker        *keylock.Set
	shell             []toolcontract.Tool
	shellBackend      string
	files             workspaceadapter.FileBrowser
	planAvailable     func(context.Context) (bool, error)
	inPlanMode        func(context.Context) (bool, error)
	proposalAvailable func(context.Context) (bool, error)
	staticSpecs       []staticSpec
	resolveScript     ScriptResolver

	codingWorkspaceTools bool

	lateMu     sync.RWMutex
	createGoal toolcontract.Tool

	// Plugins and MCP servers publish what they offer independently.
	pluginTools atomic.Pointer[[]sourcedTool]
	mcpTools    atomic.Pointer[[]sourcedTool]

	disabledTools func(context.Context) (map[tool.Ref]bool, error)
	releaseTools  func(context.Context, plugin.Dependency) ([]backendadapter.Tool, error)
	serverTools   func(context.Context, mcpserver.Name, framevalue.Digest) ([]mcp.Tool, error)
}

type audience uint8

const (
	audienceBoth audience = iota
	audienceRoot
)

func (a audience) includes(group tool.Group) bool {
	return a == audienceBoth || group == tool.GroupRoot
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
	GoalAvailable     func(context.Context) (bool, error)
	PlanAvailable     func(context.Context) (bool, error)
	InPlanMode        func(context.Context) (bool, error)
	ProposalAvailable func(context.Context) (bool, error)
	SkillSources      skillcatalog.Sources
	SkillsUserDir     string
	SkillUsage        builtinadapter.SkillUsageRecorder
	Shell             []toolcontract.Tool
	ShellBackend      string
	Files             workspaceadapter.FileBrowser
	AskUser           toolcontract.Tool
	EnterPlan         toolcontract.Tool
	ExitPlan          toolcontract.Tool
	UnplannedExit     toolcontract.Tool
	Plan              toolcontract.Tool
	ToolResult        toolcontract.Tool
	ResolveScript     ScriptResolver
	GoalGet           toolcontract.Tool
	GoalReport        toolcontract.Tool
	ProposeSkill      toolcontract.Tool
	CodeIntel         CodeIntelligence
	ReadTracker       *readTracker
	DisabledTools     func(context.Context) (map[tool.Ref]bool, error)
	ReleaseTools      func(context.Context, plugin.Dependency) ([]backendadapter.Tool, error)
	ServerTools       func(context.Context, mcpserver.Name, framevalue.Digest) ([]mcp.Tool, error)

	CodingWorkspaceTools bool
}

func newResolver(d resolverDeps) (*Resolver, error) {
	if err := dependency.Require("toolset: resolver", dependency.Set{
		"read tracker":                  d.ReadTracker,
		"code intelligence":             d.CodeIntel,
		"skill usage recorder":          d.SkillUsage,
		"goal availability":             d.GoalAvailable,
		"plan availability":             d.PlanAvailable,
		"plan mode":                     d.InPlanMode,
		"skill proposal availability":   d.ProposalAvailable,
		"disabled tools":                d.DisabledTools,
		"tools of a plugin release":     d.ReleaseTools,
		"tools of an MCP server":        d.ServerTools,
		"ask_user":                      d.AskUser,
		"enter_plan_mode":               d.EnterPlan,
		"exit_plan_mode":                d.ExitPlan,
		"exit_plan_mode without a plan": d.UnplannedExit,
		"set_plan":                      d.Plan,
		"read_tool_result":              d.ToolResult,
		"script engine resolver":        d.ResolveScript,
		"get_goal":                      d.GoalGet,
		"report_goal_outcome":           d.GoalReport,
		"propose_skill":                 d.ProposeSkill,
	}); err != nil {
		return nil, err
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
		codeIntel:     d.CodeIntel,
		readTracker:   d.ReadTracker,
		pathLocker:    keylock.NewSet(),
		disabledTools: d.DisabledTools,
		releaseTools:  d.ReleaseTools,
		serverTools:   d.ServerTools,

		codingWorkspaceTools: d.CodingWorkspaceTools,
	}
	return resolver, nil
}

func (r *Resolver) appendStatic(ctx context.Context, into *manifestBuilder, at placement, group tool.Group) {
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

func (r *Resolver) UseCreateGoalTool(createGoal toolcontract.Tool) {
	r.lateMu.Lock()
	defer r.lateMu.Unlock()
	r.createGoal = createGoal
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

func (r *Resolver) Manifest(ctx context.Context, group tool.Group, retained *Retained, restrictions *tool.Restrictions) (Manifest, error) {
	if err := retained.validate(); err != nil {
		return Manifest{}, err
	}
	resolved, err := r.resolve(ctx, group, retained, restrictions)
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

func (r *Resolver) workflowOffers(ctx context.Context, restrictions *tool.Restrictions, createGoal toolcontract.Tool, retained *Retained) (workflowOffers, error) {
	if retained != nil {
		return retained.Workflows, nil
	}
	var offers workflowOffers
	if restrictions == nil || restrictions.Allows(builtin.SetPlan) {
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
	if restrictions == nil || restrictions.Allows(builtin.ProposeSkill) {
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

func (r *Resolver) resolve(ctx context.Context, group tool.Group, retained *Retained, restrictions *tool.Restrictions) (_ manifestBuilder, err error) {
	if !group.Valid() {
		return manifestBuilder{}, fmt.Errorf("toolset: unsupported tool group %q", group)
	}
	cwd := executionctx.Scope(ctx).Directory()
	if cwd.Empty() {
		return manifestBuilder{}, errors.New("toolset: resolve tools without an attached run workspace")
	}
	var createGoal toolcontract.Tool
	var offers workflowOffers
	if group == tool.GroupRoot {
		if restrictions == nil {
			createGoal = r.createGoalTool()
		}
		offers, err = r.workflowOffers(ctx, restrictions, createGoal, retained)
		if err != nil {
			return manifestBuilder{}, err
		}
	}
	localTools, err := openCWDTools(cwd, r.files, r.codeIntel, r.readTracker, r.pathLocker)
	if err != nil {
		return manifestBuilder{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, localTools.close())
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
			if candidate != nil && restrictions.Allows(builtin.Name(candidate.Definition().Name)) {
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
	if err := r.resolveSkillTools(ctx, cwd, retained, &tools); err != nil {
		return manifestBuilder{}, err
	}
	tools.direct(localTools.readSearch...)
	if codingWorkspaceTools {
		tools.direct(localTools.edit, localTools.applyPatch)
	}
	if err := r.resolveSourcedTools(ctx, retained, &tools); err != nil {
		return manifestBuilder{}, err
	}
	if retained != nil && retained.ShellBackend != "" && retained.ShellBackend != r.shellBackend {
		return manifestBuilder{}, fmt.Errorf("%w: the captured shell backend is unavailable", plugin.ErrStale)
	}
	if codingWorkspaceTools && (retained == nil || retained.ShellBackend != "") {
		tools.shellBackend = r.shellBackend
		tools.direct(r.shell...)
	}
	var engine extension.ContributionSource
	if retained != nil {
		engine = retained.ScriptEngine
	}
	if retained == nil || engine != (extension.ContributionSource{}) {
		tools.script, err = r.resolveScript(ctx, engine)
		if err != nil {
			return manifestBuilder{}, err
		}
	}
	r.appendStatic(ctx, &tools, afterSkill, group)
	tools.direct(tools.script.Tool)
	r.appendStatic(ctx, &tools, interactionTail, group)
	if group == tool.GroupRoot {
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

func (r *Resolver) resolveSkillTools(ctx context.Context, cwd session.Workspace, retained *Retained, tools *manifestBuilder) error {
	var kept *skillcatalog.Selection
	if retained != nil {
		kept = &retained.Skills
	}
	readers, err := builtinadapter.BuildReaders(ctx, cwd, r.skillsUserDir, r.skillUsage, r.skillSources, kept)
	if err != nil {
		return fmt.Errorf("toolset: resolve skill tools: %w", err)
	}
	for _, reader := range readers.Tools {
		described, err := describeSkillTool(reader)
		if err != nil {
			return err
		}
		switch builtin.Name(described.Definition().Name) {
		case builtin.LoadSkill, builtin.ReadSkillResource:
			tools.direct(described)
		default:
			tools.deferTools(described)
		}
	}
	tools.skills = readers.Selection
	tools.skillDirectory = skillDirectory(readers.Summaries)
	return nil
}
