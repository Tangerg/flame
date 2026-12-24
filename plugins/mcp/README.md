# MCP settings

Use the `mcp-servers` settings entry to add, edit, import and test external
servers. The selected Connector owns its directory and sign-in attempts.
Runtime owns launch grants, secrets, live connections and Tool approval rules.
Installed package backends keep their own Frame bindings.

## Configure a server

- Arguments are ordered. Environment variables and HTTP headers are
  name/value sets. Leave masked values untouched to keep them. Editing a
  set replaces it, and removal is explicit.
- [Managed credentials](../../runtime/README.md#managed-credentials) bind
  to the connector installation, server name and exact transport recipient.
  The connector receives an opaque launch grant. A revoked reference can
  still be cleared or replaced.
- Set the handshake timeout in positive whole seconds within the
  [protocol limit](component/timeout.ts). Leave it blank or omit `timeout`
  from imported JSON for an unbounded handshake. Tool calls have separate
  lifetimes.
- Test opens a temporary session and discovers Tools. Changing or canceling
  the draft cancels the probe. A pending probe blocks writes to the server.
- Import applies entries in order. Reopening the view between writes
  preserves the next entry. An unresolved write must settle before another
  change to that server. Reconcile with the original key. A failed refresh
  leaves the accepted write intact.
- Tool visibility and auto-approval share the server's write exclusion.
  Changing either leaves the configuration draft alone. Closing settings
  keeps drafts for this source. Retiring it clears secrets.

## Directory and recovery

A directory change carries the exact server name, expected revision, launch
grant and settings. The `external-servers` backend commits the definition,
new revision and command receipt together in `external-servers.db`. The grant
belongs to one installation and server. Runtime retains the original request
and uses that receipt to settle launch material. An accepted disable or
removal withdraws the Tools even if acknowledgement is delayed. An update of
the Connector keeps its directory: the new release settles requests and
sign-ins that an earlier release left open. Uninstalling it ends them.

Switching Connectors changes the active directory after selection commits.
Disabling the selected Connector withdraws external Tools. Reselecting the
original Connector restores its directory.

## Sign in and observe

An eligible OAuth challenge can offer interactive sign-in. If a configured
Authorization header is rejected, correct the configuration. Resource denials
and gateway errors retain the refresh grant. An explicit credential rejection
by the token issuer retires it.

1. `mcp.authorize` records the attempt and receipt
   together. Runtime acknowledges its ID before opening the interactive flow.
2. Subscribe to the `mcp` topic with `runtime.watch` and read `mcp.authorization` by
   that ID. Reread pending attempts on invalidation or resync, including
   after a Connector switch.
3. Runtime records the transport outcome and sends it to the original
   Connector. Recovery delivers retained outcomes before unresolved attempts
   are marked unconfirmed.

The current connection remains usable during sign-in for the same recipient.
Runtime switches after the candidate completes its handshake and Tool
discovery. A probe can reuse a token source only for the same Connector,
server, endpoint and headers.
