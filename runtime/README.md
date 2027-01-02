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

Runtime logs to its standard error, also why a request failed with `internal`.
Plugins log to `plugins.log` in the data directory, also why one of them did not
start. A start of Runtime empties that file once it holds more than 8 MiB.

What Runtime starts sees a part of the environment that Runtime was started
with:

- The commands of the agent's Shell and Git see all of it except the `FLAME_*`
  settings, which can hold a provider key.
- A plugin and an MCP server see the variables of the
  [user's account](../sdk/go/environment/environment.go), such as the home
  directory, `PATH`, the language and the proxies, and what they were
  configured with.
- An isolated plugin and a confined command get a private home directory.
  Each confined command uses its own temporary directory for `HOME` and
  `TMPDIR`. Its caches are removed on exit even when the log is retained.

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

### Choose the HTTP authority

Every RPC and content transfer requires a bearer token. Owner mode binds
only to a loopback IP address. Its token defaults to `runtime/local-token`.
The server checks the requested host and browser origin even for loopback
calls. Configure exact trusted origins in `server.corsOrigins`.

To grant read-only access, set `server.workspaceRoots` to absolute directories
in `$FLAME_HOME/runtime/config.yaml` or supply `FLAME_SERVER_WORKSPACEROOTS`
as a comma-separated list. The data directory configuration takes precedence
over the launch directory's `config/config.yaml`. A checkout cannot grant roots.
Reader mode uses the separate `runtime/local-token.reader` file. Leave
`server.localTokenPath` and `server.webDirectory` unset in this mode.
A non-loopback listener requires at least one root. Use a protected transport
and the listener's IP and port as the upstream HTTP authority.

All callers on that listener, including local ones, receive the same restricted
discovery, workspace and file operations. The first configured root is the
default. An explicit empty list grants no roots. Use the disclosed root IDs
and relative paths. Git, session operations, uploads, process launch, plugin
control and the host application remain unavailable. The server captures
directory identities on startup and rechecks them on use. The reader can
download its own published file content until expiry.

## First-party initialization

Ship the complete built distribution under `out/runtime/<platform>/`.
Its executable locates the Frame runner, worktree writer, plugins, Web assets,
and pinned managed Node beside itself. Companion paths derive from the resolved
executable. See [distribution lookup](../packages/local-runtime/README.md).

The [plugin preset](../plugins/README.md#build-a-distribution) supplies initial
enablement, provider choices, distribution instructions, workspace Tool policy
and native adapters. Runtime preflights the preset before exposing operations.
A home receives every package once, with the enablement and the roles that the
preset gives it, also a package that a later build adds. The next start finishes
an interrupted one. Runtime never restores a removed installation. A role that
was decided before keeps its decision, also the one to choose nobody.

A seeded installation has `management: "distribution"`. After recovery,
before admitting new work, Runtime compares that installation with its
verified local catalog entry. A changed digest can replace a same-version
build or advance to a newer stable version in the same major. Runtime checks
the declared capabilities, isolation, configuration and dependency graph.
Changing the files or tool results a renderer receives, or adding a new
point contract, requires manual review.
A retained operation, staged candidate, lost input or expanded authority
keeps the original selection. The catalog target is `distributionDigest`
when present. The installation's `selected.digest` identifies the active
release. An absent package leaves the installation intact.

Each replacement uses the same Frame commit as `plugins.select`. A restart
resumes from committed installations. Unchanged entries retain their versions.
Pending commands, checkpoints and unfinished Run maintenance keep their
original releases. Retirement retains bytes until their last use ends.

Installing sets `management: "manual"`. `plugins.setManagement` takes
`installationId`, `release`, `version` and `management`. Pinning or enrolling
changes the policy alone. Enrollment requires verified distribution
provenance, a present catalog entry and no staged candidate or catalog
subscription. A package name alone grants no authority. `plugins.track`
stages releases for review on manual installations.

`plugins.select` takes the staged release, or the current one to drop the
candidate. Either way nothing stays staged. A release from the distribution
or catalog that the installation follows keeps it following. Any other release
sets `management: "manual"` and ends tracking.

To remove an enabled installation, call `plugins.setEnabled` with `enabled: false`
and use the returned installation ID and version for `plugins.uninstall`.
Disablement stops new use. Existing calls and backend processes can still be
retiring when the command returns. Until their release or exit is confirmed,
`plugins.uninstall` refuses removal with `plugin_in_use`. Unresolved effects
and required dependencies also prevent removal. Uninstalling retains the
plugin's private data.

## Backend startup

Once a backend's dependencies are ready and its previous instance has drained,
Runtime gives it 30 seconds to start, activate and list its Tools. Callers
share one startup attempt. If it times out, Runtime retires the instance and
reports `failed` in `backends.list`. The next use can start it again.
This deadline ends when the backend is ready. Calls have their own lifetimes.
On shutdown Runtime withdraws pending starts before Frame retires the
instances. A withdrawn start does not count as a failed backend. Runtime
waits for startup work and process watchers before releasing the store.

## Serve the browser application

`make dev-runtime` serves the packaged `web/` directory. For a separately built
distribution, set `server.webDirectory` or `FLAME_SERVER_WEBDIRECTORY` to its
absolute path. Static app navigation is public. RPC keeps its own authentication
and routing. Browser and Desktop share the [Web product](../apps/web/README.md).

## Public surfaces

| Consumer               | Entry                                                                                                               |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------- |
| In-process Go host     | [`runtime.Runtime`](runtime.go)                                                                                     |
| Remote Go caller       | [`sdk/go/client`](../sdk/go/client/README.md)                                                                       |
| TypeScript caller      | [`@flame/runtime-client`](../sdk/typescript/client/README.md)                                                       |
| Direct protocol caller | [Operation index](contract/API_REFERENCE.md), [OpenRPC](contract/openrpc.json), [wire schema](contract/schema.json) |
| Plugin author          | [Go plugin SDK](../sdk/go/plugin/README.md), [first-party and independent authoring](../plugins/README.md)          |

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

root, err := rt.ResolveWorkspace(ctx, protocol.ResolveWorkspaceRequest{
    Locator: protocol.Locator{Kind: protocol.LocatorDefault},
})
if err != nil {
    return err
}
_, err = rt.CreateSession(ctx, protocol.CreateSessionRequest{
    WorkspaceID: root.ID,
}, protocol.CommandOptions{IdempotencyKey: sessionKey})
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

## Connecting to Runtime

The HTTP endpoint registry generates the [route and operation index](contract/API_REFERENCE.md).
`GET /info` reports product, revision and build. The public liveness and readiness
checks are `GET /health/live` and `GET /health/ready`. Readiness uses the same
lifetime and storage ownership admission as RPC and content. A busy transaction
or a recovering plugin does not withdraw unrelated operations. Each dependent
operation checks its own source before use. Private diagnostics stay with the host. Use `POST /frame` only for Frame calls with a realm credential.

Send a JSON-RPC call to `POST /rpc` with the compiled `Flame-Revision`,
a nonempty string ID of at most 256 UTF-8 bytes, named parameters and `Accept: application/json`.
Before sending credentials, check the public revision from `GET /info`.
A successful `runtime.describe` must report the same build and revision.
Only a complete, valid discovery establishes `Flame-Scope`.
Pin that value for all subsequent requests, including content transfers.
Keep the original scope across reconnects. A different store requires a
new connection and cannot establish the outcome of a previous command.
Streaming calls also accept `text/event-stream` and consume `event: rpc`
records. A stream can fail with a JSON response before the first record.
After the acknowledgement, each JSON-RPC notification uses the requested
method with `.event` appended. Its `params` is the same event object delivered
through the Go and Frame bindings. Exactly one member identifies each event.

| Method           | Notification           | Event members                              |
| ---------------- | ---------------------- | ------------------------------------------ |
| `sessions.watch` | `sessions.watch.event` | `preview`, `previewEnd`, `change`, `reset` |
| `runtime.watch`  | `runtime.watch.event`  | `invalidate`, `resync`                     |
| `shells.watch`   | `shells.watch.event`   | `data`, `exit`                             |
| `plugins.stream` | `plugins.stream.event` | `chunk`, `result`                          |

For example, `{"jsonrpc":"2.0","method":"sessions.watch.event","params":{"reset":{"reason":"deleted"}}}`
ends a watch on a deleted Session. A terminal failure uses `stream.error`.

A browser opens at most six HTTP/1.1 connections to one host, and every open
stream keeps one of them. The WebSocket at `GET /rpc/streams` carries any
number of streams instead. Each one is still a `POST /rpc` that presents its
own credentials. A text message holds one line of JSON:

- The client sends `open` with a `stream` number, its `headers` and a `window`
  in bytes. The request body follows on the next line. It sends `window` again
  as it reads, and `cancel` to leave.
- The Runtime answers with `response`, which carries the `status` and
  `headers`, and with `end`. The body arrives between them in binary messages,
  each after its four-byte stream number.
- On graceful shutdown the Runtime ends each open stream before closing
  the socket with status `1001` (going away).

Every durable command requires a caller-retained key. Generate one key
per intent with at least 128 random bits (for example, `crypto/rand.Text()`
in Go) and keep it with the original input and scope. Use 22 to 128 ASCII
letters, digits, underscores or hyphens. Pass it through
`CommandOptions.IdempotencyKey` or `params._command.key` on the wire. A
successful unary command or run admission returns `state: "done"`, the
original `receipt` and the typed `value`. A Run can still fail after
admission. The Go and TypeScript clients verify the scope, method,
and key before exposing the value. An invalid acknowledgement leaves the
outcome unresolved. Member order and insignificant whitespace are immaterial
to JSON command identity. Array order, number spelling, omitted members,
explicit null and explicit false remain significant. Reuse the exact
confirmed request, including answers in the submitted order.

`commands.get` reads the key under the same authority. It accepts
`includeResult: false` for metadata alone and `waitMs` up to the negotiated
limit. A missing record cannot exclude a delayed request. To abandon an
undispatched request use `commands.retire` with the target in `params.key`
and a separate command key. Dispatch and retirement are mutually exclusive.
Replaying a successful retirement returns its original evidence.
Once the reply expires, only the occupied key survives cleanup. Lookup
reports `expired` and a late submission cannot repeat the write.
For installed commands, Runtime records that it sent the command, and the
installation owns how the command ended. The receipt names the installation,
release, contribution, contract reference and digest captured before dispatch.
`commands.get` asks the installation, in whichever release it now runs, and
records its answer. It never sends the command again. A command can end in three
ways:

- `state: "done"` with the provider's result.
- `state: "failed"` with `failure.code: "plugin_refused"`. The command had no
  effect. The provider's own code and message are carried by `failure.plugin`.
- `state: "failed"` with `failure.code: "outcome_unknown"`. The command was
  interrupted or its plugin was removed, and nobody can tell anymore whether it
  took effect.

The command stays `unconfirmed` while the installation cannot answer, for
example while it is disabled. It never prevents an update or removal of the
plugin. A recorded end stays final. A later read can report
`result_unavailable` when the provider no longer holds the matching body.
Another plugin cannot look up or retire a delegated key. The host
can recover a departed component's decision without its result, diagnostics or
private references.
Check `body.state` before consuming `decision`. A redacted or expired body
can leave only the receipt and outcome available. The command replay deadline
limits dispatch. A caller can still query the original store afterwards.
For commands that dispatch external work, `params._command.waitMs` bounds
observation after admission. A zero budget lets the caller leave after
the durable reservation. A live dispatch returns `pending` with its receipt.
Check the original key before concluding whether any effect occurred. A request
blocked before admission has no accepted receipt.

`POST /content` receives the bytes, `Idempotency-Key`, `Flame-Purpose`,
`Flame-SHA256`, media type and length. The optional `Flame-Filename` is
a percent-encoded file name. Runtime verifies the sender's digest before
committing the upload and receipt together. An empty body has the same
identity as a nil or zero-length slice in Go.
The same key binds RPC and content commands. A contended upload can return
HTTP 503 with `command_processing` and no claim about registration. Look up
the original key. A conflicting intent and a retired key both return 409
with distinct codes. A successful delivery, replay and same-principal lookup
identify the same resources in `receipt.refs`, even without a result body.
`GET /content/{ref}` rechecks authority before cache validators or a
single byte range. Go callers pass the complete `protocol.Content` to
`ReadContent` so both bindings verify the bytes against the original reference.
Runtime checks staged bytes against the stored digest before using them,
including for attachments and private review data. Staging expires
independently of receipt retention.
Runtime checks the persisted deadlines at startup and wakes for the
next expiry even when no further uploads arrive. Cleanup leaves command
evidence and content retained by other owners intact.
Replaying an expired upload returns `content_gone`. Use
`commands.get` with the original key to confirm the decision and see the
expired body state. A new upload requires a new intent.

A build refuses a database whose tables have another definition than its own and
names the file. The shape of every stored document is part of that definition.
The backend of a plugin does the same with its own database and logs why it
stopped. Stop the old process and preserve its directory. Start with a fresh
isolated Runtime home and matching clients and plugin builds. Resolve unconfirmed work
against its original store before switching. Never copy its journal into a
new store. The [SDK revision](../sdk/go/protocol/version.generated.go) is the only
accepted RPC revision. Build all generated contracts and the distribution
together. The archive, trajectory and installed contribution descriptors have
independent identities. Never reinterpret an old artifact as a new format.

## Run commands and strict request identity

- Discover the store and capabilities before submitting commands. Preserve the
  exact request, caller metadata, idempotency key, and store namespace. The
  [client SDKs](../docs/reference/consumers.md#first-party-clients-and-sdk-releases)
  own retry and acknowledgement recovery.
- `runs.start` accepts ordered input and a `target`. Use `kind: "new"`
  with an `opening` to create the Session and admit the root together.
  For `kind: "existing"` use the Session ID, history ID and
  `current.start.condition` from the same observed Session info.
  Use only allowed actions.
  A Run with a retained Start command can carry `openingKeyDigest` beside
  `openingItemId`. For a public command the digest is the lowercase hexadecimal
  SHA-256 of the UTF-8 bytes of `start:` concatenated with the idempotency key.
  A window can match its pending row before the reply arrives. Confirm admission
  with the receipt. Forks and restored copies have no claim to that command.
- A positive `maxModelCalls` bounds every model call made for the tree, also
  by its Tools. Responding keeps the original budget. A call whose answer was
  lost consumes a slot. A call proved unexecuted frees it.
  For a bounded Run, each interaction request shows the remaining calls at
  preparation time, including the request itself. This snapshot reserves
  no calls. It is refreshed after compaction and stays out of conversation
  history. Runtime enforces the limit when each call starts.
- `sessions.compact` replaces the conversation of an idle Session with a summary.
  It takes the condition of a start and an optional `direction` that says what
  the summary keeps or leaves out. The answer names the Run that writes it. That
  Run carries `compaction`, takes no input and no steer, and ends with its
  summary. Stop it like any other. The next Run starts from the summary alone.
  Unless the summary completes, the conversation stays as it was.
  `nothing_to_compact` means that nothing was said since the last summary.
- `runs.steer` takes the active root, its steer condition and the input.
  Retain the returned `userItemId`. The `inputs` of a Session view are what
  was accepted and is not in the history. `inputs.get` reads one input at any
  time and distinguishes pending, applied and unapplied. Check `observation`
  separately for model inclusion. Each admission stores the original input
  once for the lifetime of its Run. At dispatch the model request identifies
  those inputs in mailbox order, including after a restart. The transcript
  records when each input applied. An attachment reference reads from the
  original input before and after publication. Until the Item appears,
  `items.get` reports `item_not_committed` without reading the input body.
  Each attachment is read by its block position. A damaged image prevents
  reading the complete input but leaves its other attachments available.
  Removing the Run retires that input while the command key still identifies
  the original decision.
- The `requests` of a Session view are everything that its waiting root needs,
  across the whole Run tree. They share `rootRunId` and `answer.condition`.
  Answer all of them in one `runs.respond` with that root and condition.
  Include any new input in the same command. The result reports each
  resolution and whether the Run is resuming, stopping or finished.
  `requests.list` orders open requests by creation time, then Item ID.
  If a waiting Run ends without an answer, its question leaves the request
  list. The canceled Item retains the withdrawal time and cause in
  `body.resolution`, including `cancel` for a stop and `superseded` for
  lost execution state. This evidence survives export and restore.
- Start, Steer, Respond and Cancel are unary admissions. After a lost reply,
  inspect `commands.get` under the original scope, method and key. The
  receipt references the original `Session`, `History`, `Run` and any input
  `Item`, even without a result body. Compare both Session and history IDs
  on every `sessions.watch` opening before following the admitted Run.
  The receipt belongs to the committed admission, even if the caller stops
  waiting. A receipt can survive removal of the work it originally identified.
- `runs.cancel` takes the targeted Run and its current cancel condition. An
  accepted stop follows its Run until the Run has ended, through a pause, an
  answer or a restart. A later stop of the same Run joins it. `waitMs` bounds
  how long the reply waits for the end. A waiting `commands.get` and a replay
  can see the acceptance while the original caller is still waiting.
  `alreadyEnded` carries the outcome,
  which is only `canceled` when the stop won. `requested` means that the Run
  is still ending: follow it, or repeat the key to wait again.
- `goals.start` compares `slotVersion` and requires the observed `GoalTarget`
  in `replace` when replacing a Goal. Subsequent Goal commands target its
  ID and version under the same history. `Goal.actions` reports transitions
  allowed by the observed Goal state. The command rechecks authority and
  the Goal's author when needed. A stopped Goal without an attached Run
  can be cleared independently of its author. Plan edits compare the Plan version.
- The `author` of a Goal or Plan version names an installation, contribution
  and contract digest. Another release of that installation continues the
  work. Another installation never takes over a Goal. The selected provider
  writes the next Plan version, whoever wrote the last one.

Use the machine-readable contract for request shapes and limits. Transport
problems are separate from operation failures. For recovery, use structured
error data and the original command identity. See
[protocol and bindings](docs/ARCHITECTURE.md#protocol-and-bindings).

## Managed credentials

`providers.list` reports saved configurations and known provider roles. A null
`profile` means the Runtime could not obtain an active implementation for that
provider. Saved configuration remains visible and can be disabled or cleared.
`models.list` reports `plugin_unavailable` for such a provider. An unknown
identifier instead has no matching provider and is invalid for model lookup.

Each request uses the selected plugin release's limits, capabilities and
prices and the connection saved at dispatch. This also applies after a wait
or restart. A release change between preparation and dispatch stops that
request with `model_unavailable`, as does a disabled provider or missing
required key. A cold resume that cannot load the plugin leaves the answer
pending so the user can retry after restoring it. Completed calls keep their
original charges.

Provider and MCP credential edits accept `set` with a value, `clear` without
one, or `reference` with a grant ID. Reads expose state only.

A local operator may provision `runtime/managed-secrets.json` under the
Runtime home. Only a private regular file in the trusted data directory
is read at startup. It contains a JSON array of grants. Keep it outside
source control. Each grant contains a unique declaration `id`, a nonempty
`value` and exactly one `recipient`. Every recipient includes the selected
`installationId`.

| Recipient   | Additional fields                                                                                                        |
| ----------- | ------------------------------------------------------------------------------------------------------------------------ |
| Provider    | `release`, `provider`, `contributionId` and the exact normalized `baseUrl` when an override is used                      |
| MCP HTTP    | `server` name, exact `url` and case-insensitive `header` name, including `authorization`                                 |
| MCP process | `server` name, `executableId`, `executableVersion`, ordered `args`, optional `workspaceId` and case-sensitive `variable` |

A provider key is handed to installed code, so its grant names the `release`
it trusts. `distribution` accepts whichever release the distribution supplies
to that installation, including after a product update. An exact digest
accepts those bytes alone. Selecting a package from any other source refuses
a `distribution` grant.

For MCP, use the selected connector installation. The value goes to the named
endpoint or process and never to the connector, so its release is not part of
the grant. A process still requires the host executable grant. Reference a grant with
`{"op":"reference","secretId":"provider-key"}` in a provider credential or
MCP slot. Ordinary plugin settings do not accept handles. No read exposes
the identifier or value. Storage keeps the handle and rebinds it at startup.
Rotate the value with the same recipient and restart the Runtime. A missing
or mismatched grant cannot authenticate or fall through to the launch
configuration. Replace or explicitly clear the affected slot before reusing it.

## Read history and evidence

`sessions.list` returns cards ordered by favorite, descending
`lastActivityAt` and descending Session ID. Activity starts at creation
and follows committed work in the tree. Title edits and pinning leave
activity unchanged. Each card carries the favorite flag and its version in
`preferences`. Its `defaults` include their own version and any model
or call limit the user has selected for future Runs in this Session.
Each card distinguishes current activity, open requests and child failure.
Its optional `lastRoot` carries the last settled root's ID, admission ordinal,
outcome and whether the Session inherited that turn. A fork starts with
no activity of its own. Copying a failure keeps the evidence without
reporting another incident. Archives name the last inherited root in
`session.inheritedThrough`. Rollback keeps only the retained prefix.

Continue with `next` and the original filters. A moved row can disappear
from a continuation.
Rollback and replacement issue a new preference version, so a conversation
whose last activity moves back does not appear twice. Rollback keeps the
favorite choice and replacement takes it from the archive.
Refresh from the first page to include new or reordered Sessions.

`sessions.get` returns the same card with the current state and annotation count.
A new Session accepts a `model` in `sessions.create` or in the `opening`
of `runs.start`. It is admitted and committed with the Session. The composer
only keeps a choice locally while a draft has no Session. Forks inherit
the source defaults and their destination contains location and title only.
`sessions.setDefaults` compares `card.defaults.version` and changes the overrides
for new roots. Omit `model` or `maxModelCalls` to preserve that override.
Explicit null clears it. A per-Run choice stays with that execution tree.
`runs.get` reports the admitted selection once in `run.model`. The sibling
`options` holds the remaining execution settings. A client must not reconstruct
the selected model from current defaults or use a result as a start request.

`sessions.context` estimates what the next message sends to the Session's model,
one size for each kind of content. The history ID, model and conversation come
from the same snapshot. The most recent root interaction that received an answer
supplies the instructions, tools and surrounding context. Its reported input size,
if available, calibrates the estimate. Before the first answer only the conversation
contributes. Runtime compacts on its own at `compactsAt` when a summary makes room.
[Messages with reasoning](../docs/audit/upstream-issues.md#scope-context-of-a-model-that-thinks)
stay during a Run. `window` is absent while it is unknown. The query returns sizes
and never the content.

Read `current.start` and the active root's `actions` with their conditions.
A Goal may wait for an existing manual root. Both Goal activation and root
commit check maintenance, unresolved effects and project availability.
Never infer permission from the absence of an active Run. An empty
`projects.update` is invalid before admission, while an explicit unchanged
field is a valid intent.

`current.unresolved` lists the Tool calls that may have taken effect and that
the user has not checked. An idle Session holding one refuses `runs.start`,
Goal activation, rollback, deletion and replacement by an import with
`effect_unresolved`. Name the calls to the user and send their IDs to
`sessions.acknowledgeEffects` once they are checked. That releases the Session.
The outcome of the calls stays unknown to the user and the model.

A model call that lost its reply has failed for its Run and holds nothing.
`modelCalls.get` keeps the call `unknown`, so check the provider's records
before considering another request. Restart and observation never replay a
request. A request that an adapter proves never left the client has no record.

`runs.get.localCallsUsed` counts the model calls admitted in this store for
the Run. `activeMs` sums elapsed work recorded at each pause or finish. Waiting
for an answer and time offline add nothing. Archive restore keeps historical
usage and active time. It imports no provider charges. Read `usage.report` for
the local accounting ledger.

`sessions.setFavorite` takes `sessionId`, the observed card’s `preferences.version`
as `version` and the desired `favorite` boolean. The preference and command receipt
commit together. A stale version fails with `version_conflict`. The choice
is included in a Session archive.

`sessions.snapshot` reads at one point all that a client shows of a Session:
`info`, the newest page of `items` and the complete `requests`. A page also has
the complete `runs` trees of its items and the accepted `inputs` that are not
in the history. The first page adds older items that can still change. Use the
Session and history IDs from `info.card.session`. Continue `items.next` with
`items.list` in descending order and the original `includeChildren` choice.
`itemLimit` and `itemBytes` bound a page.

For new items in the same history, set `items.list`'s `afterOrdinal` to the
decimal ordinal of the last item already read. Either order returns only items
with larger ordinals. Keep the same bound on every page. Use `sessions.watch`
to follow revisions to earlier items.

To follow one turn, pass its `rootRunId` to `sessions.snapshot` or
`sessions.watch`. History, queued inputs and previews then cover that Run
and, by default, its descendants. Pass `includeChildren: false` for the root's
own items and previews. Continue the cursor with that root as `items.list`'s
`runId` and the same `includeChildren`. The Session's `info`, active and last
Run trees and open requests stay current. Items needed to answer a request
can appear outside the selected history.

`sessions.watch` acknowledges with the same view and then sends what changes.
A change has the complete `info` and `requests` and every item, Run and input
that is new or was revised. History grows until a reset. Pages and changes
use the same order as the snapshot. Items have descending decimal ordinals,
Runs have ascending decimal ordinals in local admission order, and inputs
follow acceptance sequence. Each position identifies one record throughout
the history. `runs.list` returns Runs in reverse admission order. Timestamps
can repeat or move backwards. Archive Runs follow admission order, with each
tree together and parents before children. Each root contains its ordered
model messages. Concatenate them in that order to recover the conversation.
Each applied input lives on its user Item. Only steers that never reached an
Item appear in `unappliedInputs`. Delivery sequences order both groups together.
The Item array follows recording order. Restore and fork assign new local
positions in those orders and start a new revision history for each Item.
A revision replaces the record in place. An input ends when its item enters
the history. Earlier pages join the same way and the watch keeps them current.
Applying a change again has no effect. A watch may coalesce several commits.
After a lost stream open a new watch, which starts with the newest page. A
`reset` ends the observation: read a changed history anew and discard a deleted
one. Treat malformed changes and foreign Session IDs as protocol failures.
Leaving the stream leaves execution running.

Optional `preview` deltas and `previewEnd` events describe assistant text
and streamed tool output in flight. A text preview is a contiguous prefix
of the first answer block when that block is text. Other blocks arrive
with the committed Item, even when the provider streams them interleaved.
Track UTF-8 byte offsets separately for each `previewId` and channel.
Freeze on a gap and replace the preview with the committed Item.
Pass `previews: false` to omit them.

Mutable catalog cursors retain the first page's ordered range of IDs. Each
continuation rechecks membership, visibility and current values. Follow
`next` even on an empty page. IDs sort in ascending order unless the
catalog has its own ordering. A trajectory cursor keeps the original evidence
snapshot for its history. While the cursor is valid, clients can replay it
after a Runtime restart or change the page size without shifting the next row.
Repeated reads by the same caller in the same history share identical unread
blocks. Only new blocks count against the staging limit. Requests that need
more space return `quota_exceeded` until space becomes available.

Omit unused IDs in catalog filters. An explicit empty resource ID is
invalid and cannot remove a filter or broaden a subscription.

`runtime.watch` accepts 1 to 32 distinct topics. Subscribe before
reading the corresponding projection. Refetch affected topics after
invalidation, resync or reconnect. A topic never advances Session history.
Moving a Session invalidates both previous and current project or workspace
membership. An observer that only matched the old binding receives no object
reference. OpenRPC's `x-flame-invalidationTopics` on `runtime.watch` lists the
same committed change sources used by delivery. Replaying a receipt alone
does not imply another change. `plugins` concerns installations, `bindings`
concerns candidate and selection changes, and each domain publishes its own
catalog changes. A contribution subscription stays bound to its captured
installation, release and contribution. Runtime rechecks that endpoint
when the installation changes, even without a component.
After a model calls a command Tool, Runtime invalidates the backend's
contributions even if the outcome is unknown. Query Tools do not invalidate
contributions.
A backend can read through its bound providers. A change to their data or
to the binding invalidates the consumer's own contribution topics. For
example, editing a chart invalidates research views that read its revision.
Unrelated component events do not revoke it. `mcp` concerns the servers that the
user connected, and `backends` the programs of enabled plugins.
A backend that stops being reachable, or becomes reachable after it turned a
call away, also invalidates the catalogs that resolve one of its roles, such
as `models`. Whatever changes `tools.list` invalidates `tools`: the Tools that
a plugin or an MCP server offers, turning a Tool on or off, and the workflow or
skill sources that supply built-in tools.
Listing the tools queries skill discovery without recording a Run capture. Changes to approval
rules and the authority those rules describe invalidate `policy`. A feedback
role change leaves the Item evidence digest,
recorded annotations, history and trajectory unchanged. Components discover
the active role for new feedback separately.
A contribution watch requires the exact selected, enabled source. Retaining
a release for a previous receipt does not grant a live subscription.
Session, shell and catalog observers also lose access when their use ends.
A shell log failure ends byte delivery. Only the process owner can confirm
exit, and release waits for the output reader to finish.

After acknowledgement, `stream.error` ends any of the four streams. Honor
`reconnect` and `failure.retryAfterMs` when reopening an observation.
On loss of access, discard the protected projection. An interrupted plugin
command is resolved through `commands.get` using its original key.

`usage.report` reads a half-open time range. Filter by project, Session, Run,
provider, or provider/model pair. Filtering and grouping use the model named
in the answer, falling back to the requested model when none is reported.
Use `groupBy` to select dimensions. `use` separates the conversation,
background work and plugins. Daily buckets follow the requested time zone
across changes of offset. Decimal strings preserve token counts and charges.
`reported` and `priced` say how many calls the tokens and the cost cover.
A continuation keeps the observation time and rejects changes to the selected
calls, including the settlement or withdrawal of an open call.

The record of a model call survives transcript rewrites, without what it sent
and received. Copying or restoring a Session preserves historical
usage for context without charging again. A Run's `contextTokens` is the input
size of its last interaction that reported usage, in request order. A later
call with no usage leaves that size unchanged. A completed automation keeps the
recorded destination of its original admission even if that Run later leaves
the transcript.

`models.role` reads one `utility` or `embedding` selection. `models.setRole`
requires its current version and an explicit `model`. Use a provider/model
pair to replace it or `null` to clear it. Each selection advances its own
version in the transaction that commits the command receipt. Re-read after a
`version_conflict` before deciding whether to submit a new command.

`trajectory.list` pages durable evidence by source and identity. It joins
Run, Item, and model evidence without maintaining another history store. The
cursor belongs to the Session and descendant filter. A Session timeline includes
child Runs. A `runId` selects just that Run unless `includeChildren` is true.
Use the trajectory export for a consistent document across source records. An annotation
binds the evidence digest, author and selected provider independently.
`feedback.record` appends an independent observation by default. Set `ifAbsent`
for a first edit or `supersedesId` to replace a specific observation. Both
conditions use the same author, provider and subject across releases of an
installed contribution. The first edit also matches the position, so a comment
on a text span does not block a rating of the whole reply. A competing save
fails with `source_changed` at commit. A settled Item
carries an `evidenceDigest` independent of current bindings. Select the
authorized source separately through `bindings.roles`. A vote advances the annotation ledger and
`info.annotationCount` without changing the Item or its evidence digest.

`trajectory.list` with `kind: "modelCall"` lists the model calls of a Session or
a Run. `modelCalls.get` reads one of them with references to what it sent and
received. An `unknown` call is an observation of uncertainty. Its timestamps
yield neither a provider throughput nor a proved provider completion. A
reported zero, absent usage, and unknown cost are distinct. The usage of a Run,
a Goal and a report adds up these calls.

Runtime estimates the current request independently of earlier usage reports.
It tries to shorten older history as the context fills. A protected
message can use the available window. If the final input, including plugin
changes, exceeds the selected model's capacity, the Run fails with
`model_input_too_large` before that request reaches the provider. Shorten
the message or select a model with a larger input window.

A completed model call records the exchange and its usage. A conversation
Run can still fail with `incomplete_output` when the final candidate has only
reasoning or whitespace, or ends at a length or content filter boundary.
Keep any visible partial output. Do not infer success from token counts or
retry the exchange automatically. A visible refusal and a successful direct
tool result are valid replies.

An assistant Item with `state: failed` retains the incomplete text of an
interrupted exchange. Its state describes that Item. Read the Run's
`outcome.kind` for the terminal reason, including `canceled` when a stop
won. A canceled Run can also contain previously settled Items.

### Reviewing and changing history

`history.preview` binds the session's history generation, root boundary,
operation and any workspace evidence to a short-lived preview.
For a fork that depends on the source still having the displayed settings,
pass the observed session's `version` as `sourceVersion`. If the source has
changed, the preview fails with `version_conflict`. Omit `sourceVersion`
when the chosen destination stands on its own. Both forms require the
observed `historyId` and bind the source at preview time.
`newTask` requests an isolated fork for a new task. The source is the Git
checkout containing the Session directory. Review the whole checkout,
including changes outside that directory. The parent Session stays in its
original directory. The worktree proposal names the `source` checkout, its
`plannedRoot` and the Session-scoped `patch` content. Confirm the enclosing
history preview. Only a committed fork creates the task. Ordinary forks
follow the reviewed destination.
`history.fork` remaps retained identities and returns the mapping as content.
`history.rollback` accepts one of the reviewed scopes (`history`, `files`
or `historyAndFiles`). A files-only change leaves the transcript intact.
History changes require an idle session. Resolve any waiting request or
cancel its Run before previewing a change. For a rollback that removes
history, the preview's `openingItemId` identifies the first discarded
opening, if any. Until the draft expires, the original command receipt
recovers that same draft even after a restart. Its files have purpose
`attachment`. The original caller can submit their `ref` and `sha256`
directly as input until the draft's `expiresAt`. The draft and files
share the staging lifetime (`limits.stagingMs`). Deleting or replacing
the session revokes them together.

Read the operation state via `history.operation`. A restored input is
never sent automatically. While a rollback is `restoring`, the session
takes no other work. It always ends as `committed` or `failed`.

Each root Run owns its execution log. Removing a Run through rollback
or replacement also removes that log. If recovery must abandon a Run,
it discards only that execution's log and checkpoint. Earlier Runs in
the same Session keep their evidence.

`history.export` freezes an idle session and returns a content reference.
The `archive` format (`flame.session`) contains the complete continuation
graph. It retains item-specific fields, proposals, citations and usage evidence
needed by the original owners. A Plan keeps its
recorded author, which the destination need not have installed. Portable model
messages omit private reasoning text without changing the local conversation,
message positions or tool exchanges. Export rejects opaque reasoning state and
messages with no remaining portable part. Import rejects private reasoning.
Run `activeMs` and `contextTokens` carry execution measurements. A Run with
`compaction` is a summary that the user asked for. An Item can carry its
closed question `fields` and `asker`, Plan `proposal`, block-indexed `citations` or a
`compaction`. A compaction names the number of original messages covered
by its summary and carries any required `replay` messages. The archive retains
the original messages at each Run boundary. A rollback or fork never applies
a summary created after that boundary. The selected
[Trajectory renderer](../plugins/trajectory/README.md) uses that graph for
Markdown. The `trajectory` format is evidence for inspection only. Its timeline
orders entries by timestamp and ID. The source arrays keep admission order for
Runs and recording order for Items and model calls. The last admitted root
sets `throughRunId` even if the clock moves back. The export admits
up to 100,000 source records and 64 MiB of stored input. Oversize exports
produce no partial document.

The `revision` of both documents is the Protocol version of the Runtime that
wrote them. An archive is readable when it satisfies the current contract. One
that does not is `archive_revision` when another version wrote it, otherwise
`archive_invalid`.

Stage archive bytes as `restore` content. `history.previewRestore` verifies
the digest, archive, destination workspace and identity constraints.
Creating requires free identities. Replacing requires the current session
key. Confirm that exact review with `history.restore`. Restored sessions
retain archive IDs and receive a new local history generation. Refresh the
view and discard previous conditions after a rewrite. Content produced for
a review, export, fork or rollback follows its owner's lifetime. Command
lookup and replay recheck access before disclosing the body. Retaining
a receipt alone never keeps removed content readable.

## Workspace and installed Tools

Tool producers declare structured output explicitly. A JSON string, a JSON
null and an object that describes a media block all stay structured. Text
stays text even when it contains JSON. In an archive, `items[].invocation.output`
holds either `details` (the JSON value) or `content` (Scope content blocks).
An empty output (`{}`) records a call that returned no content. Omission
means there was no recorded result. The live result blocks and references
are rebuilt from that output. An optional `invocation.offload` identifies
one blob of complete text. With `modelOnly` set, the text belongs to the
model conversation and the recorded result stays visible.

A command records its output page separately from the text sent to the model. For `glob` and `grep`, the
recorded `SearchResult.complete` says whether the search finished.
`total` counts the matches found, including those beyond the display limit.
It is a lower bound when the search skipped files or stopped early.

A result keeps the pictures and files that its Tool returned. Clients read it as
text, image and attachment blocks. A model gets the PNG, JPEG, WebP and PDF
content that it can read, and for everything else the type, name and size. So a
screenshot does not keep a model that only reads text from going on. An
attachment of the user is refused instead, because the user can remove it or
choose another model. MCP links to resources become text.

### Approvals

`policy.get` returns the Runtime default and its policy table.
`policy.setMode` changes the default for all clients. `safe` requests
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

`policy.effective` reports the effective mode. With the `plan`
capability, `policy.setPlanMode` takes `sessionId` and `enabled`.
An idle session can enter read-only Plan before any steps exist. Manual
exit removes the restriction without accepting a proposal, editing the
steps or starting work. Agent-initiated exit still requires approval of
the current revision. Skipping review keeps Plan mode active and leaves the
proposal undecided. In a session whose Plan no provider can write, the agent
asks the user directly instead. Every exit resumes the latest Runtime default.
Both policy commands compare the version of the state they change. Refresh
the default and effective mode on the `policy` topic of `runtime.watch`.

An approval Request points at its tool Item. Inspect `options.proposal` for
the tool, arguments, digest, risk and effects. Respect `allowed` and
`editableFields`. Each entry is a literal top-level field name. Only existing
scalar values under those fields can change. Preserve all keys, array
positions and other fields, including the path for `read` or `edit` and the
declared tools for `run_script`. Submit the complete replacement object.
To change arguments or remember a decision, call
`requests.preview` with the Request condition, decision and any edited
`arguments` or selected `rememberId`. Review the returned proposal and rule
before including the exact `preview` in the answer. A denial can include
a reason.

A question is answered with `values`, one for each of its `fields` in their
order, or as a whole with the decision `decline`. Each field says which
`kind` of answer it takes, its `format` and bounds, whether it is `required` and
what is `proposed`. Runtime refuses an answer that does not meet them, and the
question stays open. A question with an `asker` comes from an MCP server. Its
`message` goes with all of the fields. Without any field it asks for consent, and
the decision `answer` with no values gives it.

Commit the reviewed set through `runs.respond`. A Resolution identifies
the decision and who settled it. Use that evidence for attribution. A
failed tool invocation alone does not establish a user denial.

The `body.arguments` of a tool Item keep the original proposal. When the owner
approved a revision, `body.editedArguments` supplies the complete replacement,
which is what ran. Archives keep both fields on the same Item. For a built-in
`edit` or `apply_patch`, use the reviewed version to show the lines and the
settled result to identify which files changed. A failed or denied call
contributes no changes to the turn.

Before changing an existing file, use `read` directly in the same session.
Shell output, search results and script reads grant no editing authority.
Changing a file consumes its read. A rejected patch or a hunk that leaves
the bytes unchanged preserves the original read. Replacing or compacting the
session context discards its reads.

After a successful revised edit, the model receives a notice to verify
the file before quoting it. The notice omits the replacement text and
leaves the recorded tool result intact.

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

A Run with available Skills includes a bounded directory of names and
descriptions alongside the deferred Tools. The model can call
`load_skill` by name and `read_skill_resource` by the referenced
path directly. Use `search_tools` to discover `list_skills` for the full
directory. All three readers use the same selected
sources. Only an explicit read puts instructions or resource content in
the conversation. A user message that names a Skill as `/name` asks the model
to load it. Runtime records the message as it was written.

A waiting Run keeps the selected source of each name. Recovery opens only
those libraries and installed releases. A replacement directory at the same
path cannot supply the old selection. An edit inside the original library
remains visible to a later read.

Treat the ID returned by `skills.discover` as opaque. A detail request
uses that ID and version to read the selected document. If its source or
contents changed, list the directory again before requesting the new version.

### Files and Git

Directory pages list folders first and sort names case-insensitively, breaking
ties by exact name. Continue against the same directory revision. Recursive and
glob matches use relative path order. Name queries rank regular files and an
empty query returns suggestions. A catalog cursor resumes after the last
inspected path even if it was deleted. A regular file's opaque `version` binds
its resolved path and filesystem metadata. A read also returns `sha256` for
the entire source, including when it serves only a range.

`files.read` in text mode serves whole lines. Use `firstLine` for a fixed
start or `fromEnd` for a tail, optionally with `lineCount`. To open a
particular line, use `focus: { line, before }` instead. Lines start at one.
If the source fits the byte limit, the entire file is served. Otherwise
Runtime keeps up to `before` preceding lines (default zero), the requested
line and as many following lines as fit. A missing line is invalid.
If the requested line alone exceeds the limit the window is truncated,
with empty text and no line numbers. The default is 1 MiB, capped at 8 MiB.

`workspaces.resolve` accepts a `locator` with kind `default`, `hostPath` for
an absolute host path, or `root` with a previously authorized `rootId` and an
optional relative path. Use `repository` with a `rootId` to bind the Git
checkout containing that directory, even if only a subdirectory has been
opened. Directory read grants cannot resolve ancestors. Resolution never
creates a directory. Keep the returned `id` as the binding. A new occupant
at the same path has a different identity.
`workspaces.list` orders bound directories by the most recent committed
Session activity. Filter by `projectId` or look up a specific `workspaceId`.

`sessions.create` and new Run targets use `workspaceId`. Omitting it selects
the authorized default. `sessions.update` compares the opaque `version` from
the original Session. Null `workspaceId` detaches a directory and null
`projectId` clears project membership. A detached Session needs a workspace
before execution. History, a Goal or pending work locks the binding. A title
change on its own remains available.

A Run keeps the directory identity captured by its Session. A file Tool can
continue to use an open directory handle after a rename. Before starting a
shell or giving a plugin a workspace path, Runtime checks that the path still
names the captured directory. An isolated Run binds its private copy separately.
These checks cannot pin a pathname while another process opens it.

`files.search` matches literal text in file names or contents. It ignores case
by Unicode simple folding unless `caseSensitive` is set. Content matches give
the first occurrence per line in one-based Unicode code point columns with an
exclusive end. Keep the query and filters unchanged across pages. Pass
the match's path and version to `files.read` to open that occurrence.
A regular file has the same version through a selected directory link
and its resolved directory.

Workspace content search opens candidate files as needed under one captured
root. Its `remainingPaths` coverage counts uninspected catalog paths, including
tracked paths whose current existence has yet to be checked. A file or folder
that cannot be opened counts as skipped and does not stop a search or a listing
of the files beside it.

`workspaces.checkout` names the same revision as a comparison of all
changes in the selected directory. It can report local work even when
the patch exceeds the display limits. Staging a change and reversing
it on disk still counts as local work.

The one-million-row limit applies to the files selected for a rows
response. A large change outside that selection does not prevent
review of another file. File and byte limits still apply to the
comparison as a whole.

A comparison names an untracked repository inside the working tree by its
folder, with the diff reason `repository`. Its files belong to that repository.
A handoff of a task worktree still refuses it, because no patch can carry it.

Task worktrees bind Git writes and receipts to the captured checkout and exact command key.
Handoff requires a current preview of the clean destination and the patch.
`tasks.previewHandoff` names that checkout by `task.sourceId`, `target.head`
and, unless detached, `target.branch`. A change of branch at the same commit
invalidates the review. Tracking a remote is independent of local staging.
The response lists `files` in Git order. Each entry has its
path, previous path on rename, kind, line counts and patch `fragments`.
Concatenating the fragments in order yields the exact reviewed patch,
including Git binary patches. The 512 KiB limit applies to that patch.
An interrupted write settles before the next start serves requests.
To confirm an interrupted handoff, Runtime compares one Git index snapshot
with both the reviewed tree and the tracked files. If new work conflicts,
Runtime preserves it and records a refusal for the original command.
See [Task worktrees](../plugins/task-worktrees/README.md) and
[workspace ownership](docs/ARCHITECTURE.md#composition-and-lifecycle).

History rollback restores the captured opening input, even in a plain
directory. File checkpoints require a Git worktree that does not overlap
checkpoint storage. If the worktree disappears, Runtime refuses file rollback
and leaves the files untouched.

A file rollback retains its intent until the receipt commits. The intent and
checkpoints belong to the captured workspace ID. Startup finishes a retained
intent before admitting affected writes. If the directory was replaced or a
file now differs from both the reviewed and target versions, the rollback ends
as `failed` and preserves the new work. Keyed retries read their original
results, including after a later history change.

### Shell output

A command started in the background or transferred there after the foreground
deadline returns its shell ID and the first available output page. A running
foreground command stays private until Runtime returns a retained handle.
The model can continue at `next_offset` with `read_shell_output`.
Each model request lists the Session's retained shell IDs and titles alongside
its current Goal and Plan. This list stays out of conversation history and
compaction summaries. Releasing a log removes it from the next request.

Subscribe to the `shells` topic of `runtime.watch` before calling
`shells.list`. Refresh the affected catalog on invalidation or resync.
Use `shells.watch` with the owning Session, shell ID and optional byte
offset to observe one log. The first data page is sent even at a live
tail. Decode `data.bytes` as base64 and keep a decoder per channel.
Continue through `hasMore`, even after process exit. Resume from the last
consumed `data.next` after an interruption. Exit completes the log. Leaving a stream
has no effect on the process or other readers.

Use independent command keys for `shells.stop` and `shells.release`.
Stopping takes only the Shell key. The process owner records the actual exit.
Release requires the shell version observed after exit and successful
cleanup. Handles end with the serving Runtime. Recorded Tool Items
remain in history.

### Instructions and installed packages

A Run keeps the instructions it started with. They come from the distribution,
the Project, the environment and every plugin that contributes standing text to
`flame.run-context.v2`, such as [AGENTS.md documents](../plugins/agentdocs/README.md).
When a contributor refuses, no Run starts and the user reads its reason
(`plugin_refused`).

`skills.library` reads the host-managed files. Their IDs identify a name
in a captured library. `skills.setState` requires the current content and
directory version and a different destination state. Proposal review and
discovery use their own author contracts. `propose_skill` requires an available
proposal author. A new proposal captures that contribution and the file preimage.
Only the installation that recorded a proposal can settle it, in whichever
release it runs.

`plugins.release` returns immutable declarations, including each operation's
audience. Its `omissions` name the parts of the package that Flame leaves out.
Read `plugins.contract` under the current caller for callability and effective
budgets. A cached declaration conveys no execution authority.

`bindings.roles` returns the saved `choice`, `availability`, execution
`resolved` source and exact `candidates`. Each `bindings.compositions`
member carries the same information about its choice, preserving order.
The choice records installation ID, contribution ID and accepted contract
digest. Only an available choice has a resolved source. Clearing a role yields
`unselected`. Missing, disabled and incompatible choices remain visible.
An unresolved member prevents execution of the whole ordered composition.

Submit the observed version and exact candidate sources to `bindings.choose`
or `bindings.compose`. The editor version also covers the candidates, so
a changed release invalidates a stale form without rewriting user intent.
To execute, capture the current resolved source. A different installation
cannot inherit a missing choice by advertising a matching contribution.

Installed Tools, role providers and component exports come from enabled
releases. An admitted call retains its exact route and release. Plugin
business effects and receipts belong to their backend. Runtime owns launch
grants, Tool approval and execution evidence. See [portable packages](../plugins/README.md),
[Tool authority](../docs/decisions/tool-identity-and-policy-ownership.md) and
[MCP configuration](../plugins/mcp/README.md).

An MCP server can ask the user for input while it works on a call. Runtime
turns its form into a question of the Run that made the call. The call stays
open until the answer, also across the approval of other steps, and its server
gets the accepted values, or that the user declined. A server of an earlier
protocol does not say which call asks. Runtime refuses its request when calls of
several Runs could have sent it, so a question never shows in the wrong session.
An open call lives in the connection. When Runtime, the connection or the Run
ends first, the call ends unfinished and may have taken effect in part. Runtime
asks for no secrets and opens no address on behalf of a server, and it never
repeats a call on the server's request for load shedding.

`mcp.resources` lists what an enabled server offers to read, and `mcp.readResource`
reads one resource. The server decides the length of a list, so pass the returned
`next` as `from` to go on. Templates follow the last resource. `server_refused`
carries the error that the server answered with. `server_unavailable` means that it
gave no answer.

Use separate command keys for `host.openRealm`, `host.acquire` and
`host.seal`. Keep the issued realm credential private. Frame control calls
to `POST /frame` use that credential as a bearer token and name the
`protocol` that `host.openRealm` returned. A client built from another Frame
release is refused. Delegated component requests carry
`Flame-Realm-Credential` and the acquired `Flame-Use`. Resolve a lost reply
of `host.openRealm` or `host.seal` with its original key. `host.acquire`
names the `command` that the page's Frame Runtime issued for it. Do not
repeat an acquisition that failed: Frame withdraws its command, and with it
a Use whose reply was lost. Sealing ends access to that realm. A sealed page
still proves each exit itself. Set `documentDestroyed` only while the
browser discards the document, which ends everything it ran at once. A
stopping Runtime waits a few seconds for the exits of open pages. A page
that stays silent counts as destroyed. An acquired component cannot retarget
its captured source. `host.acquire` returns the Use and its effective
context after parent restrictions. Observe `runtime.describe` on that Use to
discover its method set.
Workspace resources are combined at declaration time and authorized from
the installed release. An acquisition cannot request additional grants.
See [component scopes and resources](../sdk/typescript/component/README.md#choose-a-placement).
The host records the installation, exact release, component and issued
`contextDigest`. This digest binds the delegated source chain to its business
target, including file versions and session history. Document, realm, Use
and connection IDs do not change the client’s business identity on reload.
For a previous use, an owner can pass that `component` and
`includeResult: false` to `commands.get` for evidence only. This grants
neither execution nor access to a component result. If the credential
cannot be recovered, seal that realm before restarting it.

`plugins.retention` lists each execution and Use still protecting installed
content. A row is `closing` once Frame has asked that Realm for its exit. An
execution can remain `closing` after its last Use exits. When the Realm can no
longer be observed, its obligations remain
`unconfirmed` until Frame records exit evidence. A retained row grants no
access to a component or its former context.

See [managed credentials](#managed-credentials) for provider updates.
The provider's `endpoint` describes
how its URL is supplied. When present, `endpointPolicy` supplies its
additional restrictions. Absence leaves the provider's base rules in force.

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
