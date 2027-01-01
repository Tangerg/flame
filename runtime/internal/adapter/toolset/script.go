package toolset

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	frame "github.com/Tangerg/frame/sdk/go"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var scriptDescription = fmt.Sprintf(`Run a JavaScript program that calls read-only tools and returns only the result you need.

Use it to page through, filter, join or count many tool results without reading each one yourself; call the tool directly for a single lookup. List every tool the script calls in tools. If any of them needs the user's approval, the user approves the script once, seeing its source and tools, before it runs.

The script is the body of an async function: use await and return. `+"`tools`"+` maps each listed tool's name to an async function taking its arguments object, for example `+"`await tools.read({ path: \"go.mod\" })`"+` or `+"`await tools[\"name-with-dash\"]({})`"+`. A call resolves to the tool's structured result, or to its text when it has none, and rejects with an Error whose status is "failed" or "rejected". A number that a JavaScript number cannot hold exactly arrives as its decimal string. `+"`describeTool(name)`"+` returns a listed tool's `+"`description`, `inputSchema`"+` and, if it declares one, `+"`outputSchema`"+`. `+"`console.log`"+` lines and the returned value form the output.

Each call passes the same hooks, approval rules and argument checks as a direct call. There is no filesystem, network, environment, timer or module access. A script ends after %s, %d tool calls, %d MiB of memory, %d MiB of received tool results or %d KiB of output, and at most %d calls run at once.`,
	codemode.Deadline, codemode.Calls, codemode.MemoryBytes>>20, codemode.ResultBytes>>20, codemode.OutputBytes>>10, codemode.ConcurrentCalls)

// ScriptTools is the read-only Tools one run_script call declared. Each Call
// passes the Run's admission for that Tool before executing it.
type ScriptTools interface {
	Descriptions() []codemode.Tool
	Call(ctx context.Context, index int, call codemode.Call) (ScriptToolCall, error)
}

// Arguments is nil until Runtime admits the effective call.
type ScriptToolCall struct {
	Arguments  *tool.Arguments
	Settlement codemode.Settlement
}

type scriptToolsKey struct{}

func WithScriptTools(ctx context.Context, tools ScriptTools) context.Context {
	return context.WithValue(ctx, scriptToolsKey{}, tools)
}

type readAuthorityWithheldKey struct{}

// The model sees only what a script returns, so a read inside a script must not
// satisfy the read-before-write guard.
func readAuthorityWithheld(ctx context.Context) bool {
	withheld, _ := ctx.Value(readAuthorityWithheldKey{}).(bool)
	return withheld
}

// ScriptTool is run_script under the engine that runs its scripts. It is empty
// while there is none.
type ScriptTool struct {
	Tool   toolcontract.Tool
	Engine plugin.ContributionSource
}

// ScriptResolver finds the engine that a person chose, or the captured one.
type ScriptResolver func(context.Context, extension.ContributionSource) (ScriptTool, error)

type ScriptRunner func(context.Context, codemode.Request, func(context.Context, codemode.ToolRequest) (codemode.Settlement, error)) (codemode.Outcome, error)

func NewScriptTool(run ScriptRunner) (toolcontract.Tool, error) {
	return toolcontract.NewFunc(toolcontract.FuncConfig{
		Name: string(builtin.RunScript), Description: scriptDescription, Effect: toolcontract.EffectSafe,
	}, func(ctx context.Context, input builtin.ScriptArguments) (toolcontract.Output, error) {
		return runScript(ctx, run, input)
	})
}

var errScriptDeadline = errors.New("toolset: script deadline exceeded")

func runScript(ctx context.Context, run ScriptRunner, input builtin.ScriptArguments) (toolcontract.Output, error) {
	tools, ok := ctx.Value(scriptToolsKey{}).(ScriptTools)
	if !ok {
		return toolcontract.Output{}, errors.New("toolset: run_script has no run tool catalog")
	}
	calling, cancel := context.WithTimeoutCause(ctx, codemode.Deadline, errScriptDeadline)
	defer cancel()
	host := &scriptHost{tools: tools, calls: make(map[int]*scriptCall)}
	outcome, runErr := run(calling, codemode.Request{Script: input.Script, Tools: tools.Descriptions()}, host.call)
	cause := frame.ContextError(calling)
	switch {
	case errors.Is(cause, errScriptDeadline):
		outcome = codemode.Outcome{Status: builtin.ScriptTimedOut}
	case cause != nil:
		outcome = codemode.Outcome{Status: builtin.ScriptCanceled}
	case runErr != nil:
		outcome = codemode.Outcome{Status: builtin.ScriptFailed, Error: runErr.Error()}
	}
	result, err := host.result(outcome)
	if err != nil {
		return toolcontract.Output{}, fmt.Errorf("toolset: verify script record: %w", err)
	}
	details, err := json.Marshal(result)
	if err != nil {
		return toolcontract.Output{}, fmt.Errorf("toolset: encode script result: %w", err)
	}
	output := toolcontract.Output{Content: toolcontract.NewTextOutput(scriptReport(result)).Content, Details: details}
	if outcome.Status == builtin.ScriptCompleted {
		return output, nil
	}
	// Revocation joins the granted reads before returning. The script has a
	// definite ending even if an individual read had no acknowledged result.
	failure, err := toolcontract.NewFailure(toolcontract.FailureConfig{
		Kind: toolcontract.FailureKindFailed, Output: output,
		Cause: errors.Join(fmt.Errorf("toolset: script %s", outcome.Status), cause, runErr),
	})
	if err != nil {
		return toolcontract.Output{}, err
	}
	return toolcontract.Output{}, failure
}

type scriptCall struct {
	request codemode.Call
	settled *ScriptToolCall
}

