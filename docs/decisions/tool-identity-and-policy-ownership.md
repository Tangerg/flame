# Tool identity and policy ownership

Runtime keys approval on the exact source authority, subject and scope.
A model label can change and two sources can publish the same Tool name.
Neither a display name nor being offered to the model grants permission.

`tools.list` is the one catalog of every Tool, whatever its source. Whether a
Tool is offered and whether it runs without asking are two decisions: the
switch of the Tool, which Runs that start later follow, and the approval
rules. A Run keeps the Tools it was offered. The names the model calls them by
depend on those Tools alone, so switching another Tool never renames them.

A rule is identified by what it covers: its scope, its Tool with the source
authority, and its subject. A second rule for the same is a conflict. A change
or a removal names the rule and the version that was read, and is refused once
that rule has changed.

The [SDK catalog](../../sdk/go/builtin) defines built-in names and display
metadata. Runtime derives admission policy from the
[Tool reference](../../runtime/internal/domain/run/tool/safety.go).
The external MCP connector owns the server directory and authorization
attempts. Runtime binds transport grants and execution evidence to the source
that obtained them.

A Tool comes from Runtime, from a plugin or from an MCP server that the user
connected. Its reference says which: the installation of the plugin or the name
of the server, and the name the source gave the Tool. Its authority says what
stands behind that reference now, and whoever remembers a Tool keeps both.

- A plugin runs its package's own code, so its authority is the release.
- The authority of an MCP server is its directory, name and connection. The
  connector release that serves the directory is not part of it. Updating the
  connector keeps the server's OAuth session, its approval rules and the Runs
  waiting on its Tools.

Resume and cache comparisons use the same [JSON representation](../../runtime/internal/domain/run/tool/value.go)
for Go inputs, model proposals and restored records. Object keys are
ordered recursively by UTF-16 code units. Duplicate keys are invalid.
Number spellings survive exactly, including identifiers larger than
the integer precision of a floating-point number.

The waiting Tool owns the proposed arguments after hooks and proposals.
An approval can replace the entire object, including with `{}`. Only an
omitted edit keeps the proposal. [Rule preparation](../../runtime/internal/adapter/run/execution/preflight.go)
and execution use the same [decision](../../runtime/internal/domain/run/approval/policy.go)
against that captured call. Recovery delivers committed answers without
creating rules again.

Callbacks and retries retain the admitted source, contract and command
identity. Selecting a new release cannot redirect pending work.
[Run history](../../runtime/docs/ARCHITECTURE.md#execution-and-recovery)
preserves the original evidence. Fresh calls require current admission.
