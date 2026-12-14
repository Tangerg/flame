# Code Mode

`flame.code-mode` evaluates JavaScript in a fresh QuickJS VM. Its program can
call the read-only Tools captured by one Run. The only injected functions are
those Tools, `describeTool` and output collection. JavaScript has no filesystem,
network, environment, timers or module loader.

The default distribution selects the `code-mode` contribution for
`flame.code-mode.v1`. New Runs omit `run_script` when the engine is unavailable.
The [SDK contract](../../sdk/go/plugin/codemode/codemode.go) bounds execution
time, memory, call count, concurrency, received results and output. The
[decoder](backend/numbers.go) passes numbers that cannot round-trip through
a JavaScript number as decimal strings.

See [Code Mode admission and recovery](../../docs/decisions/code-mode.md)
for the grant, approval rules and the evidence retained after cancellation.
