package toolset

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	builtincontract "github.com/Tangerg/flame/packages/go-sdk/builtin"
	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/codemode"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/frame/sdk/go"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

var scriptDescription = fmt.Sprintf(`Run a JavaScript program that calls this Run's read-only tools, then return only what you need. Use it to page through, filter, join or count tool results without reading every intermediate result yourself; call a tool directly for a single lookup.

List in `+"`tools`"+` the exact names of the read-only tools the script calls; it can call only those. When any of them would need the user's approval, the user approves the script once, seeing its source and tools, before it runs.

The script is the body of an async function: use await and return. `+"`tools`"+` maps each listed tool's name to an async function taking its arguments object, for example `+"`await tools.read({ path: \"go.mod\" })`"+` or `+"`await tools[\"name-with-dash\"]({})`"+`. A call resolves to the tool's structured result, or to its text when it has none, and rejects with an Error whose status is "failed" or "rejected". A number that a JavaScript number cannot hold exactly arrives as its decimal string. `+"`describeTool(name)`"+` returns a listed tool's description, input schema and source. `+"`console.log`"+` lines and the returned value form the output.

Each call passes the same hooks, approval rules and argument checks as a direct call. There is no filesystem, network, environment, timer or module access. A script ends after %s, %d tool calls, %d MiB of memory, %d MiB of received tool results or %d KiB of output, and at most %d calls run at once.`,
	codemode.Deadline, codemode.Calls, codemode.MemoryBytes>>20, codemode.ResultBytes>>20, codemode.OutputBytes>>10, codemode.ConcurrentCalls)

// ScriptToolNames returns the distinct Tools a run_script call declares, sorted
// so that one set has one approval subject.
func ScriptToolNames(arguments tool.Arguments) ([]string, error) {
	var input builtincontract.ScriptArguments
	if err := json.Unmarshal([]byte(arguments.Canonical()), &input); err != nil {
		return nil, fmt.Errorf("%w: run_script tools: %w", tool.ErrInvalidArguments, err)
	}
	if len(input.Tools) == 0 || slices.Contains(input.Tools, "") {
		return nil, fmt.Errorf("%w: run_script requires the names of the tools it calls", tool.ErrInvalidArguments)
	}
	return slices.Compact(slices.Sorted(slices.Values(input.Tools))), nil
}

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

type ScriptTool struct {
	Tool       toolcontract.Tool
	Source     extension.ContributionSource
	Activation plugin.Activation
}

type ScriptResolver func(context.Context, extension.ContributionSource, []plugin.Activation) (ScriptTool, error)

type ScriptRunner func(context.Context, codemode.Request, func(context.Context, codemode.ToolRequest) (codemode.Settlement, error)) (codemode.Outcome, error)

func NewScriptTool(run ScriptRunner) (toolcontract.Tool, error) {
	return toolcontract.NewFunc(toolcontract.FuncConfig{
		Name: string(builtincontract.RunScript), Description: scriptDescription, Effect: toolcontract.EffectSafe,
	}, func(ctx context.Context, input builtincontract.ScriptArguments) (toolcontract.Output, error) {
		return runScript(ctx, run, input)
	})
}

var errScriptDeadline = errors.New("toolset: script deadline exceeded")