// The engine observes what reached JavaScript. Only the Run can confirm a Tool
// call and name its effective arguments and results.
type scriptHost struct {
	tools  ScriptTools
	mu     sync.Mutex
	calls  map[int]*scriptCall
	active int
}

func (h *scriptHost) call(ctx context.Context, input codemode.ToolRequest) (codemode.Settlement, error) {
	h.mu.Lock()
	if input.Index < 0 || input.Index >= codemode.Calls || h.calls[input.Index] != nil || h.active >= codemode.ConcurrentCalls {
		h.mu.Unlock()
		return codemode.Settlement{}, errors.New("script: tool request exceeds the granted call budget")
	}
	call := &scriptCall{request: input.Call}
	h.calls[input.Index] = call
	h.active++
	h.mu.Unlock()

	settled, err := h.tools.Call(context.WithValue(ctx, readAuthorityWithheldKey{}, true), input.Index, input.Call)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.active--
	if err != nil {
		return codemode.Settlement{}, err
	}
	if err := frame.ContextError(ctx); err != nil {
		return codemode.Settlement{}, err
	}
	if size := len(settled.Settlement.Value); size > codemode.ResultBytes {
		settled.Settlement.OmittedBytes = size
		settled.Settlement.Value = nil
	}
	call.settled = &settled
	return settled.Settlement, nil
}

func (h *scriptHost) result(outcome codemode.Outcome) (builtin.ScriptResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(outcome.Calls) > codemode.Calls+1 || len(outcome.Output) > codemode.OutputBytes {
		return builtin.ScriptResult{}, errors.New("script: engine exceeded the output budget")
	}
	result := builtin.ScriptResult{Status: outcome.Status, Error: outcome.Error, Output: outcome.Output}
	size := len(outcome.Calls)
	for index := range h.calls {
		size = max(size, index+1)
	}
	result.Calls = make([]builtin.ScriptCall, 0, size)
	received := 0
	for index := range size {
		var observed codemode.Observation
		if index < len(outcome.Calls) {
			observed = outcome.Calls[index]
		}
		request := observed.Pending
		attempt := h.calls[index]
		switch {
		case request != (codemode.Call{}):
			if observed.Received || attempt != nil && request != attempt.request {
				return builtin.ScriptResult{}, errors.New("script: engine reported a conflicting pending request")
			}
		case index < len(outcome.Calls) && (attempt == nil || attempt.settled == nil):
			return builtin.ScriptResult{}, errors.New("script: engine reported an unconfirmed reply")
		case attempt == nil:
			continue
		default:
			request = attempt.request
		}
		call := builtin.ScriptCall{Tool: request.Tool}
		var effective *tool.Arguments
		switch {
		case attempt == nil:
			call.Status = builtin.ScriptCallNotDispatched
		case attempt.settled == nil:
			call.Status = builtin.ScriptCallUnconfirmed
		default:
			effective = attempt.settled.Arguments
			settlement := attempt.settled.Settlement
			call.Status, call.Error = settlement.Status, settlement.Message
			if settlement.Status == builtin.ScriptCallSucceeded {
				if observed.Received {
					call.Result = settlement.Value
					received += len(call.Result)
				} else {
					call.OmittedBytes = len(settlement.Value) + settlement.OmittedBytes
				}
			}
		}
		if effective != nil {
			call.Arguments = effective.Fields()
		} else if args, err := tool.ParseArguments(request.Arguments); err == nil {
			call.Arguments = args.Fields()
		}
		if observed.Received && call.Result == nil {
			return builtin.ScriptResult{}, errors.New("script: engine reported an unconfirmed result")
		}
		result.Calls = append(result.Calls, call)
	}
	if received > codemode.ResultBytes {
		return builtin.ScriptResult{}, errors.New("script: engine exceeded the received result budget")
	}
	return result, nil
}

func scriptReport(result builtin.ScriptResult) string {
	var failure string
	switch result.Status {
	case builtin.ScriptCompleted:
	case builtin.ScriptFailed:
		failure = fmt.Sprintf("The script failed: %s", result.Error)
	case builtin.ScriptTimedOut:
		failure = fmt.Sprintf("The script exceeded its %s deadline and was stopped.", codemode.Deadline)
	case builtin.ScriptCallLimitExceeded:
		failure = fmt.Sprintf("The script requested more than %d tool calls and was stopped.", codemode.Calls)
	case builtin.ScriptOutputLimitExceeded:
		failure = fmt.Sprintf("The script produced more than %d bytes of output and was stopped.", codemode.OutputBytes)
	case builtin.ScriptResultLimitExceeded:
		failure = fmt.Sprintf("The script received more than %d bytes of tool results and was stopped.", codemode.ResultBytes)
	case builtin.ScriptCanceled:
		failure = "The script was canceled."
	}
	text := result.Output
	switch {
	case failure != "" && text != "":
		text = failure + "\nOutput before it ended:\n" + text
	case failure != "":
		text = failure
	case text == "":
		text = "The script returned no output."
	}
	if counts := scriptCallCounts(result.Calls); counts != "" {
		text += "\n\nTool calls: " + counts + "."
	}
	return text
}

func scriptCallCounts(calls []builtin.ScriptCall) string {
	counts := make(map[builtin.ScriptCallStatus]int)
	for _, call := range calls {
		counts[call.Status]++
	}
	var parts []string
	for _, status := range builtin.ScriptCallStatus("").JSONSchemaEnum() {
		if count := counts[builtin.ScriptCallStatus(status)]; count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count, scriptCallStatusText(builtin.ScriptCallStatus(status))))
		}
	}
	return strings.Join(parts, ", ")
}

func scriptCallStatusText(status builtin.ScriptCallStatus) string {
	if status == builtin.ScriptCallNotDispatched {
		return "not dispatched"
	}
	return string(status)
}
