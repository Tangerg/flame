package tool

import "github.com/Tangerg/flame/sdk/go/builtin"

type SafetyClass string

const (
	// Network-reaching tools are not safe even when they only read remote state.
	SafetyClassSafe    SafetyClass = "safe"
	SafetyClassWrite   SafetyClass = "write"
	SafetyClassExec    SafetyClass = "exec"
	SafetyClassNetwork SafetyClass = "network"
)

func (s SafetyClass) Valid() bool {
	switch s {
	case SafetyClassSafe, SafetyClassWrite, SafetyClassExec, SafetyClassNetwork:
		return true
	default:
		return false
	}
}

// External tools and new built-ins require execution privileges until
// Runtime explicitly grants a narrower class.
const DefaultSafetyClass = SafetyClassExec

func (r Ref) SafetyClass() SafetyClass {
	name, _ := r.BuiltIn()
	switch name {
	case builtin.Read, builtin.Glob, builtin.Grep, builtin.ReadShellOutput,
		builtin.ListSkills, builtin.LoadSkill, builtin.ReadSkillResource, builtin.SearchTools,
		builtin.AskUser, builtin.EnterPlanMode, builtin.ExitPlanMode, builtin.SetPlan,
		builtin.ReadToolResult, builtin.RunScript, builtin.CreateGoal, builtin.GetGoal,
		builtin.ReportGoalOutcome, builtin.ProposeSkill:
		return SafetyClassSafe
	case builtin.Edit, builtin.ApplyPatch:
		return SafetyClassWrite
	default:
		return DefaultSafetyClass
	}
}

// Diagnostic says whether a person may call the Tool directly, without a Run.
func (r Ref) Diagnostic() bool {
	name, _ := r.BuiltIn()
	switch name {
	case builtin.Read, builtin.Glob, builtin.Grep:
		return true
	default:
		return false
	}
}

type FileMutationScope string

const (
	FileMutationNone             FileMutationScope = "none"
	FileMutationWithinWorkspace  FileMutationScope = "withinWorkspace"
	FileMutationOutsideWorkspace FileMutationScope = "outsideWorkspace"
	FileMutationUnknown          FileMutationScope = "unknown"
)

func (f FileMutationScope) Valid() bool {
	return f == FileMutationNone || f == FileMutationWithinWorkspace ||
		f == FileMutationOutsideWorkspace || f == FileMutationUnknown
}
