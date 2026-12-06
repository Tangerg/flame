# MCP settings

This installed client component owns server configuration drafts, JSON import,
connection and authorization interaction, and tool visibility and auto-approval
controls. The external connector backend owns its server directory and OAuth
attempts. Runtime owns host credentials, launch permissions, live connections and
tool approval rules. The component calls the public operations that project those
owners.

An explicitly constructed source retains drafts and original command observations
across view closes. An authored draft is the only editable state of its editor;
without one, the editor presents the latest server list observation. An accepted
save clears its submitted draft and refreshes the list.
Source retirement clears secrets and fences new work. Writes
to one exact server identity are blocked while an earlier command is unconfirmed.
Reconciliation observes its original promise and key. A sequential import's
cursor supplies progress and points to the next write. Closing the view between
writes leaves the remaining import ready to submit. Reconciliation is available
once the current write has an uncertain outcome. Accepted writes refresh read
projections without making a failed read appear to undo a successful command.

Escape inside Add or Edit follows the inline Cancel action, discards the draft,
cancels its connection test, and returns focus to the opener. A nested
confirmation handles Escape in its own dialog. Changing the draft also cancels
its connection test. The next test uses the current draft values. A connection
test blocks writes to its resource until the request settles. Editing and Cancel
stay available.

The directory puts user-configured servers before plugin servers. Search, Add,
Import and Refresh stay above the scrolling rows. Filtering by name preserves
open rows and editors. Each row presents its name and connection status on the
same line, with the tool count shown for a connected server. Connection actions
sit inside the disclosure, including for connected servers with zero tools.
Tool controls follow the live connection. An unresolved tool-policy write keeps
its original feedback and recovery action in the disclosure.

Tool visibility and auto-approve writes own one command and feedback key per exact
server, separate from that server's configuration editor, while still locking the
same server resource, including its in-flight connection test. Their progress,
refusal and reconciliation appear in Tools.
Editing or closing the configuration draft leaves them in place, and an accepted
policy write never closes the editor or reports its draft as saved. The editor
shows Saving… only for its own submission. Pending or unconfirmed tool-policy
writes make the editor read-only.

Each tool row is one focus reading unit: its identity, both permission switches,
description and any name-conflict sources. When a switch takes focus, the shared
Panel reveals the whole row if it fits the viewport; an oversized row falls back to
revealing the focused control.

A tool's description and its name-conflict notice share the row's one valid
paragraph; the notice is a block-level phrasing element on its own line rather
than a nested paragraph.

The editor's inline JSON fields, Arguments and Environment for stdio and Headers
for HTTP, keep a three-row minimum and grow or shrink with their wrapped content
in normal page flow through the shared `TextArea autosize` owner, rather than
scrolling inside a fixed three-row box. The JSON import dialog keeps its own
bounded editor: ten rows at large window sizes, capped by its grid area in a
short or zoomed window. It is a direct child of the shared dialog body; the
dialog title supplies the visible task and the textarea retains its accessible
configuration name. A one-line padded minimum keeps editing possible when the
body is shorter. The textarea keeps native internal scrolling and vertical
resizing, and the same element, value and selection survive window resizes.

The `flame.external-mcp.v3` directory change names its target and expected revision once. Its replacement supplies the launch grant and settings. The directory assigns the committed revision.

The server editor accepts a handshake timeout in positive whole seconds. Leave
the field blank or omit `timeout` from imported JSON for an unbounded handshake.
Connection attempts observe parent cancellation, and Tool requests have their
own lifetimes. The connection test opens a temporary session and discovers the
server's Tools.

After a successful JSON import, the unavailable submit action stays focusable
through the shared Button contract. It retains its current keyboard focus without
moving focus back from a later control. The completed batch cannot be submitted
again; editing the source retires its completion through the existing source owner.
The final confirmation replaces the in-progress count; partial and unresolved
imports retain their progress.

