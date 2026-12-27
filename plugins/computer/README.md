# Computer use

`flame.computer` loads the CUA engine supplied by an official ChatGPT application
on the **Runtime host**. Installing the plugin publishes its console and
contracts. Control begins only with an authorized lease. The engine, account
and native permissions remain external to the package.

**Keep the operator console on a separate device or isolated desktop, outside
the controlled account and browser.** A human RPC origin cannot establish
physical presence if the agent can click the same permission screen. Refusing
new native permissions for `com.tangerg.flame` cannot revoke existing grants,
isolate a tab or provide per-application approval on Linux.

## Installation and first use

The adapter supports Apple Silicon macOS and Linux ARM64 or x86-64 with X11,
D-Bus, compatible glibc and native confinement. Intel macOS, Windows and native
Wayland are unsupported. Use the [package build instructions](../README.md#build-a-distribution).

Install and initialize the official ChatGPT application for the Runtime host's
operating-system account. Its normal engine account-state directory must exist;
the plugin does not create or replace that account's authentication state. Select the actual
application directory, such as `/Applications/ChatGPT.app` on macOS or
`/usr/lib/chatgpt` on Linux. Configure these installation inputs in Flame:

| Input                 | Meaning                                                                                                               |
| --------------------- | --------------------------------------------------------------------------------------------------------------------- |
| `cua-application`     | Absolute directory of the selected official application. Flame derives its original executable and entry.             |
| `browser-enabled`     | `true` or `false`; default `false`. Requires the official Chrome extension and original native connector.             |
| `audio-enabled`       | `true` or `false`; default `false`. Enables the original engine's optional computer-audio API.                        |
| `desktop-environment` | Secret JSON object of selected display, D-Bus, XDG and locale variables; arbitrary environment overrides are refused. |

The [launcher](backend/configuration.ts) builds a restricted child environment.
A desktop variable that `desktop-environment` does not name comes from the login
session of Runtime.
Keep authentication in the selected account. Raw child diagnostics and secret
configuration stay out of console output. For browser access, set up the
official extension and native connector through the application first. The
plugin checks registration without rewriting profiles. Browser and audio
features must also be advertised by the engine.

1. Open **Computer use** from the workspace resources. It names the target
   computer and says whether the agent can use it. **Technical details** shows
   the host platform and the identities of the current control.
2. Keep the operator console outside the controlled desktop, account and browser
   surface. Use a separate operator device or an isolated target desktop.
3. Choose how long and press **Allow control**. Only a captured human invocation
   can open, close, stop or answer permissions. A second open cannot replace a
   live lease.
4. The model reads `computer_context`, including the original engine instructions
   and argument schemas, before first using `computer_js` or `computer_reset`.
   Reuse the complete original context while session, worker and surface identities
   remain unchanged. Read it again when an identity changes or the original context
   is no longer available; a summary cannot replace the original constraints.
5. Answer actual application/site/form/URL permission requests in the console.
   Beside allowing once, only persistence scopes offered by that request are
   available. Closing or expiring the session cancels outstanding requests.
6. Press **End control** when finished. It also stops the operation that is
   running. Closing the workspace page only stops that page's observations; it
   does not close an independently authorized lease.

The console lists by day what reached the computer, whoever asked for it. Each
operation shows what was asked and returned, also after a lost connection. The
console restores its connection by itself and looks up an answer that got lost
instead of sending the command again. While a manual run or reset awaits an
answer, you can edit the next draft or end control. Check the result before
running again. A changed draft shows the code that ran beside its output.
Permission requests also wait for the original answer to be confirmed.
**Run code manually** uses the engine as the agent does. Check the current
surface before acting on an earlier observation.

When the end of the engine cannot be confirmed, the console offers no new
control. Follow [recovery and storage](#recovery-and-storage), then disable and
enable the plugin.

## Calls and permissions

The [capability](contracts/capability.ts) and its
[generated API](package/io.github.tangerg.flame/contracts/API_REFERENCE.md)
define the typed operations. Model Tools use the same execution owner.

- `computer_context` supplies the original instructions, schemas, Session and
  worker identities, surface digest and lease expiry. `computer_js` and
  `computer_reset` require the matching capture. Pass the original object in
  `arguments`. Typed `execute.v1` accepts `argumentsJSON`. The adapter rejects
  values the JavaScript transport cannot represent faithfully.
- One operation can run per connection. Permission requests bind the exact
  operation, Session, schema and offered persistence scopes. Only a human can
  answer, stop or close. A pending request pauses the execution deadline while
  the lease continues to expire. Closing the lease cancels pending requests.
- Reset changes the worker identity. The engine cannot continue after an
  operation that was cut short, so stopping it, stopping the agent's Run, expiry
  or an engine failure ends control. There is no automatic script replay. Review
  the original result before deciding whether further work is safe.

## Host and process boundaries

[Installation checks](backend/installation.ts) validate platform, layout and
tool declarations. macOS verifies application and helper signatures. Linux
relies on the installer for provenance. Replacing the application retires its
existing connection.

The JavaScript kernel has read-only code and one private writable directory.
[Confinement](backend/confinement.ts) excludes host-home and network access.
Both the native probe and the kernel launch guard must succeed. The trusted
desktop worker is separate from the kernel. Unknown launch profiles are refused.

Each accepted action has its own native turn. [Cleanup](backend/nativeLifecycle.ts)
joins forwarded work. On macOS the original native client must acknowledge
turn completion and the signed helper must exit. A successful action remains
known if later cleanup fails, but the connection retires.

## Recovery and storage

The [log](backend/operations.ts) in `PLUGIN_DATA/computer.db` records an
operation with its caller and input right before it reaches the computer. A
command that ended earlier did nothing and is not in the log. Repeating a command
returns its original answer and never runs it again.

An operation can end without a result, for example when it is stopped. Once its
turn and the engine process have ended, the reply is a failed result that asks
the model to inspect the current state. If that end cannot be confirmed, the
outcome stays unconfirmed and a later screenshot cannot resolve it.

The log keeps the newest operations [up to a size](contracts/limits.ts) and drops
the oldest ones. A command whose answer was dropped has an unknown outcome when
it is repeated. A release with another format refuses the log at start, and
`plugins.log` names the file. Keep it with its release and start with a new one,
as the [data policy](../../DEVELOPMENT.md#pre-release-data-policy) says.

Tool results must be deliverable through the Scope content contract before
settlement. The engine uses MCP 2025-11-25. A completed reply must carry
a `content` array, which may be empty. An optional `structuredContent` must be
an object. The original reply is checked before defaults or numeric conversion.
Resource links and citations use the portable `resource-uri` format. Use a
literal host, specify a port only with a number and omit interface zones.
Inline media uses `base64` and `media-type`. Pending input,
an invalid URI or citation, a malformed MIME parameter or a link size that
cannot be represented as an exact integer makes a result unreadable, and the
reply is a failed result that says so. An explicit engine failure with empty
output remains a failure with empty output.

The [ownership marker](backend/engineOwnership.ts) at
`PLUGIN_DATA/engine-ownership.json` records the engine process group and
unresolved native turn. A replacement can reclaim a committed marker only
after proving the group absent and resolving native ownership. A historical
PID may have been reused. Never signal it on the strength of a stale marker.

If ownership or the short-lived lock cannot be verified, independently stop
the old engine and confirm input has ceased before reconciling the retained
marker or lock. Preserve the database and unresolved command evidence.
External media links retain the original engine's lifetime.

## Verification

Run `npm run check --workspace @flame/plugins` from the repository root.
Inspect the console in the [UI Lab](../../apps/web/lab/README.md). Automated
process tests use local fixtures. Real account, browser and native permission
qualification requires a separate controlled host.

The integration references [LCU](https://github.com/amontlabs/lcu) commit
`8389f8ff98a5d828a6b9102e92ace0de458bc862`. Flame ships neither LCU nor the
original CUA engine.
