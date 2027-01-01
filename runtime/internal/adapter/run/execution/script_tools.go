package execution

import (
	"context"
	"crypto/sha256"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	scoperun "github.com/Tangerg/scope/agent/run"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// scriptTools binds one run_script call to the read-only Tools it declared. A
// script call is admitted and executed exactly as a direct call of that Tool,
// except that it cannot pause for input. A call that would ask for approval
// runs only when the user approved the script and no hook asks for this call.
type scriptTools struct {
	callID   runs.InvocationID
	memberID scoperun.ProcessID
	targets  []*observedInteractionTool
	approved bool
}

// Bind the sorted declaration once. Approval, discovery and execution must
// all refer to the same read-only Tools.
func (o *observedInteractionTool) scriptTargets(names []string) ([]*observedInteractionTool, error) {
	targets := make([]*observedInteractionTool, len(names))
	for i, name := range names {
		target := o.scriptCatalog[name]
		if target == nil || target == o || target.contract.Effect() != toolcontract.EffectSafe {
			return nil, fmt.Errorf("%w: %q is not a read-only tool a script can call", tool.ErrInvalidArguments, name)
		}
		targets[i] = target
	}
	return targets, nil
}

func (s scriptTools) Descriptions() []codemode.Tool {
	tools := make([]codemode.Tool, 0, len(s.targets))
	for _, target := range s.targets {
		definition := target.Definition()
		tools = append(tools, codemode.Tool{
			Name: definition.Name, Description: definition.Description,
			InputSchema: jsontext.Value(definition.InputSchema.JSON()), OutputSchema: jsontext.Value(definition.OutputSchema.JSON()),
		})
	}
	return tools
}

func (s scriptTools) Call(ctx context.Context, index int, call codemode.Call) (toolset.ScriptToolCall, error) {
	position, found := slices.BinarySearchFunc(s.targets, call.Tool, func(target *observedInteractionTool, name string) int {
		return strings.Compare(target.contract.Name(), name)
	})
	if !found {
		return toolset.ScriptToolCall{Settlement: codemode.Settlement{Status: builtin.ScriptCallRejected,
			Message: fmt.Sprintf("%q is not a read-only tool this script declared", call.Tool)}}, nil
	}
	target := s.targets[position]
	var settled toolset.ScriptToolCall
	arguments, err := tool.ParseArguments(call.Arguments)
	if err != nil {
		settled.Settlement = codemode.Settlement{Status: builtin.ScriptCallFailed, Message: "invalid arguments: " + run.Diagnostic(err)}
		return settled, nil
	}
	id, err := scriptCallID(s.callID, index)
	if err != nil {
		return toolset.ScriptToolCall{}, err
	}
	ctx = operation.Adopt(ctx, id.String(), extension.Model, callerID("member", s.memberID.String()))
	admitted, err := target.admit(ctx, id.String(), arguments, toolcontract.Admission{})
	if err != nil {
		admitted.call = preparedCall{arguments: arguments, failure: neverRan(ctx, err)}
	}
	arguments = admitted.call.arguments
	settled.Arguments = &arguments
	if admitted.call.failure != nil {
		settled.Settlement, _, _ = scriptFailure(admitted.call.failure)
		return settled, nil
	}
	if admitted.prompt != nil && (admitted.forced || !s.approved) {
		message := fmt.Sprintf("%s needs the user's approval, which this script did not receive; call it directly instead", call.Tool)
		if admitted.forced {
			message = fmt.Sprintf("a hook asks the user to approve this %s call; call it directly instead", call.Tool)
		}
		settled.Settlement = codemode.Settlement{Status: builtin.ScriptCallRejected, Message: message}
		return settled, nil
	}
	result, err := target.run(ctx, admitted.call.invocation)
	if err == nil && result.InputRequest != nil {
		settled.Settlement = codemode.Settlement{Status: builtin.ScriptCallRejected,
			Message: fmt.Sprintf("%s asks for input, which a script cannot give", call.Tool)}
		return settled, nil
	}
	var failureKind toolcontract.FailureKind
	if err != nil {
		settled.Settlement, result.Output, failureKind = scriptFailure(err)
	} else {
		settled.Settlement = scriptSuccess(result.Output)
	}
	if failureKind != toolcontract.FailureKindRejected {
		target.runAfterToolUseHook(ctx, id, arguments, result.Output, failureKind)
	}
	return settled, nil
}

// A script calls only Tools without effects, so every failure is definite.
func scriptFailure(err error) (codemode.Settlement, toolcontract.Output, toolcontract.FailureKind) {
	failure, _ := toolcontract.ClassifyFailure(err)
	output, status := failure.Output(), builtin.ScriptCallFailed
	if failure.Kind() == toolcontract.FailureKindRejected {
		status = builtin.ScriptCallRejected
	}
	message, _ := output.Text()
	return codemode.Settlement{Status: status, Message: message}, output, failure.Kind()
}

func scriptSuccess(output toolcontract.Output) codemode.Settlement {
	if len(output.Details) > 0 {
		return codemode.Settlement{Status: builtin.ScriptCallSucceeded, Value: jsontext.Value(output.Details)}
	}
	var value jsontext.Value
	var err error
	if text, ok := output.Text(); ok {
		value, err = json.Marshal(text)
	} else {
		value, err = json.Marshal(output.Content)
	}
	if err != nil {
		return codemode.Settlement{Status: builtin.ScriptCallFailed, Message: "the call ended, but a script cannot read its result: " + run.Diagnostic(err)}
	}
	return codemode.Settlement{Status: builtin.ScriptCallSucceeded, Value: value}
}

func scriptCallID(caller runs.InvocationID, index int) (runs.InvocationID, error) {
	digest := sha256.Sum256([]byte(caller.String()))
	return parsedInvocationID(scriptCallNamespace, digest[:], uint64(index))
}
