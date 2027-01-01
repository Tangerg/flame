package main

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	"modernc.org/quickjs"
)

// The prelude captures the host functions and removes their global names, so a
// script reaches the host only through the frozen objects defined here.
const prelude = `(() => {
  const call = __flame_call, describe = __flame_describe, print = __flame_print;
  const names = JSON.parse(__flame_tools());
  for (const name of ["__flame_call", "__flame_describe", "__flame_print", "__flame_tools"]) delete globalThis[name];
  const format = (value) => {
    if (typeof value === "string") return value;
    if (value === undefined) return "undefined";
    try {
      const text = JSON.stringify(value);
      return text === undefined ? String(value) : text;
    } catch {
      return String(value);
    }
  };
  const rejection = (raw) => {
    const failure = JSON.parse(raw);
    const error = new Error(failure.message);
    error.status = failure.status;
    return error;
  };
  const tools = Object.create(null);
  for (const name of names) {
    tools[name] = (args = {}) => call(name, JSON.stringify(args)).then(JSON.parse, (raw) => { throw rejection(raw); });
  }
  const log = (...values) => print(values.map(format).join(" "));
  Object.defineProperties(globalThis, {
    tools: { value: Object.freeze(tools) },
    describeTool: { value: (name) => { const raw = describe(String(name)); return raw === "" ? undefined : JSON.parse(raw); } },
    console: { value: Object.freeze({ log, info: log, warn: log, error: log, debug: log }) },
  });
  return log;
})()`

type completion struct {
	index      int
	settlement codemode.Settlement
	err        error
}

// A machine is confined to the goroutine that runs it; only host calls run
// elsewhere and report back through completions.
type machine struct {
	ctx   context.Context
	host  *scriptHost
	tools string
	vm    *quickjs.VM
	log   quickjs.Value

	records     []codemode.Observation
	promises    map[int]*quickjs.PromiseCapability
	queue       []int
	running     int
	completions chan completion
	calls       sync.WaitGroup
	unwatch     func() bool

	received int
	output   strings.Builder
	status   builtin.ScriptStatus
	failure  string
}

func start(ctx context.Context, host *scriptHost) (_ *machine, err error) {
	names, err := json.Marshal(host.names)
	if err != nil {
		return nil, fmt.Errorf("script: encode tool names: %w", err)
	}
	vm, err := quickjs.NewVM()
	if err != nil {
		return nil, fmt.Errorf("script: start engine: %w", err)
	}
	vm.SetMemoryLimit(codemode.MemoryBytes)
	m := &machine{
		ctx: ctx, host: host, tools: string(names), vm: vm,
		promises:    make(map[int]*quickjs.PromiseCapability),
		completions: make(chan completion, codemode.Calls),
	}
	m.unwatch = context.AfterFunc(ctx, vm.Interrupt)
	defer func() {
		if err != nil {
			m.close()
		}
	}()
	for name, function := range map[string]any{
		"__flame_call": m.call, "__flame_describe": m.describe,
		"__flame_print": m.print, "__flame_tools": m.toolNames,
	} {
		if err := vm.RegisterFunc(name, function, false); err != nil {
			return nil, fmt.Errorf("script: register %s: %w", name, err)
		}
	}
	m.log, err = vm.EvalValue(prelude, quickjs.EvalGlobal)
	if err != nil {
		return nil, fmt.Errorf("script: install prelude: %w", err)
	}
	return m, nil
}

func (m *machine) run(source string) (codemode.Outcome, error) {
	promise, err := m.vm.EvalValue("(async () => {"+source+"\n})()", quickjs.EvalGlobal)
	if err != nil {
		m.fail(errorText(err))
		return m.outcome(), nil
	}
	defer promise.Free()
	settled, err := promise.Then(m.fulfilled, m.rejected)
	if err != nil {
		m.fail(errorText(err))
		return m.outcome(), nil
	}
	settled.Free()
	for m.status == "" {
		_, err := m.vm.ExecutePendingJobs()
		if m.status != "" {
			break
		}
		if err != nil {
			m.fail(errorText(err))
			break
		}
		if m.running == 0 && len(m.queue) == 0 {
			m.fail("the script awaits a promise that can never settle")
			break
		}
		select {
		case done := <-m.completions:
			if err := m.settle(done); err != nil {
				return codemode.Outcome{}, err
			}
		case <-m.ctx.Done():
			m.finish(builtin.ScriptCanceled)
		}
	}
	return m.outcome(), nil
}

func (m *machine) outcome() codemode.Outcome {
	return codemode.Outcome{Status: m.status, Error: m.failure, Output: strings.TrimSuffix(m.output.String(), "\n"), Calls: m.records}
}

