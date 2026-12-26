package builtin

import (
	"maps"
	"slices"
)

type Name string

const (
	ApplyPatch        Name = "apply_patch"
	AskUser           Name = "ask_user"
	CreateGoal        Name = "create_goal"
	DelegateTask      Name = "delegate_task"
	Edit              Name = "edit"
	EnterPlanMode     Name = "enter_plan_mode"
	ExitPlanMode      Name = "exit_plan_mode"
	GetGoal           Name = "get_goal"
	Glob              Name = "glob"
	Grep              Name = "grep"
	ListSkills        Name = "list_skills"
	LoadSkill         Name = "load_skill"
	ProposeSkill      Name = "propose_skill"
	Read              Name = "read"
	ReadShellOutput   Name = "read_shell_output"
	ReadSkillResource Name = "read_skill_resource"
	ReadToolResult    Name = "read_tool_result"
	ReleaseShell      Name = "release_shell"
	ReportGoalOutcome Name = "report_goal_outcome"
	RunScript         Name = "run_script"
	SearchTools       Name = "search_tools"
	SetPlan           Name = "set_plan"
	Shell             Name = "shell"
	StopShell         Name = "stop_shell"
)

func Names() []Name { return slices.Sorted(maps.Keys(presentations)) }

func (Name) JSONSchemaEnum() []string {
	names := Names()
	values := make([]string, len(names))
	for index, name := range names {
		values[index] = string(name)
	}
	return values
}

func (n Name) Valid() bool {
	_, known := presentations[n]
	return known
}
