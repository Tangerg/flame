# Code Mode

`flame.code-mode` evaluates JavaScript in a fresh QuickJS VM. Its program can
call the read-only Tools captured by one Run. The only injected functions are
those Tools, `describeTool` and output collection. JavaScript has no filesystem,
network, environment, timers or module loader.

Select its `code-mode` contribution for `flame.code-mode.v1`. The default
distribution makes this selection on a fresh install. Run catalogs without an
available engine omit `run_script`. The engine binds the SDK contract in
`packages/go-sdk/plugin/codemode`. Build it through the ordinary first-party
builder. It has no private database.

Runtime captures the installation and its activation with the Run's Tool
catalog. It owns Tool admission, effective arguments, call identity, permission
checks and the durable Run result. The VM owns evaluation, output and which
returned values reached the script. The callback grant is limited to the
declared reads and revoked before the original call returns. Canceling the Run
also cancels the grant and the VM.
