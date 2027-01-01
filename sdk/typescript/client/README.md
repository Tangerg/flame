# TypeScript Runtime client

Use one `@flame/runtime-client` client per connection. Discover capabilities
before issuing commands and close the client when its owner retires.

The browser host uses `connectComponentClient` with a live Use. Pass that
client and the returned `host.acquire` context to `componentRuntime`. Only
the projected runtime and matching local interactions go to the component.
The connection, control methods and command journal stay with their owner.
See [component scopes](../component/README.md#choose-a-placement).

```ts
import {
  createFlameClient,
  createHttpTransport,
  type FlameClient,
  type ServerCapabilities,
} from "@flame/runtime-client";

export async function withRuntime<T>(
  baseUrl: string,
  localToken: string,
  run: (client: FlameClient) => Promise<T>,
) {
  let capabilities: ServerCapabilities | undefined;
  const client = createFlameClient(createHttpTransport({ baseUrl, localToken }), {
    capabilities: () => capabilities,
  });
  try {
    capabilities = await client.runtime.describe();
    return await run(client);
  } finally {
    await client.close();
  }
}
```

A browser window opens one `createStreamSocket(baseUrl)` and passes it as
`streams` to every transport it creates, those of its components included.
Otherwise each open stream takes one of the browser's six connections, and the
next request waits. Close the socket with its clients when the host changes.
A disconnected socket can reconnect, but a closed socket cannot reopen.

Use the [public API](src/index.ts) for typed calls. The package also exports
`wire`, `methods`, `validation`, `testing` and `testing/samples/*`. Edit the
Runtime registry, protocol types or original samples and run `make generate`
in the Flame repository to change generated contracts.

HTTP discovery checks `GET /info` before sending credentials. The public build
and revision must match the authenticated reply. Only a complete, valid
reply can bind the connection. A saved scope constrains discovery, including
when the first operation reads content. Supply a capability set only for
the same endpoint and principal that returned it.

## Read and observe

A watch or plugin call captures its request when you make the call.
You can reuse the input object while opening the stream. The SDK checks the
acknowledgement, notifications and refusals against the dispatched request.

- Catalogs return `items`. On a cursor query, pass `next` back as `cursor`
  until `next` is absent, even when a page is empty. Keep the query and
  filters unchanged. If the server reports `cursor_invalid`, discard the
  partial result and start a new query. A changed directory invalidates
  the continuation of its listing.
  Await a query for its first page, or iterate it to follow the captured
  continuation. Editing a returned page's `next` cannot redirect iteration.
  Returning `false` from an `autoPagingEach` visitor stops on the current
  page without reserving another request.
- To open a line with `files.read`, use `mode: "text"` and
  `focus: { line: n, before: 200 }`. Use `firstLine` for a fixed start
  instead. Pass the returned `version` to continue on the same file.
- Use `client.queryJSON(method, params, { signal })` for unary evidence that
  must preserve numeric lexemes, wide integers and absent fields. Read and
  write exact values with `parseJSON` and `stringifyJSON` from `@frame/sdk/json`.
  Typed numeric fields refuse inexact conversions. Use `compareRuntimeInstants`
  to order Runtime timestamps without losing fractional precision.
- Keep a visual diff's baseline, patch, manifest, truncation and budget
  together. An empty truncated manifest can mean no complete file fit.
- `runtime.watch({ topics }, signal)` returns `result` and `events`.
  Omit unused scope IDs from topics and list filters. An explicit empty
  ID is invalid. Identical topic requests can share a connection. Subscribe before reading
  the catalog. Refresh affected projections on invalidation, resync and
  reconnect. Abort or return the iterator to unsubscribe.
- `sessions.list` returns the favorite flag and its version in `card.preferences`.
  Pass that version to `sessions.setFavorite` when the user acts on the card.
  `card.lastRoot` describes the most recently settled root, including inherited
  history. Use `latestSessionOutcome(card)` to report work done in this Session.
  It returns nothing during active work or when the last result was inherited.
  Store its decimal `ordinal` for read markers scoped to this Runtime store.
  Rollback preserves the retained ordinals. Restoring an archive assigns new ones.
- Use the displayed Session's ID and history ID for `history.preview`. For a fork
  that depends on the current source settings, also pass `card.session.version`
  as `sourceVersion`. Pass that review to `history.fork`.
- `sessions.watch({ sessionId }, signal)` returns the Session view as `result`
  and its changes as `events`. `applySessionChange(view, event.change)` returns
  the next view and `withEarlierHistory(view, ...pages)` adds consecutive
  `items.list` pages in the default newest-first cursor order. The view orders
  Runs by ascending decimal `ordinal` within a history. `runs.list` returns the
  most recently admitted first. Use `client.maximumPageSize` for the largest
  page advertised by the supplied capabilities. Without them, leave the size to Runtime. Treat views, pages and
  changes as immutable because unchanged records and arrays are shared.
  For a single turn, pass `rootRunId` to `sessions.snapshot` or `sessions.watch`.
  It scopes history, queued inputs and previews. Continue with that `runId` and
  the same `includeChildren` in `items.list`. Session information, active and
  last Run trees and open requests still describe the whole Session.
  The client checks the Session and history of every Item, Run and request
  before delivering a snapshot, page or change. A mismatch raises
  `RpcProtocolError`.
  Open a new watch after a lost stream or a `historyChanged` reset. Clear the
  view on deletion or loss of access.
- To read only newer Items, pass the last Item's decimal `ordinal` as
  `afterOrdinal` to `items.list` in the same history. The bound applies in
  either order. Use `sessions.watch` for changes to earlier Items.
- A transport sends each event as the `params` of a `<method>.event`
  notification. For example, `sessions.watch.event` carries exactly one of
  `change`, `reset`, `preview` or `previewEnd`. The generated event types
  narrow on the populated member.
- A `stream.error` frame rejects iteration with `RpcStreamError`. Honor
  `reconnect` and `data.retryAfterMs` for observations. Resolve an interrupted
  plugin command by its original key.
- Cache `plugins.release` by release identity for immutable declarations.
  Use `plugins.contract` for current callability and budgets under the caller.
- `models.role({ role })` returns a versioned selection. Supply that version
  to `models.setRole` even when clearing the choice with `model: null`.
- `shells.watch({sessionId, shellId, offset}, signal)` acknowledges the
  process and byte position. Decode each `data.bytes` as Base64 and use a
  streaming decoder per channel. A first data page is sent even at the
  live tail. Resume at `data.next` after an interruption. Only `exit`
  completes the byte stream. Stop and release are separate commands.
  Release needs the version observed after exit.

## Send a command once

Capture the returned mutation handle. A fresh invocation normally creates a
new command. Use `handle.retry()` to retry that exact input and key. Explicit
keys require at least 128 random bits in 22–128 ASCII letters, digits,
underscores or hyphens. HTTP metadata must round-trip exactly. A local
staging failure can throw synchronously.

`createMutationSettler().settle(open, options)` observes a command factory.
Use `onCommand` to retain the handle. A deadline must be a positive whole
number of milliseconds within the platform timer range. Timeout, cancellation
after dispatch and a refused replay without a recorded outcome leave the
original delivery unconfirmed. A consumer that receives an observation owns
closing it.

Use `client.commands.get({ key })` on the original connection to read the
receipt. Set `includeResult` to false for metadata or use `waitMs` for a bounded
wait. A lookup can return `absent` before a late delivery reaches Runtime.
`client.commands.retire({ key })` uses its own journal entry to prevent a
future dispatch only where Runtime can prove no dispatch has occurred.

`readItemBody(client, item.body, signal)` resolves and validates a deferred
body with the same projection as an inline item. It leaves excerpts, media and
structured tool output on demand. For a tool body, use
`readToolResult(client, body, signal)` to read its structured output after
checking any application limits on `body.resultRef`. The same helper accepts
an `items.results` record and reads its `content` when stored out of line.
It never parses ordinary text blocks as structured output. Pictures and files
that a tool returned are blocks of `body.result`. For a declared built-in
result, `decodeToolResult("SearchResult", value)` checks the wire contract
before projecting numbers. A search with `complete: false` can only report a
lower bound, even when no paths remain in its queue.

In a Session archive each root Run carries its own `messages` in order.
A user Item carries its input and delivery. Only accepted steers without
an Item appear in `unappliedInputs`. Array order preserves the transcript.
Local Item ordinals and revisions stay in the store. A tool Item keeps its original and
approved arguments in `body` and its result in `invocation.output`.
Omission of `output` means there is no recorded result.
An empty `output` object means the Tool returned no content. Other outputs
hold `details` (any JSON value, including null and strings) or `content`
(Scope text and media blocks).

When a plugin has recorded the invocation IDs supplied by Runtime,
`client.items.resultOrigins({ invocationIds, includeChildren })` returns
`origins` keyed by ID. Each entry identifies the original Session, history,
Item and Tool. Only successful calls still present in the requested scope
appear. A fork does not acquire the source Session's results.
Use `matchesPluginTool(tool, source, name)` to check a recorded result
against the installation, release and declared Tool name of its reader.

Use `client.content.stage(upload, signal)` and
`client.content.read(ref, signal)` after discovery. The SDK reserves an upload key
before dispatch. A repeat with the exact bytes, purpose, media type and name
first checks the original receipt. `client.content.pending()` lists unresolved
identities. Preserve the original bytes outside the journal. The transport checks the scope, revision
and digest on the response. Downloading a reference is subject to expiry
even when its receipt remains readable.
A verified HTTP refusal with `recorded: true` settles the command. An
unrecorded refusal only describes the current attempt. A processing timeout
or a missing acknowledgement keeps the original key pending.

## Control approvals and Plan mode

`approval.getMode()` supplies the shared default and the available gates,
including `review` for Auto-review. Use `approval.setMode({ mode, version })`
with the default policy version. Read `approval.getSessionMode(sessionId)`
for the effective mode. Send its version in
`approval.setPlanMode({ sessionId, enabled, version })` for an idle Session.
Refresh both on the `policy` topic. Leaving Plan does not approve the saved
plan.

`runs.start`, `runs.steer` and `runs.respond` acknowledge admissions.
Observe progress with `sessions.watch`. Track delivery and model observation
by user Item ID through `inputs.get`. The `requests` of the view are the
current answer batch and carry its condition. Preview argument edits and
remembered rules with `requests.preview` before responding.

On a tool Item, `body.editedArguments` holds the complete replacement approved
by the owner, when present. It is what ran. Keep `body.arguments` for the
original proposal. Only a successful result confirms a file change.

## Installed providers

`readConfiguredModelCatalog(client, signal)` collects enabled models from
configured providers and reports discovery failures by provider. Each new
page can contact the provider again. The client and its workbench projection
expose `maximumPageSize` so full catalog reads can use the largest advertised
page while still following the cursor through empty pages.

`plugins.setManagement` updates the installation's startup policy.
Plugin installation changes, `backends.restart` and `bindings.choose` accept
an optional `AbortSignal` after the request. Closing the owner cancels its
wait. A command already committed keeps its original receipt.
`bindings.roles` and `bindings.compositions` expose the saved `choice` and
currently `resolved` source. Send exact candidates and the observed version
to `bindings.choose` or `bindings.compose`. Use `resolved` for new work.
A null result leaves the saved choice visible for review. Check `availability`
and refresh the binding after invalidation. Preserve the original source
and command identity for retries.

## Recover after disconnection

Recovery handles expose display data separately from the request used for
recovery. Editing a plugin binding cannot retarget its receipt lookup.
A pending history review exposes its intent and key. Its original preview
stays in the journal. The review kind determines which confirmation to send.

Supply `mutationStorage` to retain unresolved work across client replacement.
Discovery selects the Runtime store's idempotency namespace. Reconnect to the
original store and recover using the original metadata. The client refuses
dispatch when it cannot reserve the command. Invalid records remain available
for inspection. Keep the original deployment and journal together until
outstanding work settles. The replay deadline limits new delivery. Lookup
continues against the original scope afterwards. `MutationLookupError.evidence`
carries the accepted decision or observation when available. A recorded refusal
can carry its receipt on the error. Use `commands.subscribePending` to refresh
lists after reservations and settlements.

| Command                                     | Recovery                                                                                                                                                                                                                                                                                                                 |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Ordinary Runtime command                    | Find the identity in `runtime.pendingCommands()`. Supply the original input to `runtime.retryCommand(method, identity, params)`. The journal keeps a fingerprint of that input.                                                                                                                                          |
| Start, Respond or Steer                     | Read `runs.recoverCommands()`. Check `observation.type`. Apply a `recorded` receipt before calling `observation.acknowledge()`. Keep `notRecorded` and `unknown` unresolved.                                                                                                                                             |
| First input in a new Session                | Use `runs.pendingStarts()` even when no Session is selected. Recover the original `runs.start` with its captured opening and input.                                                                                                                                                                                      |
| History                                     | Use `history.pendingForks(sessionId)`, `pendingRollbacks(sessionId)` and `pendingRestores(target)`. Show the original generation and destination before calling `recover()`. A new preview never replaces a captured confirmation. For a composer handoff, call `acknowledge()` only once its draft is safely available. |
| Installed component from an earlier context | The host uses `componentCommands.pending()` and the selected entry's `check()` to see redacted evidence. Only final evidence offers acknowledgement.                                                                                                                                                                     |
| Response feedback                           | After reopening the same component and session, pass the original key and request to `feedback.retry(key, request)`. The journal must still hold this exact command.                                                                                                                                                     |
| Task handoff or release                     | Use `retry()` on the entry in `tasks.pendingCommands()` to send its captured task and any approved digest.                                                                                                                                                                                                               |
| Installed plugin                            | Check `plugins.commands()`. Only a recoverable entry offers `recover()` and `retire()`. Recovery uses the original route and receipt. Retirement requires confirmation of non-dispatch.                                                                                                                                  |

Pass the displayed Run's cancel condition to `runs.cancel`. On reconnect to
the same store, retry the original command with `handle.retry()`. A replacement
client can use `runtime.retryCommand` with the same request and pending identity.
A retry checks for an existing receipt before sending anything again.
If the command was accepted but its Run was removed, the retry settles
with `RunHistoryRemovedError` and leaves no pending Stop.

A watch may publish a Start before its reply. Compare a Run's
`openingKeyDigest` with `await openingKeyDigest(command.idempotencyKey)`
to keep the pending message on the row of its `openingItemId`. Use this match
only for display. Wait for the command result or recover its receipt before
acknowledging it.

For a recorded Run command, `observation.admission` names the original
Session, history, Run and optional user Item. Check both `sessionId` and
`historyId` before following the Run. Its status is `retired` when Runtime
accepted the command and its history was later removed. A retry that needs
the original result then raises `RunHistoryRemovedError` with that admission
and receipt. Never send it again or attach it to a replacement Run.

Use `plugins.call` for a query and `plugins.invoke` for a command. Both
accept the captured source, operation, target and input in one request.
`plugins.queryStream` consumes query chunks and decodes the final output.
For an authored intent use `plugins.command(intent, input, prepare, decode)`
or `plugins.stream(intent, input, prepare, consume, decode)`. Preparation
binds the target before dispatch. Two requests to the same binding can
represent distinct actions. Match them with `matchesIntent(intent)`.
Use `plugins.subscribeCommands` with `commandsVersion` to follow journal
changes or `plugins.observeRecovery` for an exact command. Stream recovery
reads the final receipt without replaying chunks.

A `MutationJournalCleanupError` carries the confirmed outcome. Call
`retryCleanup()` to retry local removal without repeating the command.
`onMutationJournalCleanupFailure` receives maintenance errors.

## Transport lifetime

The [HTTP transport](src/transports/http.ts) captures the endpoint, credentials
and limits on creation. Use HTTPS for bearer credentials outside loopback.
`maximumResponseBytes` limits ordinary response bodies, including errors
and binary downloads. The defaults are `RPC_HTTP.maximumMessageBytes` for
documents and `RPC_HTTP.maximumContentBytes` for downloads.
`maximumEventStreamFrameBytes` limits each SSE JSON-RPC envelope, excluding
field prefixes and delimiters. Custom transports mark stream frames with
`TransportMessageMetadata.streamed`.

Cancellation preserves the signal reason as the cause of `RpcCancellationError`.
Await `client.close()` to release streams and join transport and consumer work.
Cleanup errors can still surface during shutdown.
