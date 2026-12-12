package toolset

import (
	"iter"
	"maps"
	"reflect"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
)

type resultProjection func(tool.Result) (tool.Result, string)

type outcomeProjection uint8

const planOutcomeProjection outcomeProjection = 1

type resultProjectionContract struct {
	project    resultProjection
	resultType reflect.Type
	enums      func() map[reflect.Type][]string
}

type builtInDescriptor struct {
	title         string
	safety        tool.SafetyClass
	orchestration bool
	outcome       outcomeProjection
}

var builtInDescriptors = map[builtincontract.Name]builtInDescriptor{
	builtincontract.Read:              {title: "Read a file", safety: tool.SafetyClassSafe},
	builtincontract.Glob:              {title: "Find files", safety: tool.SafetyClassSafe},
	builtincontract.Grep:              {title: "Search file contents", safety: tool.SafetyClassSafe},
	builtincontract.ReadShellOutput:   {title: "Read command output", safety: tool.SafetyClassSafe},
	builtincontract.ListSkills:        {title: "List available skills", safety: tool.SafetyClassSafe},
	builtincontract.LoadSkill:         {title: "Load a skill", safety: tool.SafetyClassSafe},
	builtincontract.ReadSkillResource: {title: "Read a skill resource", safety: tool.SafetyClassSafe},
	builtincontract.SearchTools:       {title: "Find and load tools", safety: tool.SafetyClassSafe},
	builtincontract.AskUser:           {title: "Ask the user", safety: tool.SafetyClassSafe},
	builtincontract.EnterPlanMode:     {title: "Enter plan mode", safety: tool.SafetyClassSafe},
	builtincontract.ExitPlanMode:      {title: "Exit plan mode", safety: tool.SafetyClassSafe},
	builtincontract.SetPlan:           {title: "Update the plan", safety: tool.SafetyClassSafe, outcome: planOutcomeProjection},
	builtincontract.ReadToolResult:    {title: "Read a tool result", safety: tool.SafetyClassSafe},
	builtincontract.RunScript:         {title: "Run a script", safety: tool.SafetyClassSafe},
	builtincontract.DelegateTask:      {title: "Delegate a task", safety: tool.SafetyClassSafe, orchestration: true},
	builtincontract.CreateGoal:        {title: "Create a goal", safety: tool.SafetyClassSafe},
	builtincontract.GetGoal:           {title: "Check goal progress", safety: tool.SafetyClassSafe},
	builtincontract.ReportGoalOutcome: {title: "Report the goal outcome", safety: tool.SafetyClassSafe},
	builtincontract.ProposeSkill:      {title: "Propose a skill", safety: tool.SafetyClassSafe},
	builtincontract.Edit:              {title: "Edit a file", safety: tool.SafetyClassWrite},
	builtincontract.ApplyPatch:        {title: "Apply a patch", safety: tool.SafetyClassWrite},
	builtincontract.Shell:             {title: "Run a command", safety: tool.SafetyClassExec},
	builtincontract.StopShell:         {title: "Stop a command", safety: tool.SafetyClassExec},
	builtincontract.ReleaseShell:      {title: "Discard saved command output", safety: tool.SafetyClassExec},
}

func resultContractFor(name builtincontract.Name) (resultProjectionContract, bool) {
	if name == builtincontract.RunScript {
		return scriptResultContract(), true
	}
	switch name.ResultShape() {
	case extension.ResultShapeCommand:
		return commandResultContract(), true
	case extension.ResultShapeSearch:
		return searchResultContract(), true
	case extension.ResultShapePatch:
		return patchResultContract(), true
	default:
		return resultProjectionContract{}, false
	}
}

func descriptors() iter.Seq2[builtincontract.Name, builtInDescriptor] {
	return func(yield func(builtincontract.Name, builtInDescriptor) bool) {
		for _, name := range slices.Sorted(maps.Keys(builtInDescriptors)) {
			if !yield(name, builtInDescriptors[name]) {
				return
			}
		}
	}
}

func descriptorFor(ref tool.Ref) (builtInDescriptor, bool) {
	name, ok := ref.BuiltIn()
	if !ok {
		return builtInDescriptor{}, false
	}
	descriptor, found := builtInDescriptors[name]
	return descriptor, found
}

func BuiltInTitle(ref tool.Ref) string {
	descriptor, _ := descriptorFor(ref)
	return descriptor.title
}
