# Installed lifecycle hooks

Fresh Runtime catalogs select `flame.hooks.v1`. For an existing installation,
enable the package and select `hook-provider`. The backend starts on first use.

## Configure and trust rules

Global rules live in `<home>/.flame/hooks.json`. Repository rules follow the
path from the captured repository root to the working directory. Runtime
controls trust. You can inspect untrusted files in [settings](component/component.tsx)
without letting their rules run or block valid global hooks. Trust covers the
files and rules you reviewed. Changing either or choosing another provider
withdraws it. Updating this package keeps it.

A mistake in a global or trusted file stops new Runs until it is corrected.
Discovery refuses with `invalid_configuration` and names the file, the place
and the reason, which Runtime reports as `hooks_invalid`.

Trust permits shell execution. Commands see the variables of the user's
account, such as the home directory, `PATH`, the language and the proxies. Set
any other required variable in the trusted command. If a trust change loses its
reply, reconcile the original command before making another change. A failed
refresh keeps the last accepted rules. Checking a change of trust still works
if all repository hooks disappear. A receipt covers only the version that
was reviewed. It cannot replace newer rules or their trust status.

## Choose a failure policy

For `PreToolUse`, `UserPromptSubmit` and `PreCompact` commands, set
`"failurePolicy": "required"` to deny the pending action on timeout, runner
unavailability, invalid input, malformed decisions or execution failure.
The default `"advisory"` reports these failures and continues. In either
mode a valid deny or approval request still applies. Declarative injections
and observe-only events reject `"required"`.

`PostToolUse` receives the public Tool result in `tool.result`. A failed
call sets `reason` to `"failed"` even when it supplies no text. A successful
call omits `reason`. Private diagnostics stay with the Tool owner.

## Execution and recovery

Runtime originates trusted events, bounds their material and enforces Tool
admission and human approval. Direct plugin calls cannot originate those
events. Hook advice cannot bypass approval or undo a committed effect.

The selected backend pins the rules and policy for each admitted event.
It matches and orders rules, runs each command at most once, cancels
process groups and records one event receipt. An event whose commands were
stopped gives no advice, also not that of a `"required"` policy. An event that was
interrupted with its backend is unconfirmed, and its commands never run again.

An update takes effect with the next event. Disabling or uninstalling withdraws
future rules. Runtime keeps trust and history.
