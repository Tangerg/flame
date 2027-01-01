# MCP settings

Use the `mcp-servers` settings entry to add, edit, import and test external
servers. The selected Connector owns its directory and sign-in attempts.
Runtime owns launch grants, secrets and live connections. The
[Tools page](../tools/README.md) chooses what the agent may do with the Tools
of a connected server. A plugin needs no server: its program is part of the
plugin and is managed on the Plugins page.

## Configure a server

- A server's name and kind of connection are chosen once, when it is added.
- Arguments are ordered and passed exactly as written, an empty one included.
  Environment variables and HTTP headers are name/value sets. A program finds
  its variables beside those of the user's account, such as `PATH`, the home
  directory and the proxies. It sees no other variable of Runtime.
- A stored value is never shown again. Each one stays until it is replaced or
  removed, and only for the exact recipient it was entered for: the same URL,
  or an unchanged launch. The arguments of a saved launch are not shown either,
  so changing a part of it means writing it anew.
- [Managed credentials](../../runtime/README.md#managed-credentials) bind
  to the connector installation, server name and exact transport recipient.
  The connector receives an opaque launch grant. A revoked reference can
  still be cleared or replaced.
- The form takes the handshake timeout in seconds, imported JSON in whole
  milliseconds within the [protocol limit](component/timeout.ts). Without a
  `timeout` it is 30 seconds. Tool calls have separate lifetimes.
- Test opens a temporary session and discovers Tools. Changing or closing the
  form cancels the probe. A pending probe blocks writes to the server. An
  edited connection that still relies on a stored value can only be tested
  once it is saved.
- Import applies entries in order. Reopening the view between writes
  preserves the next entry. An unresolved write must settle before another
  change to that server. Reconcile with the original key. A failed refresh
  leaves the accepted write intact.
- A server action targets the configuration the user saw. While a command
  is running or its outcome is unknown, the server takes no further actions.
  The directory always comes from a read, even after a successful command.
- A directory refresh leaves an open edit on its original version. Review
  applies the edits to the changed server in the form. Saving is a separate
  action. Connection edits can carry over only for the same HTTP URL.
  A saved process hides its arguments, so the form cannot verify its recipient.
  Canceling the form or retiring the source clears the draft.

## Questions of a server

A server can ask the user for input while it works on a call, such as a date or
the consent to a payment. The question stands where the agent's own questions do
and names the server. The call waits for the answer, and the server learns when
the user declines. Keep secrets out of it. A server that wants one has to ask the
user to open a page instead, which Flame refuses. Use a managed credential for
what the server needs. Runtime describes what happens
[when the connection ends first](../../runtime/README.md#instructions-and-installed-packages).

## Resources of a server

The [MCP resources](../mcp-resources/README.md) plugin lets the agent read what a
server offers besides its Tools, such as files and records.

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

A server that can't be used says why in one place, with the one command that
helps: sign in, continue in the browser or reconnect. Only the directory’s
current attempt can offer a sign-in link. Once it finishes, the server’s
current connection problem determines the next action.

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
