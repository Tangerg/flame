# Code Mode

`run_script` lets a model page, filter and join read results without putting
every intermediate value in the conversation. The [engine](../../plugins/code-mode/README.md)
evaluates JavaScript. Runtime retains authority over every Tool call so a
script cannot bypass a Run's admission policy.

## Approval

Runtime checks the entire declared set before starting. Only Tools with a
trusted safe effect qualify. A script cannot call itself or add Tools later.

A script cannot pause for consent. When approval is needed, the user sees the
source and declared Tools once. A remembered rule covers that exact set.
[Each call](../../runtime/internal/adapter/run/execution/script_tools.go)
still passes through argument checks, hooks, plan mode and current denials.
A new prompt without approval or a hook that requests confirmation rejects
the call. A script read gives the model no read-before-write authority.

## Evidence and recovery

Runtime tracks which requests it dispatched and which effects it confirmed.
The engine reports delivery to JavaScript by call index. It includes the
original request only while awaiting a reply, so an early return also records
queued reads.

The [call record](../../runtime/internal/adapter/toolset/script.go) includes
effective arguments and confirmed outcomes. It keeps delivered results,
only the size for an undelivered success, and distinguishes unconfirmed
calls from requests that never started.

Console lines and the return value share one output budget, including the
newlines between them. When the outer promise settles, the engine stops
processing queued jobs. A later callback cannot append output or start
another Tool call.

Canceling the Run or reaching a script limit cancels outstanding work. After
a crash, Runtime may repeat this read-only script under the captured engine
and call identity. Admission runs again. Execution starts at the beginning
because the VM stack is temporary.