While it holds focus, Reconcile original command stays the same button through
the pending original retry. A known outcome, accepted or refused, leaves it disabled
as Original outcome confirmed beside any literal refusal; a repeated unknown keeps
it actionable. Leaving a pending or confirmed button retires its focus projection;
a later completion never reclaims focus. Only an accepted recovery whose original
editor is still mounted closes that editor; an older completion cannot close a
later editor.
Literal command failures use the shared record body so recorded line breaks and
indentation remain readable through refusal and original-command reconciliation.

Failed reads of tools, tool visibility and auto-approve rules name their object
above the publisher's literal explanation. Each failure and its Retry form one
reading unit. Tools and visibility retries reread that pair together; the rules
retry rereads only the rules. While it holds focus, the same recovery button stays
mounted through Loading and becomes Refresh after an accepted read. Leaving a
pending or accepted action resumes the normal read presentation; a later completion
never reclaims focus. A read that is ready on arrival shows no recovery action.

The `mcp-servers` settings intent routes the graphical client's tools shortcut to
the unique installed entry. Missing or ambiguous entries lead to plugin management.

The `external-servers` backend owns the external directory, directory revisions and
interactive authorization attempts. An installation stores them in its private
`external-servers.db`. Runtime issues each launch grant for one installation and server
name. A grant identifies protected process or HTTP transport material and cannot be
redeemed for a different source. A successful directory write commits the submitted
server definition, revision and original command receipt in one Connector
transaction. Runtime retains the exact original invocation before dispatch.
The same private receipt authorizes pending launch material and settles the
public acknowledgement with grant retirement. An accepted disable or removal
withdraws tools even when settlement is delayed. OAuth tokens, environment values, request
headers, tool authorization and execution receipts stay with Runtime.

Runtime admits one versioned entry per exact server name and refuses duplicate
identities, missing revisions or grants, and replies outside the requested
selector before materializing transport grants. Authorization replies must keep
their original identity and coherent pending or terminal times; private SQL
constraints refuse a finish before its start.

The start command records the new attempt and its original receipt atomically.
Runtime acknowledges the attempt ID before it begins the interactive transport.
The `mcp.authorizationAttempts.get` query supplies status by ID, including after
replaying a creation request or switching the selected Connector. Runtime records
the transport outcome before sending it to the original Connector. The Connector
settles the command and its receipt in the same transaction. Runtime then publishes
`mcp.changed` for the affected server. Observers subscribe before reading the
attempt and reread pending attempts on invalidation or resync. Retirement of an
interrupted start uses its original receipt. It returns an existing decision or
records a refusal that also fences later delivery of the original command.
Runtime delivers retained outcomes before the Connector marks still-open
interrupted sign-ins as unconfirmed. The Connector preserves terminal attempts for
the published retention window.

A server that challenges an OAuth-eligible connection can offer interactive
sign-in. A server that rejects a configured Authorization header reports a
configuration failure, so the saved value can be corrected.
Resource access refusals and gateway errors preserve the saved OAuth refresh
grant. An explicit credential rejection from the token issuer retires that grant.
Issuer discovery, client registration and browser interaction use the lifetime of
the explicit sign-in attempt. Connected sessions keep their token source for
normal refreshes after the attempt ends.
A new sign-in preserves the current grant until its replacement commits.
Runtime stores exchange claims separately from issued grants.
A connected server continues serving during sign-in for the same recipient.
The attempt has its own status. Runtime switches the connection after the
candidate completes its handshake and Tool discovery.
A connection probe can reuse the admitted OAuth token source for the same
Connector, server, endpoint and headers. A different recipient requires its
own OAuth authorization.

Runtime commits a Connector choice with the selection acknowledgement before
switching live connections. Repeating the same choice reuses those connections.
Disabling or removing the selected connector withdraws external tools. Installed package
backends retain their own Frame bindings. Selecting the original connector again restores
its directory.
