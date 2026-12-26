# Installed backends on Frame's process wire

An installed backend runs as a Frame process unit over child stdio. This lets
Runtime bind both directions of a call to the admitted package and process
lifetime. It needs no loopback listener or bearer token. MCP connects the servers
that a user added.

A plugin has at most one backend, so its installation identifies it. Everything
the plugin contributes starts, fails and is replaced together. Independent
programs belong in separate plugins.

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

## Which process serves a backend

The installed plugins and the user's choices between them decide which backends
run and with which collaborators. Runtime [derives that](../../runtime/internal/application/integration/plugins/graph.go)
from the plugin directory and ends every process that would run with something
else. The next use waits for its successor.

A process whose plugin changed still finishes its calls. A call that never returns
would keep it forever, so a restart by the user ends the calls as well. A query
then fails, and a command reads how it ended from the next process. The plugins
that require this one start again with it.

A Run names the releases it was given and never a process. So a collaborator can
change while the Run works or waits, and a process that ended starts again.
Recovery waits for a release that cannot run now, and ends the Run when one was
disabled or replaced. It never starts a backend that failed. Each attempt would
wake recovery and so repeat forever. The backend's next use starts it.

## Lost replies

The Frame command ID carries the idempotency key. Runtime's record proves only
that a command was sent. The installation owns how it ended, in a
[receipt](../../sdk/go/plugin/README.md#outcomes-and-receipts) that every later
release reads, so an update never waits for a lost answer. A command that the
installation never admitted had no effect. One that it admitted and never
finished ends with an unknown outcome.

An operation that changes nothing outside is a query and keeps no receipt. Its
failure is definite. Runtime reads the receipt of a model's write Tool as soon as
its answer is lost, also when the user stops the Run.