func runScript(ctx context.Context, run ScriptRunner, input builtincontract.ScriptArguments) (toolcontract.Output, error) {
	tools, ok := ctx.Value(scriptToolsKey{}).(ScriptTools)
	if !ok {
		return toolcontract.Output{}, errors.New("toolset: run_script has no Run Tool catalog")
	}
	calling, cancel := context.WithTimeoutCause(ctx, codemode.Deadline, errScriptDeadline)
	defer cancel()
	descriptions := tools.Descriptions()
	sources := make(map[string]string, len(descriptions))
	for _, description := range descriptions {
		sources[description.Name] = description.Source
	}
	host := &scriptHost{tools: tools, sources: sources, calls: make(map[int]*scriptCall)}
	outcome, runErr := run(calling, codemode.Request{Script: input.Script, Tools: descriptions}, host.call)
	cause := frame.ContextError(calling)
	switch {
	case errors.Is(cause, errScriptDeadline):
		outcome = codemode.Outcome{Status: builtincontract.ScriptTimedOut}
	case cause != nil:
		outcome = codemode.Outcome{Status: builtincontract.ScriptCanceled}
	case runErr != nil:
		outcome = codemode.Outcome{Status: builtincontract.ScriptFailed, Error: runErr.Error()}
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
	if outcome.Status == builtincontract.ScriptCompleted {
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
// call and name its effective arguments, source and results.
type scriptHost struct {
	tools   ScriptTools
	sources map[string]string
	mu      sync.Mutex
	calls   map[int]*scriptCall
	active  int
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

func (h *scriptHost) result(outcome codemode.Outcome) (builtincontract.ScriptResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(outcome.Calls) > codemode.Calls+1 || len(outcome.Output) > codemode.OutputBytes {
		return builtincontract.ScriptResult{}, errors.New("script: engine exceeded the output budget")
	}
	result := builtincontract.ScriptResult{Status: outcome.Status, Error: outcome.Error, Output: outcome.Output}
	size := len(outcome.Calls)
	for index := range h.calls {
		size = max(size, index+1)
	}
	received := 0
	for index := range size {
		var observed codemode.Observation
		if index < len(outcome.Calls) {
			observed = outcome.Calls[index]
		}
		request := observed.Call
		attempt := h.calls[index]
		if attempt != nil {
			if index < len(outcome.Calls) && request != attempt.request {
				return builtincontract.ScriptResult{}, errors.New("script: engine reported a different tool request")
			}
			request = attempt.request
		}
		if request.Tool == "" {
			continue
		}
		call := builtincontract.ScriptCall{Tool: request.Tool, Status: builtincontract.ScriptCallNotDispatched}
		if requested, err := tool.ParseArguments(request.Arguments); err == nil {
			call.Arguments = requested.Map()
		}
		if attempt != nil {
			call.Status = builtincontract.ScriptCallUnconfirmed
			call.Source = h.sources[request.Tool]
			if settled := attempt.settled; settled != nil {
				call.Status = settled.Settlement.Status
				call.Error = settled.Settlement.Message
				if settled.Arguments != nil {
					call.Arguments = settled.Arguments.Map()
				}
				if call.Status == builtincontract.ScriptCallSucceeded {
					value := settled.Settlement.Value
					if observed.Received {
						call.Result = value
						received += len(value)
					} else {
						call.OmittedBytes = len(value) + settled.Settlement.OmittedBytes
					}
				}
			}
		}
		if observed.Received && call.Result == nil {
			return builtincontract.ScriptResult{}, errors.New("script: engine reported an unconfirmed result")
		}
		result.Calls = append(result.Calls, call)
	}
	if received > codemode.ResultBytes {
		return builtincontract.ScriptResult{}, errors.New("script: engine exceeded the received result budget")
	}
	return result, nil
}

func scriptReport(result builtincontract.ScriptResult) string {
	var report strings.Builder
	switch result.Status {
	case builtincontract.ScriptCompleted:
	case builtincontract.ScriptFailed:
		fmt.Fprintf(&report, "The script failed: %s\n", result.Error)
	case builtincontract.ScriptTimedOut:
		fmt.Fprintf(&report, "The script exceeded its %s deadline and was stopped.\n", codemode.Deadline)
	case builtincontract.ScriptCallLimitExceeded:
		fmt.Fprintf(&report, "The script requested more than %d tool calls and was stopped.\n", codemode.Calls)
	case builtincontract.ScriptOutputLimitExceeded:
		fmt.Fprintf(&report, "The script produced more than %d bytes of output and was stopped.\n", codemode.OutputBytes)
	case builtincontract.ScriptResultLimitExceeded:
		fmt.Fprintf(&report, "The script received more than %d bytes of tool results and was stopped.\n", codemode.ResultBytes)
	case builtincontract.ScriptCanceled:
		report.WriteString("The script was canceled.\n")
	}
	switch {
	case result.Output != "" && report.Len() > 0:
		fmt.Fprintf(&report, "Output before it ended:\n%s\n", result.Output)
	case result.Output != "":
		report.WriteString(result.Output + "\n")
	case report.Len() == 0:
		report.WriteString("The script returned no output.\n")
	}
	if counts := scriptCallCounts(result.Calls); counts != "" {
		fmt.Fprintf(&report, "\nTool calls: %s.", counts)
	}
	return strings.TrimRight(report.String(), "\n")
}

func scriptCallCounts(calls []builtincontract.ScriptCall) string {
	counts := make(map[builtincontract.ScriptCallStatus]int)
	for _, call := range calls {
		counts[call.Status]++
	}
	var parts []string
	for _, status := range builtincontract.ScriptCallStatus("").Values() {
		if count := counts[builtincontract.ScriptCallStatus(status)]; count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count, scriptCallStatusText(builtincontract.ScriptCallStatus(status))))
		}
	}
	return strings.Join(parts, ", ")
}

func scriptCallStatusText(status builtincontract.ScriptCallStatus) string {
	if status == builtincontract.ScriptCallNotDispatched {
		return "not dispatched"
	}
	return string(status)
}
