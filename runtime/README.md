# Flame Runtime

Runtime owns Session history, Run admission and execution, receipts, usage, and
recovery. CLI, Browser, and Desktop consume the same Runtime Protocol. An embedded
Go host can enter the same operations in-process.

## Run the server

From the repository root:

```sh
make setup
make build-runtime
```

Set `provider` and `model` in `${FLAME_HOME:-$HOME/.flame}/runtime/config.yaml`,
or set `FLAME_PROVIDER` and `FLAME_MODEL`. Configure the provider's credentials
for actual model calls. File credentials, endpoints and utility models belong to
the Provider named in the file. Supply both environment values to launch with a
different Provider. See the [configuration example](config/config.example.yaml).
Start the built distribution with `make dev-runtime`.
Runtime reports its bound address and local token file path on startup. The
default origin is `http://127.0.0.1:17171`. Follow the
[client setup](../README.md#connect-to-a-runtime) to attach.

`FLAME_HOME` selects an absolute product root. The default is `~/.flame`.
Runtime state lives beneath its `runtime/` directory. One serving Runtime owns
that physical directory until shutdown completes. Use a fresh absolute
`FLAME_HOME` for an isolated instance or when upgrading an incompatible store.
Settle waiting work with the original build before replacing it. Keep the
matching distribution and data together. See the
[pre-release data policy](../DEVELOPMENT.md#pre-release-data-policy).

The standalone process accepts no positional arguments. Its first interrupt
starts graceful shutdown. A second interrupt exits immediately. Wait for graceful
shutdown before replacing the distribution. macOS users can install the packaged
per-user service with [the repository instructions](../README.md#connect-to-a-runtime).

## First-party initialization

Ship the complete built distribution under `out/runtime/<platform>/`.
Its executable locates the Frame runner, worktree writer, plugins, Web assets,
and pinned managed Node beside itself. Companion paths derive from the resolved
executable. See [distribution lookup](../packages/local-runtime/README.md).

The [plugin preset](../plugins/README.md#build-a-distribution) supplies initial
enablement, provider choices, distribution instructions, workspace Tool policy
and native adapters. Runtime preflights the preset before exposing operations.
Interrupted initialization reuses its admitted installation identities. Restart
preserves the user's later selections and uninstall decisions.

## Serve the browser application

`make dev-runtime` serves the packaged `web/` directory. For a separately built
distribution, set `server.webDirectory` or `FLAME_SERVER_WEBDIRECTORY` to its
absolute path. Static app navigation is public. RPC keeps its own authentication
and routing. Browser and Desktop share the [Web product](../apps/web/README.md).

## Public surfaces

| Consumer | Entry |
| --- | --- |
| In-process Go host | [`runtime.Runtime`](runtime.go) |
| Remote Go caller | [`sdk/go/client`](../sdk/go/client/README.md) |
| TypeScript caller | [`@flame/runtime-client`](../sdk/typescript/client/README.md) |
| Direct protocol caller | [Operation index](contract/API_REFERENCE.md), [OpenRPC](contract/openrpc.json), [wire schema](contract/schema.json) |
| Plugin author | [Go plugin SDK](../sdk/go/plugin/README.md), [first-party and independent authoring](../plugins/README.md) |

### Open an in-process Runtime

```go
rt, err := runtime.Open(ctx, runtime.Config{
    DataDirectory:        dataDirectory,
    DefaultWorkspacePath: workspace,
})
if err != nil {
    return err
}
defer rt.Close()

_, err = rt.CreateSession(ctx, protocol.CreateSessionRequest{
    Workspace: &protocol.WorkspaceRef{Path: workspace},
}, protocol.CommandOptions{IdempotencyKey: requestID + ":session"})
if err != nil {
    return err
}
```

Use a data directory and the same companions as the standalone executable.
`Close` joins owned shutdown. `Shutdown(ctx)` bounds the caller's wait while
the admitted release continues. Failed startup rolls back its acquired resources.
Never start another Runtime against the same data directory to observe it.

### Attach without owning the Runtime

```go
client, err := runtimeclient.Connect(ctx, runtimeclient.RemoteConfig{
    Endpoint: "http://127.0.0.1:17171",
    Token:    token,
})
if err != nil {
    return err
}
defer client.Close()
```

Import `github.com/Tangerg/flame/runtime`, `github.com/Tangerg/flame/sdk/go/protocol`,
and `github.com/Tangerg/flame/sdk/go/client` as needed. A remote client's
`Close` ends its observations. Use `CancelRun` to cancel accepted execution.
Workspace paths name locations on the serving Runtime's filesystem.

## Run commands and strict request identity

- Discover the store and capabilities before submitting commands. Preserve the
  exact request, caller metadata, idempotency key, and store namespace. The
  [client SDKs](../docs/reference/consumers.md#first-party-clients-and-sdk-releases)
  own retry and acknowledgement recovery.
- Start commits a Run, Segment, and opening Item. Resume commits accepted answers
  and the new Segment opening. Redelivery of a keyed opening returns the original
  receipt. Use its Run and Segment with `runs.subscribe` to attach again.
- A positive `maxModelCalls` bounds physical model calls for the root and its
  descendants. Resume keeps the original budget. Unknown attempts consume a
  slot. An attempt proved unexecuted frees it.
- Steer reserves a user Item in the addressed active Segment. The matching
  committed Item proves that a model boundary applied the input. The Session
  snapshot exposes pending inputs through `unappliedSteerInputs`.
  Resume creates its Item at acceptance. Steer and Resume inputs share the root
  model mailbox and enter the durable model conversation in acceptance order.
- `runs.getAcceptance` reads the original receipt and its disposition. A missing
  receipt leaves the outcome unknown. Retired material retains its original
  identifiers without admitting new execution.
- Cancel success proves a canceled Run. A natural completion that wins the race
  returns `run_finished`. Read the Run for its terminal outcome.
- Goal commands name the observed incarnation. A replacement supplies
  `replaceIncarnationId`. Usage changes within the same incarnation preserve
  that target. Plan replacements compare the original version.

Use the machine-readable contract for request shapes and limits. Transport
problems are separate from operation failures. For recovery, use structured
error data and the original command identity. See
[protocol and bindings](docs/ARCHITECTURE.md#protocol-and-bindings).

## Read history and evidence

`sessions.list` orders favorites first, followed by the most recently updated
Sessions and then descending Session IDs. Its cursor continues that order
within the original filters. Search matches literal text in the Session title
or stored workspace path, ignoring case. Activity follows committed Run state.

A Session reports `lastRootOutcome` when its latest root Run has settled.
Status reflects activity across the tree. Failed child references
retain delegation labels even when the transcript window omits their Items.
`lastActivityAt` includes root Run updates and Session metadata changes.

`sessions.snapshot` returns a coherent recent history window and open
interrupts. Continue older Items using `beforeItems` with a Session-scoped
`items.list` in descending order. Merge by Item ID. `runs.list` reads the
whole Run catalog. `itemByteLimit` bounds encoded Items separately from Run
references, interrupts, and framing.

`runs.subscribe` can attach with a snapshot or replay from a retained event
cursor. A snapshot and replay position describe the same attachment.
`replay_unavailable` calls for a fresh snapshot. Client observation can stop
while the Run continues.

`sessions.trajectory` pages durable evidence by source and identity. It joins
Run, Item, and model evidence without maintaining another history store. The
cursor belongs to the Session and descendant filter. Use the trajectory export
for a consistent complete document across source records.

`modelInvocations.list` reports logical model attempts. A settled unknown is
an observation of uncertainty. Its timestamps yield neither a provider
throughput nor a proved provider completion. A reported zero, absent usage,
and unknown cost are distinct. Physical endpoint evidence and logical attempts
can overlap, so sum usage from a single accounting owner.

### Portable Session transfer

`sessions.export` and `sessions.import` transfer the current portable JSON
artifact, with a 64 MiB artifact limit. Direct HTTP callers send
`X-Method: sessions.import` for the large request budget and use the same
method in the envelope. The SDKs set the header. The selected Markdown
renderer reads the same JSON artifact. For each `toolResults` entry, its
`itemId` identifies the call. The body replaces the preview for text output.
A `modelOnly` body accompanies the recorded result as separate evidence.
See [the Trajectory package](../plugins/trajectory/README.md).
Archived tool calls carry the recorded invocation. Runtime derives the tool
category and result shape when it presents live items and approvals.

`sessions.exportTrajectory` reads all retained evidence from one idle
Session snapshot. An active or waiting Run returns `session_busy`. Child
evidence requires the negotiated capability. The export admits at most
100,000 source records and 64 MiB of stored input, and separately limits the
encoded document to 64 MiB. `export_too_large` produces no partial document.
This evidence export has its own format and is for inspection or evaluation.

## Workspace and installed Tools

### Approvals

`approval.getMode` returns the Runtime default and its policy table.
`approval.setMode` changes the default for all clients. `safe` requests
approval for side effects, `balanced` allows edits and network tools,
`auto` reviews eligible calls and `yolo` allows ordinary calls. Session
restrictions, escalations and saved decisions still apply.

Auto-review uses the configured utility model with no tools. Its input
contains the built-in name and effective arguments, including command text
or file edits. It receives no conversation history. Only local shell calls
and edits with known workspace targets qualify. External tools, network
tools, mandatory hook prompts, catastrophic commands and writes outside the
workspace skip review. An unresolved call needs human approval unless the
reviewer returns exactly `ALLOW`. A failed or late review, or a prompt over
16 KiB, leaves the call for the user. Runtime checks the policy again after
review. A review never creates a saved rule or answers a pending interrupt.

`approval.getSessionMode` reports the effective mode. With the `plan`
capability, `approval.setPlanMode` takes `sessionId` and `enabled`.
An idle session can enter read-only Plan before any steps exist. Manual
exit removes the restriction without accepting a proposal, editing the
steps or starting work. Agent-initiated exit still requires approval of
the current revision. Skipping review keeps Plan mode active and leaves the
proposal undecided. Both exit paths resume the latest Runtime default.
Clients refresh their projections on `approvals.changed`.

Use a fresh `FLAME_HOME` for the current schema. The stored transcript and
waiting checkpoints carry argument objects and grouped approval decisions.
A waiting checkpoint now keys its progress by the Scope process path. Finish
pending work with its original distribution and keep the previous directory
separate.

An approval interrupt carries the original tool invocation, a required `cause`
and its derived `risk`. Clients localize the cause. Every approval accepts an
optional remember scope. An approval's `editedArgs` replaces the proposed
arguments in full. Omit it to keep the proposal. Only a denial response can
include the user's `reason`.
A decision settles the original tool Item. The pending prompt ends with the
interrupt and the Item retains the verdict.

A Tool Item reports `tool_rejected` when Scope refused the call and `tool_failed`
when Scope recorded a definite unsuccessful outcome. Only a recorded
`approvalDecision: "deny"` attributes a refusal to the user. A denial without
a reason leaves the error detail empty, even when the model receives feedback.

### Tool discovery

Use a Tool directly when the current request already offers it. For a deferred
Tool, call `search_tools` with either `{"names":["web_search","web_fetch"]}`
or a keyword query such as `{"query":"edit spreadsheet","limit":3}`. Exact
selection accepts up to 20 entries in order and loads each available name
once. The response identifies missing names. Keyword queries load up to five
matches by default. Use words from the Tool name, title or first description
line. Usage notes can refine the order of matches. When only one word in a
longer query matches across multiple sources, narrow the query or prefix a
required word with `+`, as in `+journal entry`. Only the returned names
become callable on the next step.

### Files and Git

Directory pages list folders first and sort names case-insensitively, breaking
ties by exact name. Continue against the same directory revision. Recursive and
glob matches use relative path order. Name queries rank regular files and an
empty query returns suggestions. A catalog cursor resumes after the last
inspected path even if it was deleted. A file read's `version` identifies the
resolved path and SHA-256 of the entire source, including for range reads.

Workspace observations use the Session's stored reference.
`workspaces.list` counts current Session bindings by their stored path and
orders those paths by their most recent Session update.

Workspace content search opens candidate files as needed under one captured
root. Its `remainingPaths` coverage counts uninspected catalog paths, including
tracked paths whose current existence has yet to be checked.

Task worktrees bind Git writes and receipts to the captured checkout and exact command key.
Handoff requires a current preview of the original branch and commit.
See [Task worktrees](../plugins/task-worktrees/README.md) and
[workspace ownership](docs/ARCHITECTURE.md#composition-and-lifecycle).

History rollback restores the captured opening input. A workspace rollback
also retains a file intent until its receipt commits. Startup settles original
intents before admitting affected writes. Keyed retries read their original
results, including after a later history change.

### Shell output

While an approved foreground shell runs, `toolOutput` Item deltas preview
stdout and stderr in their combined log order. A `read_shell_output` call
with `wait` enabled streams from the requested byte offset while it waits.
Each observer has an independent offset. Canceling a wait or reaching its
timeout leaves the retained command running.

Append deltas only to the running Item. The completed Item replaces its
preview. Deltas are transient and can be missed on a slow connection or
reconnect. The command result preserves the original bytes, including
binary output. When the model receives an offloaded text preview, the
Item keeps the structured command page, exit status and any retained handle.
The full model result is stored as `modelOnly` evidence.

A command started in the background or transferred there after the foreground
deadline returns its shell ID and the first available output page. Continue at
`next_offset` with `read_shell_output`. A running foreground command stays
private until Runtime returns a retained handle.

Subscribe to `shells.changed` before calling `sessions.shells.list`. Read the
affected Session again on retention, exit, release or resync. Output writes
go only to readers of the corresponding log.

Protocol `2026-12-17.1` replaces the single-page shell query with
`sessions.shells.subscribe`. Supply the owning Session, shell ID and an
optional byte offset. After acknowledgement, the first notification gives
the current page, even at an empty live tail. Return after one page for a
snapshot or keep reading for subsequent writes and exit. Each page carries
up to 256 KiB of original bytes as base64. Continue through `hasMore` even
when exit is known. At the tail, exit, dropped output or an issue ends the
stream. Reconnect from the last consumed `nextOffset`. A reader that leaves
has no effect on the process or other readers.

Use `sessions.shells.stop` to stop a command and `sessions.shells.release`
to discard its log after settlement and successful cleanup. Both address
the captured Session and shell ID. Handles end with the serving Runtime.
Recorded Tool Items remain in history.

### Instructions and installed packages

Agent guidance includes the complete admitted `AGENTS.md` cascade under its
repository or configured home. A rendered cascade over 32 KiB fails preparation
with `prompt_source_too_large`. Shorten its source files before retrying.

Installed Tools, role providers and component exports come from enabled
releases. An admitted call retains its exact route and release. Plugin
business effects and receipts belong to their backend. Runtime owns launch
grants, Tool approval and execution evidence. See [portable packages](../plugins/README.md),
[Tool authority](../docs/decisions/tool-identity-and-policy-ownership.md) and
[MCP configuration](../plugins/mcp/README.md).

An external MCP call that asks for more input remains incomplete. Runtime
does not advertise external form support, convert a remote form into a Run
prompt or repeat the call on the server's request for load shedding.

Browser realm creation and component acquisition use Frame's original
operation ID. Seal a realm using its issued credential, including after loss of
the seal reply. Plugin-command retirement uses the captured namespace and key
in the request. These operations and Shell control accept ordinary call options.

## Module instructions

Read the [repository rules](../AGENTS.md), [development workflow](../DEVELOPMENT.md),
and [Runtime architecture](docs/ARCHITECTURE.md). Build and test independent
modules from their immutable pins. Validate with a disposable data root.

- Route in-process and HTTP operations through the same Delivery endpoint. Extend
  the operation registry and regenerate typed clients and protocol references.
- Keep Domain and Application independent of wire and concrete infrastructure.
  Follow the [package and dependency boundaries](docs/ARCHITECTURE.md#dependency-direction).
  Owner packages hold aggregates and workflows. External packages translate by system.
- Compose and close one resource graph in Bootstrap. Complete application and
  execution construction before startup recovery or content reclamation. Roll
  back acquisitions if construction fails.
- Keep provider vocabulary, credentials and request shaping behind their adapters.
  Use Scope for execution and Frame for managed lifetimes and immutable plugin
  contracts. The original backend owns business mutations and receipts.
- Keep conversation, transcript, working context, checkpoints, and observation
  distinct. Decide compaction from the complete imminent provider request and
  the selected model's capacity.
- Replace affected shapes and consumers together. Use the
  [pre-release data policy](../DEVELOPMENT.md#pre-release-data-policy) for storage.
  Verify active paths with real single-Runtime regressions at the affected boundary.
