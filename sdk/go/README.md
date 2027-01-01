# Go SDK

Import `github.com/Tangerg/flame/sdk/go/client` to connect to a running
Runtime over HTTP/SSE. For a plugin process, start with the
[backend unit](plugin/README.md#backend-unit). Both use the protocol and
types in this module. Neither requires linking the Runtime host.

## Connect and discover

```go
package example

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func Discover(ctx context.Context, endpoint, token string) (*protocol.DiscoverResponse, error) {
	c, err := client.Connect(ctx, client.RemoteConfig{Endpoint: endpoint, Token: token})
	if err != nil {
		return nil, err
	}
	response, err := c.Discover(ctx)
	return response, errors.Join(err, c.Close())
}
```

For a long-lived client, reuse the connection and close it on shutdown.
Closing joins active calls and streams. It leaves accepted Runs in Runtime.
Use HTTPS for bearer credentials outside loopback. See the
[remote client](client/README.md) for stream lifetimes, cancellation and
original-command recovery.

## Choose the public contract

| Task                                                        | Package                                                         |
| ----------------------------------------------------------- | --------------------------------------------------------------- |
| Make typed calls or issue a registered unary query as JSON  | `client`, `protocol`                                            |
| Declare a backend, capability, Tool or model role           | [plugin](plugin/README.md), `plugin/backend`, `plugin/contract` |
| Commit a plugin change with its original receipt            | [plugin/sqlite](plugin/sqlite/README.md)                        |
| Keep a Go value as a JSON document in a SQLite column       | `sqljson`                                                       |
| Identify an installed contribution and its invocation scope | `extension`                                                     |
| Present a built-in Tool result or edit a structured answer  | `builtin`, `question`                                           |
| Select a model and its options                              | [model](model/README.md)                                        |
| Walk cursor pages or resolve filesystem identities          | `pagination`, `filesystem`                                      |
| Own the helpers a command starts                            | `procgroup`                                                     |

Frame supplies invocation values in `github.com/Tangerg/frame/sdk/go/call`
and the process wire in `github.com/Tangerg/frame/sdk/go/process`. Use the
Flame backend entry for its Runtime callbacks, host methods and Tool exports.

For a SQLite column, use `sqljson.New[T]` with `Of` and `Into`. If you
also cache the value, `sqljson.Snapshot` gives you the document to store
and the independent value a reader will see. Publish that value only after
the transaction commits.

Use `procgroup.Run(cmd)` for a command whose helpers must end with it.
For an interactive command, call `procgroup.Prepare(cmd)` before `Start`.
Keep the returned stop function and call it after `Wait`, even on success.
Cancellation through `exec.CommandContext` and explicit stops share one
signal and result.

## Plugin lifecycle

Use `ListPlugins` to inspect the selected release and distribution target.
Pass the returned ID to installation filters, including `ListRetention`.
Use `identity.ParseInstallation` for text input. A canonical lowercase,
nonzero UUID with no matches gives an empty page. A malformed ID fails
validation. Schema consumers must apply every `identity.InstallationIDPatterns()`
expression to the same value.
`SetPluginManagement` changes enrollment at the observed installation version.
`ListRoles` and `ListCompositions` expose durable choices and their currently
resolved sources. Submit exact candidates and the observed binding version
to `ChooseRole` or `Compose`. Only a resolved `protocol.Source` identifies
a callable release. Retain it with any pending invocation across restarts.

## Control approvals and Plan mode

Use `GetApprovalMode` to read the Runtime default and gate table. Set
`protocol.ApprovalModeAuto` through `SetApprovalMode` with the observed policy version
for model review of eligible tool calls. Read `GetSessionApprovalMode` for
the effective mode and use its version with `SetPlanMode` for an idle
session. Refresh both on `protocol.TopicPolicy`.

## Preserve evidence across calls

Treat resource IDs as opaque. Use `identity.ValidateSession`,
`identity.ValidateRun` and `identity.ValidateItem` for string fields. Use
`identity.ParseSession`, `identity.ParseRun` and `identity.ParseItem` when
you need the typed ID. The same `identity.MaximumResourceCharacters` limit
applies to both forms.

For a content upload, nil and zero-length data both represent an empty file.
Read with the complete returned `protocol.Content`. Both local and remote
reads report `protocol.ErrContentGone` for an unavailable reference.

- Capture the original request and key before submitting a command. Explicit
  keys must carry at least 128 random bits in 22–128 ASCII letters, digits,
  underscores or hyphens. `crypto/rand.Text()` produces a suitable key.
  Query `GetCommand` on the same scope after a lost acknowledgement.
- Use `protocol.DecodeRequest` or `protocol.InspectWire` for field presence.
  A Go zero value alone cannot tell whether the caller supplied the field.
  `WireMembers` owns the document. Reusing the input buffer cannot
  change the command that `CanonicalDocument` returns. For schema inspection,
  range over `protocol.WireFields(t)` and `protocol.WireEmbeds(t)` to read
  their declarations without sharing mutable slices. Each Go selector must
  address its declared JSON field. Even a field tagged `json:"-"` can shadow
  an embedded one and make the layout ambiguous.
- Use plain string keys for wire maps. Named string types are fine if they
  preserve the member name. Project keys that implement JSON or text codecs
  to strings before crossing the wire so field rules address the same entries
  as the decoded map.
- Handle command failures with the public protocol types.
  `protocol.DecodeRPCFailure` exposes the public problem and recorded outcome.
  Use a registered kind for `protocol.NewFailure` and pass local causes as
  diagnostics. Use `errors.AsType[*protocol.CommandError]` to retain the
  verified `Evidence` of a recorded decision including processing and
  unconfirmed results. Use the typed problem kind or `errors.Is` for control
  flow. Human-readable messages may change.
- To pin or unpin a Session, use the preference version from the card you
  displayed. `ListSessions` and `WatchSession` both carry it in `Preferences.Version`.
- On a Session catalog watch, use `CatalogEvent.SessionID()` to refresh the
  affected Session. The topic repeats the subscription. The event's reference
  can identify one Session even on a watch of the entire catalog. An empty ID
  calls for a refresh of the subscribed scope.
- A card's `LastRoot` carries the ID, ordinal and outcome together. Use
  `LastRootID()` for a command that needs only its ID. An inherited outcome
  belongs to the copied history of a fork.
- Use `Session.Key()` from the displayed view for `PreviewHistory`. When a fork
  depends on the current source settings, also pass that Session's `Version`
  as `SourceVersion`. Confirm the returned preview.
- `WatchSession` returns the Session view and a stream of its changes. Use
  `SessionView.Apply` for each change. Pass earlier `ListItems` pages to
  `SessionView.Extend` in newest-first cursor order. To load a full transcript,
  pass the consecutive pages together. The view keeps Runs in admission order
  and the latest revision of each record. Treat views, pages and changes as immutable
  because unchanged records and slices are shared.
  A changed history needs a new watch. On deletion, discard the view.
- A watch may publish a Run before `StartRun` returns. Match its
  `OpeningKeyDigest` with `identity.OpeningKeyDigest(key)` to display the
  recorded message in place of its local echo. Keep the original command
  until the reply or its receipt confirms admission. After a lost reply,
  `CommandLookup.RunAdmission` identifies the original Session history.
  Only follow the Run in that history.
- `GetModelRole` returns the selection version that `SetModelRole` requires.
  A nil `Model` clears a role and advances the version.
- Set `ListItemsRequest.AfterOrdinal` to the last Item's `Ordinal` to read only
  later Items in that history. Keep the bound when paging in either order.
  Use `WatchSession` for changes to Items already read.
- Follow each page's opaque cursor with the same query and filters, even
  when the page is empty. On `protocol.ErrCursorInvalid`, discard the
  partial result and request the first page again. A `protocol.List[T]`
  is complete.
- To open a line, pass `Focus: &protocol.FileFocus{Line: n, Before: 200}`
  with `Mode: protocol.ReadText`. Use `FirstLine` for a fixed start instead.
  Continue from the actual served coordinates.
- For a visual diff keep the manifest, patch, baseline and truncation from
  the same response.
- Match a Tool by its `ToolID`: `InstallationID` and `Name` for a Tool of a plugin,
  `Server` and `Name` for one of an MCP server. The name that the model calls it
  by can carry a suffix.
  Treat unknown Tool output as opaque. In a Session archive, an
  Tool Item carries its `ArchiveInvocation` on `ArchiveItem.Invocation`.
  A missing `Output` means no result was recorded. Decode a present
  `Output` as Scope's `tool.Output`. Its `Details` can hold any JSON value,
  including a JSON string or null. Its `Content` holds text or media.
  The empty output `{}` records a Tool that returned no content.
- In `builtin.ScriptResult`, each call preserves its argument values and result
  as `jsontext.Value`. Decode them with the called Tool's types. A result of
  `null` reached the script. An absent result did not.
- Answer a question with one `question.Value` for each field, in their order.
  An empty one skips a field that is not required. `question.Accept` checks
  the values as Runtime does. `DecisionDecline` answers none of it.
  An `Asker` names the MCP server that asks. Without fields it asks for consent,
  which `DecisionAnswer` gives with no values.
- Use `ItemBody.EditedArguments` when present in place of the submitted
  `Arguments`: the owner revised the call at approval, and this is what ran.
  Check the outcome and the Tool result before presenting an edit as applied.

## Confined commands

Use `sandbox.RunInPlace` for a command in an existing directory or
`sandbox.New` for an owned copy. Each command gets a temporary home
outside its working files. Call `Workspace.Shutdown` to release the copy.

For a shell with its own process lifecycle, `Confiner.Prepare` returns
the executable, arguments, directory and environment. Call `Command.Close`
when the process group stops or if startup fails. Keeping the output
does not require keeping the command home.

## Develop against the module

Use the toolchain in [go.mod](go.mod). Run `GOWORK=off go test ./...` here.
In the Flame repository run `make generate` after changing a contract owner.
Runtime's registry generates the typed operations. `cmd/flame-sdk` projects
plugin descriptors. Edit the owning declarations and rebuild consumers
together when a contract identity changes.
