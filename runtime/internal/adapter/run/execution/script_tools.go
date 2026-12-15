package execution

import (
	"context"
	"crypto/sha256"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/toolset"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"

	toolcontract "github.com/Tangerg/scope/core/tool"
)

// scriptTools binds one run_script call to the read-only Tools it declared. A
// script call is admitted and executed exactly as a direct call of that Tool,
// except that it cannot pause for input. A call that would ask for approval
// runs only when the user approved the script and no hook asks for this call.
type scriptTools struct {
	callID   runs.InvocationID
	member   runs.ExecutorMember
	byName   map[string]*observedInteractionTool
	approved bool
}

func (o *observedInteractionTool) scriptTools(callID runs.InvocationID, member runs.ExecutorMember, arguments tool.Arguments, approved bool) (scriptTools, error) {
	names, err := toolset.ScriptToolNames(arguments)
	if err != nil {
		return scriptTools{}, err
	}
	readOnly := o.readOnlyScriptTools()
	byName := make(map[string]*observedInteractionTool, len(names))
	for _, name := range names {
		if target, found := readOnly[name]; found {
			byName[name] = target
		}
	}
	return scriptTools{callID: callID, member: member, byName: byName, approved: approved}, nil
}

func (o *observedInteractionTool) readOnlyScriptTools() map[string]*observedInteractionTool {
	readOnly := make(map[string]*observedInteractionTool)
	for ref, candidate := range o.scriptCatalog {
		definition := candidate.Definition()
		if ref != o.ref && definition.Effect == toolcontract.EffectSafe {
			readOnly[definition.Name] = candidate
		}
	}
	return readOnly
}

func (o *observedInteractionTool) scriptRequiresApproval(ctx context.Context, arguments tool.Arguments) (bool, error) {
	names, err := toolset.ScriptToolNames(arguments)
	if err != nil {
		return false, err
	}
	readOnly := o.readOnlyScriptTools()
	var required bool
	for _, name := range names {
		target, found := readOnly[name]
		if !found {
			return false, fmt.Errorf("%w: %q is not a read-only tool a script can call", tool.ErrInvalidArguments, name)
		}
		class := o.interpreter.SafetyClass(target.ref)
		asks, err := o.authorizer.AsksForTool(ctx, ToolApprovalScope{
			SessionID: o.start.SessionID, WorkspaceCWD: o.start.WorkspaceCWD,
			Tool: target.ref, SourceFingerprint: target.sourceFingerprint, SafetyClass: class,
		})
		if err != nil {
			return false, err
		}
		required = required || asks
	}
	return required, nil
}

func (s scriptTools) Descriptions() []codemode.Tool {
	tools := make([]codemode.Tool, 0, len(s.byName))
	for _, name := range slices.Sorted(maps.Keys(s.byName)) {
		target := s.byName[name]
		definition := target.Definition()
		tools = append(tools, codemode.Tool{
			Name: definition.Name, Description: definition.Description,
			InputSchema: jsontext.Value(definition.InputSchema.JSON()), OutputSchema: jsontext.Value(definition.OutputSchema.JSON()),
			Source: target.ref.String(),
		})
	}
	return tools
}

func (s scriptTools) Call(ctx context.Context, index int, call codemode.Call) (toolset.ScriptToolCall, error) {
	target, found := s.byName[call.Tool]
	if !found {
		return toolset.ScriptToolCall{Settlement: codemode.Settlement{Status: builtincontract.ScriptCallRejected,
			Message: fmt.Sprintf("%q is not a read-only tool this script declared", call.Tool)}}, nil
	}
	var settled toolset.ScriptToolCall
	arguments, err := tool.ParseArguments(call.Arguments)
	if err != nil {
		settled.Settlement = codemode.Settlement{Status: builtincontract.ScriptCallFailed, Message: "invalid arguments: " + run.Diagnostic(err)}
		return settled, nil
	}
	id, err := scriptCallID(s.callID, index)
	if err != nil {
		return toolset.ScriptToolCall{}, err
	}
	ctx = operation.Adopt(ctx, id.String(), extension.Model, s.member.MemberID)
	admitted, err := target.admit(ctx, id.String(), arguments, toolcontract.Admission{})
	if err != nil {
		return toolset.ScriptToolCall{}, err
	}
	arguments = admitted.call.arguments
	settled.Arguments = &arguments
	if admitted.call.failure != nil {
		settled.Settlement, _ = scriptFailure(admitted.call.failure)
		return settled, nil
	}
	if admitted.prompt != nil && (admitted.forced || !s.approved) {
		message := fmt.Sprintf("%s needs the user's approval, which this script did not receive; call it directly instead", call.Tool)
		if admitted.forced {
			message = fmt.Sprintf("a hook asks the user to approve this %s call; call it directly instead", call.Tool)
		}
		settled.Settlement = codemode.Settlement{Status: builtincontract.ScriptCallRejected, Message: message}
		return settled, nil
	}
	result, callErr := target.binding.Call(ctx, admitted.call.invocation)
	if callErr == nil && result.InputRequest != nil {
		settled.Settlement = codemode.Settlement{Status: builtincontract.ScriptCallRejected,
			Message: fmt.Sprintf("%s asks for input, which a script cannot give", call.Tool)}
		return settled, nil
	}
	var failureKind toolcontract.FailureKind
	if callErr != nil {
		settled.Settlement, result.Output = scriptFailure(callErr)
		if settled.Settlement.Status == builtincontract.ScriptCallRejected {
			return settled, nil
		}
		failureKind = toolcontract.FailureKindFailed
	} else {
		settled.Settlement, err = scriptSuccess(result.Output)
		if err != nil {
			return settled, err
		}
	}
	target.runAfterToolUseHook(ctx, id.String(), call.Tool, arguments, result.Output, failureKind)
	return settled, nil
}

func scriptFailure(callErr error) (codemode.Settlement, toolcontract.Output) {
	failure, known := toolcontract.ClassifyFailure(callErr)
	if !known {
		return codemode.Settlement{Status: builtincontract.ScriptCallFailed, Message: run.Diagnostic(callErr)}, toolcontract.Output{}
	}
	status := builtincontract.ScriptCallFailed
	if failure.Kind() == toolcontract.FailureKindRejected {
		status = builtincontract.ScriptCallRejected
	}
	output := failure.Output()
	message, _ := output.Text()
	return codemode.Settlement{Status: status, Message: message}, output
}

func scriptSuccess(output toolcontract.Output) (codemode.Settlement, error) {
	var value jsontext.Value
	var err error
	switch text, textual := output.Text(); {
	case len(output.Details) > 0:
		value = jsontext.Value(output.Details)
	case textual:
		value, err = json.Marshal(text)
	default:
		value, err = json.Marshal(output.Content)
	}
	if err != nil {
		return codemode.Settlement{}, fmt.Errorf("execution: encode script call result: %w", err)
	}
	return codemode.Settlement{Status: builtincontract.ScriptCallSucceeded, Value: value}, nil
}

func scriptCallID(caller runs.InvocationID, index int) (runs.InvocationID, error) {
	digest := sha256.Sum256([]byte(caller.String()))
	return parsedInvocationID(scriptCallNamespace, digest[:], uint64(index))
}
