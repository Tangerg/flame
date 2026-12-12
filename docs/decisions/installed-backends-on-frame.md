# Installed backends on Frame's process wire

An installed package's backend is a Frame process unit. Runtime and the backend
speak Frame's process wire on the child's stdio: describe, prepare, activate,
calls in both directions, streamed chunks and close. MCP is the protocol of
third-party servers only. Flame does not carry a second plugin protocol inside
MCP, and a backend has no loopback HTTP endpoint or bearer credential.

## Package

Each `managedBackends` item declares an `id`, a `runtime` (`native` or `node`),
and an `entry` relative to the package root. Native entries are packaged
executables and may take `args`. Node entries are ES modules with a host-owned
launch policy. Inputs bind a `key` in the named backend's environment. A secret
stays with the release that received it.
`mcp.json` is not part of a package. A backend is the Frame unit
`backend/<name>`. Each contribution is one export of its backend, named by the
contribution ID; each requirement is one import slot. The backend binary
declares the same exports, imports and contracts, and Frame refuses a binary
whose description differs from the release.

## Host services

Runtime adds a native unit `host/<backend>` to every release with backends. Its
setup captures the installation, release and backend that the unit serves, so
every service it exports acts for exactly that backend. A backend imports:

- `runtime`: the Runtime Protocol. Its operations are the protocol's methods,
  with the same JSON values; commands carry the idempotency key as the Frame
  command ID and streaming operations are streaming methods. They enter the same
  delivery endpoint as HTTP clients, and a protocol failure that leaves no effect
  is a Frame refusal with the protocol's code.
- `host`: model calls, model streams, embeddings, Session document ranges and
  the skill-learning and code-mode methods. Call-scoped members answer only
  inside the Runtime call that granted them.

An isolated backend receives no host services: Runtime plans both slots without
a provider.

Runtime plans these slots to the backend's own host unit. Requirements keep the
bindings the installation chose, and a backend calls a provider through its
import directly; the provider settles its own commands.

## Calls

A call carries Frame's calling-owner `call.Invocation`. A backend handling a
call relays that invocation on every call it makes for the same work. Background
work runs under an Automatic invocation that targets its own installation, and
only contributions that declare background work may use it. Runtime validates
every invocation that reaches a host service against its own records: the
dispatched command, the Tool call that admitted it, or the background grant.
Frame carries the evidence and grants no authority.

A business refusal is a Frame refusal. Every other handler failure leaves the
outcome unknown.

## Exports Runtime reads

Every backend serves two fixed exports besides its contributions:

- `receipts` returns the retained outcome of a command after its reply was lost.
- `tools` lists the backend's model Tools and calls them. A Tool call carries
  its `ToolContext` in the input and returns Scope's result or classified
  failure. Runtime adapts these into Scope Tools under the installation's
  identity.

## Removed

The MCP plugin binding (`sdk/go/plugin/mcp`, `@flame/backend-sdk/mcp`), callback
HTTP endpoints and credentials, `ProtocolJSON`, setup and activation methods
over MCP, the MCP session pool for installed backends, and Runtime-mediated calls
between installed backends.

## Vocabulary

Installed backends stop being MCP servers in the domain, protocol, storage, web
and CLI in a separate batch. That batch replaces the data directory under the
storage policy in `DEVELOPMENT.md`.
