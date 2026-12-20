# TypeScript Runtime client

Use one `@flame/runtime-client` client per connection. Discover capabilities
before issuing commands and close the client when its owner retires.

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

Use the [public API](src/index.ts) for typed calls. The package also exports
`wire`, `methods`, `validation`, `testing` and `testing/samples/*`. Edit the
Runtime registry, protocol types or original samples and run `make generate`
in the Flame repository to change generated contracts.

A client without previously negotiated capabilities checks `GET /info` before
authenticated discovery. A saved scope restricts the expected store and cannot
substitute for discovery. Supply a capability set only for the same endpoint
and principal that returned it.

## Read and observe

- Catalogs return `items`. On a cursor query, pass `next` back as `cursor`
  until `next` is absent, even when a page is empty. For directory listings keep the same root, path
  and ignore options. A changed directory invalidates the continuation.
- Use `client.queryJSON(method, params, { signal })` for unary evidence that
  must preserve numeric lexemes, wide integers and absent fields. Read and
  write exact values with `parseJSON` and `stringifyJSON` from `@frame/sdk/json`.
  Typed numeric fields refuse inexact conversions. Use `compareRuntimeInstants`
  to order Runtime timestamps without losing fractional precision.
- Keep a visual diff's baseline, patch, manifest, truncation and budget
  together. An empty truncated manifest can mean no complete file fit.
- `runtimeEvents.subscribe` can share a connection for negotiated topics.
  Each subscriber receives its own event data, including nested resource IDs.
  Filtered events retain their source sequence numbers, so gaps can be
  expected. The client verifies continuity before filtering. File watches
  have dedicated connections. Abort or return the iterator to unsubscribe.
- `sessions.watch({ sessionId, after }, signal)` returns `result` and `events`.
  Omit `after` for a snapshot. Each `change` replaces the bounded window
  atomically and carries its previous cursor. Clear cached data on deletion.
  After a reloadable `reset`, request a fresh baseline.
- `models.role({ role })` returns a versioned selection. Supply that version
  to `models.setRole` even when clearing the choice with `model: null`.
- A Run stream ends at `segment.finished` for **both** the acknowledged
  root Run and Segment. Live previews may be discarded under pressure.
  Keyed redelivery can return just the original acknowledgement. Use
  `runs.subscribe` with the snapshot or Segment replay cursor to observe it.
- `sessions.shells.subscribe({ sessionId, shellId, offset }, signal)` returns
  the log at a byte offset followed by live writes and exit. Iterate `events`
  through the last page even if earlier pages already include `exit`. Decode
  each base64 page into bytes before decoding text across page boundaries.
  Break after one page for a snapshot or use `nextOffset` to reconnect.
  Subscribe to `shells.changed` to refresh the affected session's shell list.

## Send a command once

Capture the returned mutation handle. A fresh invocation normally creates a
new command. Use `handle.retry()` to retry that exact input and key. Explicit
keys must contain 1–255 visible ASCII characters without spaces. HTTP metadata
must round-trip exactly. A local staging failure can throw synchronously.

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

The HTTP transport exposes `stageContent(upload, signal)` and
`readContent(ref, signal)` after discovery. Retain the upload key and the
exact bytes until acknowledgement. The transport checks the scope, revision
and digest on the response. Downloading a reference is subject to expiry
even when its receipt remains readable.

## Control approvals and Plan mode

`approval.getMode()` supplies the shared default and the available gates,
including `review` for Auto-review. `approval.setMode("auto")` changes the
Runtime default. `approval.setPlanMode(sessionId, enabled)` requires the
`plan` capability and an idle session. It acknowledges the change. Read
`approval.getSessionMode(sessionId)` for the effective mode and refresh on
`approvals.changed`. Leaving Plan does not approve the saved plan.

## Recover after disconnection

Supply `mutationStorage` to retain unresolved work across client replacement.
Discovery selects the Runtime store's idempotency namespace. Reconnect to the
original store and recover using the original metadata. The client refuses
dispatch when it cannot reserve the command. Invalid records remain available
for inspection. Keep the original deployment and journal together until
outstanding work settles.

| Command | Recovery |
| --- | --- |
| Ordinary Runtime command | Find the identity in `runtime.pendingCommands()`. Supply the original input to `runtime.retryCommand(method, identity, params)`. The journal keeps a fingerprint of that input. |
| Start, Resume or Steer | Read `runs.recoverCommands()`. Apply a `recorded` acceptance before calling `acknowledge()`. Keep `notRecorded` and `unknown` unresolved. |
| Task handoff or release | Use `retry()` on the entry in `workspaces.tasks.pendingCommands()` to send its captured task and any approved digest. |
| Installed plugin | Check `plugins.commands()`. Only a recoverable entry offers `recover()` and `retire()`. Recovery uses the original route and receipt. Retirement requires confirmation of non-dispatch. |

`plugins.call` and `plugins.stream` take a `PluginCallRoute` and exact JSON
input. Match authored intents with `matchesIntent(intent)`. Two requests to
the same binding can represent distinct actions. Use `plugins.subscribeCommands`
with `commandsVersion` to follow changes or `plugins.observeRecovery` for an
exact key and route. Stream recovery reads the final receipt without replaying
chunks.

A `MutationJournalCleanupError` carries the confirmed outcome. Call
`retryCleanup()` to retry local removal without repeating the command.
`onMutationJournalCleanupFailure` receives maintenance errors.

## Transport lifetime

The [HTTP transport](src/transports/http.ts) captures the endpoint, credentials
and limits on creation. Use HTTPS for bearer credentials outside loopback.
`maximumResponseBytes` limits ordinary response bodies including errors.
`maximumEventStreamFrameBytes` limits each SSE JSON-RPC envelope, excluding
field prefixes and delimiters. Replayable events must carry their matching
SSE IDs. Custom transports mark stream frames with
`TransportMessageMetadata.eventStream`. Its `cursor` is the effective last
event ID, including one inherited from an earlier block. Set `idSet` only
when this block carried a valid ID field, including an explicit reset.

Cancellation preserves the signal reason as the cause of `RpcCancellationError`.
Await `client.close()` to release streams and join transport and consumer work.
Cleanup errors can still surface during shutdown.
