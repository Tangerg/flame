package execution

import (
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"

	"github.com/samber/lo"
)

const delegateToolName = string(builtincontract.DelegateTask)

// delegateTool starts a child Run instead of executing in this one.
var delegateTool = tool.Identity{Ref: lo.Must(tool.BuiltIn(builtincontract.DelegateTask))}

const delegateDescription = "Hand a self-contained task to a sub-agent that works in a fresh context and returns its final report.\n\n" +
	"Use it for focused work that can be done separately, such as researching a question across many files or making an independent change, so your own context stays small. " +
	"The sub-agent has the same workspace tools but cannot see this conversation: put every fact, path and requirement it needs in instructions, and say what it should report back."

// Scope's generated schema is the sole admission contract; limits must not be
// redefined by a second validator.
type delegateInput struct {
	Summary      string `json:"summary" jsonschema:"minLength=1,maxLength=80,pattern=^[^[:space:]](.*[^[:space:]])?$" jsonschema_description:"A 3-5 word label for the task, shown to the user in their language, such as Audit API error handling."`
	Instructions string `json:"instructions" jsonschema:"minLength=1" jsonschema_description:"Complete instructions for the sub-agent, with every fact it needs and what to report back. It cannot see this conversation."`
}

// delegateOutput enters the caller's context, so the child's reasoning, usage
// and provider metadata stay with its own Run.
type delegateOutput struct {
	Reply string `json:"reply"`
}