func (m *machine) close() {
	if m.unwatch != nil {
		m.unwatch()
	}
	m.calls.Wait()
	for index, promise := range m.promises {
		promise.Free()
		delete(m.promises, index)
	}
	if m.log.VM() != nil {
		m.log.Free()
	}
	_ = m.vm.Close()
}

func (m *machine) fulfilled(value quickjs.Value) {
	if !value.IsUndefined() {
		if _, err := m.log.Call(quickjs.UndefinedValue, value); err != nil {
			m.fail(errorText(err))
			return
		}
	}
	m.finish(builtin.ScriptCompleted)
}

func (m *machine) rejected(value quickjs.Value) {
	m.fail(describeError(quickjs.ErrorFromValue(value)))
}

// QuickJS drains queued jobs even after the outer promise settles. Stop the
// drain at that boundary so later jobs cannot write output or call Tools.
func (m *machine) finish(status builtin.ScriptStatus) {
	if m.status == "" {
		m.status = status
		m.vm.Interrupt()
	}
}

// The engine reports an interrupt as the script's own error, so a failure
// after the context ends is that ending.
func (m *machine) fail(text string) {
	if m.status != "" {
		return
	}
	if m.ctx.Err() != nil {
		m.finish(builtin.ScriptCanceled)
		return
	}
	m.failure = text
	m.finish(builtin.ScriptFailed)
}

func (m *machine) print(text string) {
	if m.status != "" {
		return
	}
	// The last line terminator is not part of the delivered output.
	if m.output.Len()+len(text) > codemode.OutputBytes {
		m.finish(builtin.ScriptOutputLimitExceeded)
		return
	}
	m.output.WriteString(text)
	m.output.WriteByte('\n')
}

func (m *machine) toolNames() string { return m.tools }

func (m *machine) describe(name string) string {
	return m.host.descriptions[name]
}

func (m *machine) call(name, arguments string) quickjs.Value {
	index := len(m.records)
	m.records = append(m.records, codemode.Observation{Call: codemode.Call{Tool: name, Arguments: arguments}})
	promise, err := m.vm.NewPromiseCapability()
	if err != nil {
		m.fail(errorText(err))
		return quickjs.UndefinedValue
	}
	if index >= codemode.Calls {
		m.finish(builtin.ScriptCallLimitExceeded)
	}
	if m.status != "" {
		pending := promise.Promise.Dup()
		promise.Free()
		return pending
	}
	m.promises[index] = promise
	m.queue = append(m.queue, index)
	m.dispatch()
	return promise.Promise.Dup()
}

func (m *machine) dispatch() {
	for m.status == "" && m.running < codemode.ConcurrentCalls && len(m.queue) > 0 {
		index := m.queue[0]
		m.queue = m.queue[1:]
		m.running++
		call := m.records[index].Call
		m.calls.Go(func() {
			settlement, err := m.host.call(m.ctx, codemode.ToolRequest{Index: index, Call: call})
			m.completions <- completion{index: index, settlement: settlement, err: err}
		})
	}
}

func (m *machine) settle(done completion) error {
	m.running--
	if done.err != nil {
		return done.err
	}
	promise := m.promises[done.index]
	delete(m.promises, done.index)
	defer promise.Free()
	var err error
	if value := done.settlement.Value; done.settlement.Status == builtin.ScriptCallSucceeded {
		if done.settlement.OmittedBytes != 0 || m.received+len(value) > codemode.ResultBytes {
			m.finish(builtin.ScriptResultLimitExceeded)
			return nil
		}
		var delivered string
		if delivered, err = scriptValue(value); err != nil {
			return fmt.Errorf("script: project call result: %w", err)
		}
		m.received += len(value)
		_, err = promise.Resolve.Call(quickjs.UndefinedValue, delivered)
		m.records[done.index].Received = err == nil
	} else {
		var rejection []byte
		rejection, err = json.Marshal(map[string]string{"status": string(done.settlement.Status), "message": done.settlement.Message})
		if err == nil {
			_, err = promise.Reject.Call(quickjs.UndefinedValue, string(rejection))
		}
	}
	if err != nil {
		m.fail(errorText(err))
	}
	m.dispatch()
	return nil
}

func errorText(err error) string {
	if engine, ok := errors.AsType[*quickjs.Error](err); ok {
		return describeError(engine)
	}
	return err.Error()
}

func describeError(engine *quickjs.Error) string {
	text := engine.Error()
	if stack := strings.TrimRight(engine.Stack, "\n"); stack != "" && !strings.Contains(text, stack) {
		text += "\n" + stack
	}
	return text
}
