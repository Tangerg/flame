# Installed backends on Frame's process wire

An installed backend runs as a Frame process unit over child stdio. This lets
Runtime bind both directions of a call to the admitted package and process
lifetime. MCP serves external servers. Installed backends need no loopback
listener or bearer token.

## Authority

The [release declaration](../../plugins/README.md#package-layout) fixes each
backend's exports, requirements and contracts. Frame checks the executable's
description against that release. An installation binds requirements to
providers, each responsible for its own effects and receipts.

Each backend has a dedicated host unit bound to its installation and release.
Runtime methods share the HTTP delivery endpoint. Each public method namespace
has its own Frame import, so descriptor limits and identities apply independently.
For example, `sessions.list` and `shells.list` use `runtime.sessions`.
The SDK binds the imports from this host into one client. The `host` import
grants services such as model calls and document reads within their authorized
lifetime. Isolated backends receive no host bindings.

Backends relay the original invocation for work on a caller's behalf.
Runtime checks it against the admitted Tool, command or declared background
grant. Frame transports that evidence. Only Runtime can validate its authority.

## Lost replies

The Frame command ID carries the idempotency key. A business refusal settles
the command. An unexpected failure leaves its outcome unknown. Only the original
backend's [receipt](../../sdk/go/plugin/README.md#outcomes-and-receipts) can
settle it, so an update waits for unconfirmed commands. The installation's
current release reads every settled receipt.

An operation that changes nothing outside is a query and keeps no receipt. Its
failure is definite. Runtime reads the receipt of a model's write Tool as soon as
its answer is lost, also when the user stops the Run. The call stays unknown only
if the backend admitted it and holds no reply.
