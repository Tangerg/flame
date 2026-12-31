# Remote Go Runtime client

Package `client` consumes Runtime's public protocol over HTTP/SSE. It
contains no host bootstrap, server transport, Domain or Application dependency.
It implements typed methods, stream framing, callback calls and original-command
uncertainty/reconciliation. Runtime's delivery registry generates both these
methods/metadata and the local binding; edit the registry rather than generated
operations.

Import `github.com/Tangerg/flame/sdk/go/client` and use
`sdk/go/protocol` call options, wire values and strict envelope codec.
Native message types come from `github.com/Tangerg/go-sdk/jsonrpc`.
The server's admission and lifecycle handlers
remain private. `client.ErrClosed` describes a closed transport owner;
`runtime.ErrClosed` describes a closed in-process host.

Each HTTP discovery checks the public `GET /info` revision before sending
credentials. Authenticated calls carry that compiled revision in `Flame-Revision`.
The build must match the public response. The client binds to the scope
confirmed by `runtime.describe` for its lifetime, even if the caller already
supplied an intended command scope.

`StageContent` preserves a verified, recorded HTTP refusal as a
`protocol.Failure`. An admission refusal applies only to this delivery:
`client.Dispatched(err)` is false when the Runtime did not take the command of
the failed attempt on. When `errors.Is(err, client.ErrAcknowledgementUnknown)`
holds, look up the original key. A processing timeout does not decide the upload.

Read operation declarations from `GetPluginRelease`. Only `GetPluginContract`
reports current caller access and execution budgets.

Use `WatchShell` with a `protocol.WatchShellRequest`. The acknowledgement
identifies the original shell and starting byte position. Read the first
`Data` page for a snapshot, or follow the stream until `Exit`.
The Go decoder returns raw bytes. Resume an interrupted observation at the
`Next` of the last consumed page. Cancel the context if abandoning an
unstarted iterator. Stop and release use separate command keys. Releasing
requires the current version from `ListShells` after exit.

Build `protocol.CallPluginRequest` with the captured `InvocationTarget`
(source, operation and target) and `Input` as JSON. Both `CallPlugin`
and `StreamPlugin` take `protocol.CommandOptions`. Leave it empty for a
query. Retain a unique `IdempotencyKey` per command. Query `GetCommand`
under the same scope and verify the original operation and source. A stream
can recover its final decision without repeating intermediate chunks.

`OpenRealm`, `AcquireComponent`, `SealRealm` and shell controls are commands.
Give each its own key. Retain the issued realm credential for the lifetime
of that realm. `RetireCommand` takes a `RetireCommandRequest` naming the
target key and separate `CommandOptions` for the retirement.

`StageContent` takes a `protocol.Upload` with scope, key, purpose, media type
and bytes. It computes the digest before dispatch. Preserve the upload across
an unknown acknowledgement. `Upload.Intent` identifies the required bytes
and metadata without persisting the bytes. Check `GetCommand` first on
reconnect. Only a verified absence within the replay period permits a retry
with the original key and matching input.

Pass the complete `protocol.Content` to `ReadContent(ctx, content)`. The local
Runtime and HTTP client check the size and SHA-256 against that reference.
The HTTP client accepts binary responses up to `protocol.MaximumContentBytes`
independently of the JSON-RPC envelope limit. A Frame backend has no direct
content channel.

Typed plugin bindings capture the admitted contract by value. Replacing the
caller's Capability cannot retarget a bound method or its delayed stream.
Point resolution retains that same captured schema across the remote call,
including validation of the returned values.

Closing the client withdraws admission, cancels all admitted calls, and joins
their transport cleanup. Each call owns the request through acknowledgement.
An acknowledged stream owns its response body until it closes, including when
the caller never consumes the iterator. Concurrent close callers join the same
completion.
Caller cancellation preserves its standard context error and its specific cause.
Stopped observations discard buffered frames. Client shutdown reports `ErrClosed`.

`RemoteConfig.MaxMessageBytes` limits each JSON-RPC envelope to that many
bytes, including an envelope delivered over SSE. SSE field prefixes and
delimiters are outside that budget.

HTTP metadata must retain its exact value. Invalid field bytes and surrounding
HTTP whitespace are refused before dispatch, rather than changing a command's
identity or reporting an unknown acknowledgement for a local encoding failure.

`StartRun`, `RespondRun` and `SteerRun` return an admission. Use
`GetCommand` after a lost response. `CommandLookup.Result[T]` verifies
the scope, method and key before decoding the original typed value.
`CommandLookup.RunAdmission` reads the original Session key, Run ID and
any input Item ID even if the result expired. A retired Run can no longer be
followed. Check the original Session key on each new watch because an
import can reuse a Run ID. `WatchSession` acknowledges with
the Session view and then sends its changes. Apply each change with
`SessionView.Apply`. The view orders Runs by ascending decimal `Ordinal` within
a history. `ListRuns` returns the most recently admitted first. Open a new
watch after a lost stream or a changed history.
Before delivering a snapshot, page or change, the client checks that each
Item, Run and request belongs to the same Session and history. A mismatch
returns an error matching `protocol.ErrInvalidResponse`.

Set `RootRunID` on `GetSessionSnapshotRequest` for a snapshot or watch of one
turn's history, queued inputs and previews. Pass it as `RunID` to `ListItems`
with the same `IncludeChildren` for earlier pages. Session information, active
and last Run trees and open requests still describe the whole Session.

The card's optional `LastRoot` keeps the most recently settled root's ID,
ordinal and outcome together. Its `Inherited` flag distinguishes results
copied into a fork from work done in this Session.

`CancelRun` returns the outcome of a Run that ends within `WaitMs`. A reply of
`requested` leaves the stop in force. Follow the Run to its end.

`WatchRuntimeTopics` reports a resync of the watched topics each time its
subscription opens and then each change on those topics, so a background worker
reacts to committed Runtime changes instead of polling. It backs off and opens
the subscription again after it was lost. It reports a failure only when Runtime
did not ask to wait, and stops at a refusal or when the client closes.
Leave optional scope IDs unset to omit the filter. The client checks every
catalog event against the scopes acknowledged when the stream opened.
Each event has one populated variant. HTTP carries the same object under
`params` in a `<method>.event` notification. The caller owns each
acknowledgement and event. An iterator can be
consumed once. Cancel its context or close the client to release an
unstarted stream, including one opened through a Frame import.
A `stream.error` ends any other stream with a `*protocol.StreamError`. A plugin command on an interrupted stream
still requires a receipt lookup.

Backend implementations use `sdk/go/plugin`. Add this client only when
they need a Runtime callback; the backend SDK does not depend on the client.
Run `go test ./sdk/go/client` and the root boundary checks.
