package builtin

import "github.com/Tangerg/flame/sdk/go/extension"

type ToolCategory string

const (
	CategoryShell  ToolCategory = "shell"
	CategoryEdit   ToolCategory = "edit"
	CategoryRead   ToolCategory = "read"
	CategorySearch ToolCategory = "search"
	CategoryTask   ToolCategory = "task"
)

func (ToolCategory) JSONSchemaEnum() []string {
	return []string{string(CategoryShell), string(CategoryEdit), string(CategoryRead), string(CategorySearch), string(CategoryTask)}
}

type presentation struct {
	title    string
	category ToolCategory
	shape    extension.ResultShape
}

var presentations = map[Name]presentation{
	ApplyPatch:        {title: "Apply a patch", category: CategoryEdit, shape: extension.ResultShapePatch},
	AskUser:           {title: "Ask the user", category: CategoryTask},
	CreateGoal:        {title: "Create a goal", category: CategoryTask},
	DelegateTask:      {title: "Delegate a task", category: CategoryTask},
	Edit:              {title: "Edit a file", category: CategoryEdit},
	EnterPlanMode:     {title: "Enter plan mode", category: CategoryTask},
	ExitPlanMode:      {title: "Exit plan mode", category: CategoryTask},
	GetGoal:           {title: "Check goal progress", category: CategoryTask},
	Glob:              {title: "Find files", category: CategorySearch, shape: extension.ResultShapeSearch},
	Grep:              {title: "Search file contents", category: CategorySearch, shape: extension.ResultShapeSearch},
	ListSkills:        {title: "List available skills", category: CategoryTask},
	LoadSkill:         {title: "Load a skill", category: CategoryTask},
	ProposeSkill:      {title: "Propose a skill", category: CategoryTask},
	Read:              {title: "Read a file", category: CategoryRead},
	ReadShellOutput:   {title: "Read command output", category: CategoryShell, shape: extension.ResultShapeCommand},
	ReadSkillResource: {title: "Read a skill resource", category: CategoryRead},
	ReadToolResult:    {title: "Read a tool result", category: CategoryRead},
	ReleaseShell:      {title: "Discard saved command output", category: CategoryShell},
	ReportGoalOutcome: {title: "Report the goal outcome", category: CategoryTask},
	RunScript:         {title: "Run a script", category: CategoryTask},
	SearchTools:       {title: "Find and load tools", category: CategorySearch},
	SetPlan:           {title: "Update the plan", category: CategoryTask},
	Shell:             {title: "Run a command", category: CategoryShell, shape: extension.ResultShapeCommand},
	StopShell:         {title: "Stop a command", category: CategoryShell},
}

func (n Name) Title() string { return presentations[n].title }

func (n Name) Category() ToolCategory { return presentations[n].category }

func (n Name) ResultShape() extension.ResultShape { return presentations[n].shape }
