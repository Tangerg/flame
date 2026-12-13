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
Frame v0.11 changes the format of `flame-frame.db`. Before upgrading, settle
pending work with the previous Runtime and retain its data directory and
matching distribution. See the [pre-release data policy](../DEVELOPMENT.md#pre-release-data-policy).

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

Directory pages put folders first and order each group by case-insensitive
name, using the exact name to resolve ties. A continuation is bound to the
opened directory and its revision and resumes after the last inspected entry.
Workspace file catalog pages order recursive and glob matches by relative path.
Name queries rank matching regular files and support an empty query for file
suggestions. A page's coverage counts the entries inspected for that page. The
cursor resumes from the consumed path, including when that path has been deleted.
Every successful file read returns a `version` containing the resolved `path`
and the `sha256` of the full source. Line ranges limit only the returned text.

The Session read model reports `lastRootOutcome` when its latest root Run has
settled. The reference includes the Run identity and finish time. The Session
status reports activity across the Run tree. `lastActivityAt` includes the
latest root Run's committed update time and Session metadata changes.
The same read model lists failed child Runs from the latest tree with their
delegation labels. The bounded Session snapshot retains those receipts so a link
can open the failure when its messages precede the loaded transcript. Fork and
import acknowledgements read the resulting history in the write transaction.
Trajectory exports capture the same Session summary with the exported evidence.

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
renderer supplies a readable projection through
[the Trajectory package](../plugins/trajectory/README.md).
Archived tool calls carry the recorded invocation. Runtime derives the tool
category and result shape when it presents live items and approvals.

An approval interrupt carries the original tool invocation, a required `cause`
and its derived `risk`. Clients localize the cause. Every approval accepts an
optional remember scope. Only a denial response can include the user's `reason`.
A decision settles the original tool Item. The pending prompt ends with the
interrupt and the Item retains the verdict.

A Tool Item reports `tool_rejected` when Scope refused the call and `tool_failed`
when Scope recorded a definite unsuccessful outcome. Only `approvalDecision: "deny"` attributes a refusal to the user. A denial without a reason leaves the
error detail empty, even when the model receives explanatory feedback.

`sessions.exportTrajectory` reads all retained evidence from one idle
Session snapshot. An active or waiting Run returns `session_busy`. Child
evidence requires the negotiated capability. The export admits at most
100,000 source records and 64 MiB of stored input, and separately limits the
encoded document to 64 MiB. `export_too_large` produces no partial document.
This evidence export has its own format and is for inspection or evaluation.

## Workspace and installed Tools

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

Use `sessions.shells.list`, `sessions.shells.read`, `sessions.shells.stop` and
`sessions.shells.release` to manage a background shell in its owning Session.
Read offsets address the original log, including after process exit. A page
contains at most 256 KiB. Release requires process settlement and successful
cleanup. Stop and release address the captured Session and shell ID directly.
Read the retained handle to confirm exit or release. Shell handles end with the
serving Runtime. Recorded Tool Items remain in history.

Agent guidance includes the complete admitted `AGENTS.md` cascade under its
repository or configured home. A rendered cascade over 32 KiB fails preparation
with `prompt_source_too_large`. Shorten its source files before retrying.

Installed Tools, role providers and component exports come from enabled
releases. An admitted call retains its exact route and release. Plugin
business effects and receipts belong to their backend. Runtime owns launch
grants, Tool approval and execution evidence. See [portable packages](../plugins/README.md),
[Tool authority](../docs/decisions/tool-identity-and-policy-ownership.md) and
[MCP configuration](../plugins/mcp/README.md).

Browser realm creation and component acquisition use Frame's original
operation ID. Seal a realm using its issued credential, including after loss of
the seal reply. Plugin-command retirement uses the captured namespace and key
in the request. These operations and Shell control accept ordinary call options.

## Develop

Use [the workspace verification targets](../DEVELOPMENT.md#verification-and-toolchains).
The [architecture guide](docs/ARCHITECTURE.md) defines execution, storage, integration,
and transport boundaries. Build and test independent modules from their immutable
pins. Use a disposable data root when validating a running distribution.
Finish or cancel waiting executions with their original build before replacing it.
Waiting checkpoints require their captured BuildID.
A parked tree retains each input request with its transcript Item, executor member
and approval details. Resume and subtree cancellation use the same captured requests
after restart. The last continuation in tree postorder identifies the root.

## Module instructions

Read the [repository rules](../AGENTS.md), [development workflow](../DEVELOPMENT.md),
and [Runtime reference index](docs/README.md).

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
