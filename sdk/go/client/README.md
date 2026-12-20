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

Before sending credentials the client checks the public `GET /info` revision.
Authenticated calls carry that compiled revision in `Flame-Revision`. The client
binds to the scope confirmed by `runtime.describe` for its lifetime, even if
the caller already supplied an intended command scope.

Use `SubscribeSessionShell` with a `protocol.ReadSessionShellRequest` and
`protocol.SubscriptionOptions`. The first page covers the requested byte
offset. Break after a snapshot or keep iterating to follow the command.
Resume an interrupted observation at the last consumed `NextOffset`.
Decode each base64 page separately before joining its bytes. An exit can
precede the last page. Cancel the context if abandoning an unstarted iterator.

A plugin command requires a caller-retained `PluginCallOptions.IdempotencyKey`
for receipt recovery. Plugin queries omit the command identity.
Compose `CallPluginRequest` with a `PluginCallRoute` and the original input
text. Command lookup returns that same division between route and input.
Browser realm, component, and Shell controls take `CallOptions`. Reuse Frame's
original operation ID to recover a lost creation reply, and seal with the
issued realm credential. Use `GetCommand` with the original key to inspect
published evidence. `RetireCommand` takes a `RetireCommandRequest` naming the
target key and separate `CommandOptions` for the retirement.

`StageContent` takes a `protocol.Upload` with scope, key, purpose, media type
and bytes. It computes the digest before dispatch. Preserve the upload across
an unknown acknowledgement. `ReadContent` checks the complete representation
against its length and digest. Both operations are available on the local
Runtime and the HTTP client. A Frame backend has no direct content channel.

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

A Run's acknowledgement binds both its root Run and Segment. The stream
delivers child events independently and completes when the acknowledged pair
publishes its terminal event. A notification matching just one of the two
identities fails observation before delivery. Keyed Start and Resume
redelivery returns the original acknowledgement with a nil event iterator.
Use `SubscribeRun` to open another observation of that Segment.

`WatchRuntimeTopics` reports a resync of the watched topics each time its
subscription opens and then each change on those topics, so a background worker
reacts to committed Runtime changes instead of polling. A failed subscription
reopens with backoff until the context ends.

Backend implementations use `sdk/go/plugin`. Add this client only when
they need a Runtime callback; the backend SDK does not depend on the client.
Run `go test ./sdk/go/client` and the root boundary checks.
