# Plugin author SDK

`github.com/Tangerg/flame/sdk/go/plugin` supplies Flame's model roles, Tool
authoring, host methods and receipt contracts for installed backends. A backend
is the Frame process unit `backend/<name>`: Runtime starts the packaged
executable and speaks Frame's process wire over stdio. The SDK lives in the
independent `sdk/go` module; its closure contains no Runtime host or private
business implementation.

| Name             | Import                                            | Responsibility                                                |
| ---------------- | ------------------------------------------------- | ------------------------------------------------------------- |
| `plugin`         | `github.com/Tangerg/flame/sdk/go/plugin`          | Model roles, host methods, Tools and receipts                 |
| `backend`        | `github.com/Tangerg/flame/sdk/go/plugin/backend`  | The backend unit, its setup and its process entry             |
| `plugincontract` | `github.com/Tangerg/flame/sdk/go/plugin/contract` | Flame capability composition, scope and value points          |
| `researchartifact` | `github.com/Tangerg/flame/sdk/go/plugin/researchartifact` | Read an accessible Project document revision or retained PDF extraction |
| `pluginsqlite`   | `github.com/Tangerg/flame/sdk/go/plugin/sqlite`   | [Private SQLite command receipts](sqlite/README.md)           |
| `frame`          | `github.com/Tangerg/frame/sdk/go`                 | Typed methods, capabilities, implementations and lifetimes    |
| `framecall`      | `github.com/Tangerg/frame/sdk/go/call`            | Invocation, origin, target and identity-conflict values       |
| `extension`      | `github.com/Tangerg/flame/sdk/go/extension`       | Flame invocation origins and call/installation scope policy   |

TypeScript authors use [`@flame/backend-sdk`](../../typescript/backend/README.md),
which serves the same unit. React components use
[`component-sdk`](../../typescript/component/README.md).

For a static Go capability, declare each unary or streaming method once with
`plugincontract.DeclareMethod`. Group those declarations with
`plugincontract.DeclareCapability`. Callers and handlers share Frame's immutable
schema and wire identity. The service, activation, command and its receipts
remain local to each binding. Use `BindMethod` when implementing a descriptor
published by a different owner.

For a shared descriptor, run `go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk contract NAME`.
The supported names are `model-context`, `model-input`, `model-selection` and
`research-artifact`. Consumers and providers package their own copy of the
same public descriptor. The selected provider retains document bytes and
checks access to the requested Project and revision.

`plugins.contract` describes each operation's audience, callable state and
budget. The host reserves whole contracts or individual methods during
assembly. Call-scoped methods always require their captured host invocation.
A published method describes the wire format. It cannot grant the right to
invoke it, even if a different package republishes the same reference.

## Backend unit

```go
func main() { backend.Main("notes", run) }

func run(ctx context.Context, data string) error {
	store, err := openStore(ctx, filepath.Join(data, "notes.db"))
	if err != nil {
		return err
	}
	defer store.Close()
	return backend.Serve(ctx, backend.Unit{
		Name:          "notes",
		Contributions: map[string]*plugincontract.Capability{"notes": contracts.Capability},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{"notes": {read, write}},
				Receipts:      pluginsqlite.Receipts(store.db),
			}, nil
		},
	})
}
```

`backend.Main` holds the lease on the absolute data directory Runtime passes in
`PLUGIN_DATA` and cancels on interrupt or termination. The unit name must equal
the declaration's `managedBackends` id, and each contribution ID is the
declaration's contribution ID. `Requirements` declares a requirement slot named
by `RequirementSlot(contribution, requirement)`; its planned providers arrive in
`Setup.Requirements`.

For a trusted backend with a `receiptDatabase` declaration, use
`backend.MainWithReceipts`. Its callback receives the exact database path
under the leased directory. Use the [SQLite command schema](sqlite/README.md)
to let a withdrawn backend attest a committed decision without execution.

Every unit imports `host` and one `runtime.<namespace>` per Runtime method
namespace, and exports `receipts` and `tools` alongside its contributions.
`Setup.Runtime` exposes all methods through a single client. The imports must
come from the backend's own host unit. In an isolated package `Setup.Runtime`,
`Setup.Host` and `Setup.Installation` are empty. Rebuild managed backends
when these imports change. Frame verifies the exact set at startup. A saved
provider choice needs new approval when its contribution contract changes.

`Prepare` runs once per activation and returns an implementation for
every member of every declared contribution. Register cleanup with
`Setup.Lifetime`. `Activate` starts owned background work only after the unit
is served; `Setup.Background` attributes that work to the installation and is
admitted only for a backend that declares a background contribution.

`Unit.Open` prepares the same unit in the calling process and returns the
exports `Serve` would offer Runtime. Tests use it to drive the production unit
without a second host.

## Contracts

`frame.NewTypedMethod[P, R]` declares a method's name, query or command kind and
description once. Frame derives its schemas from the Go types. A query carries
no command identity. A command carries a logical identity within
`frame.MaxCommandIDCharacters`. `ImplementQuery`, `ImplementCommand` and
`ImplementInvocation` bind a handler; `Query` and `Command` call a served
`frame.Service`. Frame validates the original input before the handler runs and
the output before it is sent, so an invalid output remains an unknown outcome.

`plugincontract.NewCapability` groups admitted `frame.Method` values under a
semantic reference, composition and scope. Pass `typed.Method()` for a typed
handler or declare a method directly with `frame.NewMethod`. Descriptors belong
at the publication boundary. A publisher's `main` is
`plugincontract.Publish(define)`, which writes the canonical descriptor that
`plugincontract.ParseCapability` admits. An implementation of a published
contract binds its methods with `plugincontract.BindMethod`, or a whole surface
with `NewMethodSet` and `Bind`, reusing the published identity and validators.
Pipe the descriptor into
`go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out <contracts> --ts <typescript>`
to emit `capability.generated.json`, its Schema and the TypeScript input and
output maps from the same source.

[`memory`](memory/README.md) publishes the Memory contract consumed by Runtime.
`modelprovider`, `hookprovider`, `goalworkflow`, `planworkflow`,
`skilllearning`, `codeintel`, `codemode`, `mcpconnector` and `runmaintenance`
publish the other Runtime roles. The root package publishes the model context,
input, selection and observer roles, Tool proposal, feedback, compaction, Session
title and Session Markdown contracts.

## Outcomes and receipts

Use `frame.RefusalOf(err)` to recognize a definite business refusal. A second
cause leaves the outcome unknown even when one cause is a refusal.
`plugin.Refuse(err, classify)`
checks `frame.RefusalCause` before the owner classifies a failure or maps a
command conflict. An interrupted call or an unclassified
failure, including storage, commit and cancellation errors, leaves the outcome
unknown. Callers never resend a possibly committed command automatically.

When one validation error has both a category and a diagnostic cause, declare
the category with `errkind.New` from `sdk/go/errkind` and return
`category.Wrap(cause)`. A classifier can match the category with `errors.Is`.
Use `errors.Join` for independent failures, such as a write and its cleanup.

The backend owns its business database and command receipts. The same identity
and input return the original outcome; a changed input under that identity is
`frame.ErrConflict`. `EncodeReply` seals a success, a refusal or an
`Unconfirmed` in an immutable `EncodedReply[T]`. It verifies that a successful
value can be read back as `T` before the owner commits the effect. Pass this
reply to SQLite directly. Use `reply.JSON()` for custom storage or
`reply.Decode()` for the typed outcome. `DecodeReply[T]` reads retained bytes
containing exactly one `value`, `failure` or `unconfirmed` through the Frame wire
model. A refusal needs both a code and a string message. Use `framevalue.JSON`
for nullable output. A pointer denotes omission, and a missing required field
cannot become a zero value during replay. An invalid stored reply leaves the
outcome unknown. Preserve the evidence and do not repeat the effect.

Return `&plugin.Unconfirmed{Message: message}` when a remote system answered
without saying whether the write took effect, such as an HTTP 502 for a request
it had received. The command has ended, so its receipt settles. A typed caller
still reads an unknown outcome, while the model reads the message and can check
the remote state. A request nobody answered has not ended. Leave it without a
reply.

`Prepared.Receipts` looks up a command by its original identity, method and
input digest. Return `plugin.Receipt{Reply: reply.Bytes()}` for a retained
outcome and `plugin.Receipt{}` for an admitted command without a reply. Report
`admitted` as false only for a command the backend never admitted. Readers use
`HasReply()` before decoding. [`plugin/sqlite`](sqlite/README.md) implements
both sides against a private SQLite file. Rebuild installed backends with the
current receipt contract when updating Runtime.

## Tools

A Tool is a query or a command. `plugin.NewQueryTool` takes a
`plugin.ToolConfig` and a typed function that changes nothing. Runtime can call
such a Tool from `run_script`, and each call still passes Runtime's ordinary
approval. `plugin.NewCommandTool` takes a `plugin.ToolCommand[P, R]` and needs
`Prepared.Receipts`. Give the Tool a stable `Name`, a short action `Title` for
people and a `Description` whose first line explains when to use it. The model
sees arguments and results in snake_case. Published wire types keep their
camelCase keys. `Prepared.Tools` and `ToolSummary` become the `tools` export.

Return ordinary errors. A refusal rejects the call, and any other error of a
query is a failure whose text the model reads, including a cancellation. After
such an error of a command, its receipt decides how the call ended:

| Receipt                    | Outcome                                    |
| -------------------------- | ------------------------------------------ |
| A result or refusal        | The original result or refusal             |
| An `Unconfirmed`           | A failure with its message                 |
| Never admitted             | A failure with the text of the error       |
| Admitted without a reply   | Unknown, which ends the Run tree as lost   |

Therefore see an external write through once it was sent, and settle it even
when the call was canceled. Runtime reads the receipt after a call whose answer
was lost. The SDK first waits for a call that is still running, so the receipt
states how it ended. `ReadToolReceipt` returns a nil result while the outcome is
unknown, and its error describes the read itself. The receipt query cannot
execute the command.

`Execute` has Frame's typed invocation signature. Use the supplied `P` for the
decision and the invocation's original arguments for the receipt. A model Tool
and a matching Frame command can share the handler, and live and recovered
replies share one model projection. A Tool with a narrower public input maps
that input to its business request at the boundary. An owner-specific reply
decoder can check the retained result before replay.

Both the live reply and a retained `ToolResult` carry the same public `output`
and optional `failureKind`, Scope's `tool.FailureKind` (`rejected` or `failed`).
Success omits the kind. Retain the reported kind and output, even when the
output is empty. A private diagnostic stays with the reporting process. Use
`ToolOutcome` to restore the Scope outcome.

`ToolContextFromContext` returns the captured `SessionID` and the Run's
execution directory in `CWD`, including
an isolated worktree. Use the captured `Project` identity for project data.
A backend granted the original workspace also receives `WorkspaceCWD`. Its
absence leaves that directory undisclosed.

## Host methods

`Setup.Host` serves the host capability. Each call is scoped to the Runtime call
that granted it, so pass the invocation's context; background work uses
`Setup.Background`. The calling owner supplies each exchange's distinct call
ID, admission and budget. No host method retries provider work, and a lost
acknowledgement is not proof that no model work occurred.

- `CallModel` and `StreamModel` run the captured model of the calling operation.
  A valid response observed before an outer failure is kept alongside a
  `ModelFailure`.
- `CallSelectedModel` and `StreamSelectedModel` run an exact `ModelSelection`
  under a `ModelCallBudget`. The request's output reservation must fit the
  budget, and Runtime checks the composed request again before capacity
  admission.
- `CallTextEmbedding` returns vectors with the embedding space the model adapter
  reports. An unconfigured embedding role is the `model_role_unconfigured`
  refusal.
- `ReadDocumentRangeMethod` reads a published Session document in bounded
  ranges.
- `skilllearning` and `codemode` add their conversation, skill and Tool methods.

Runtime enters every host call through the same delivery endpoint as the
Runtime Protocol, so it keeps the caller's invocation and the backend's declared
dependencies. A nested model exchange that reenters a contributor still
preparing its ancestor is refused.

When implementing a model stream, use `ForwardModelStream` with the typed
Frame sender. The sender consumes each delta synchronously. Only a completed
delivery can settle the provider receipt. A failure after the final delta
keeps both the response and the error.

## Model roles

- `ModelSelectionContract` chooses the provider, model and optional reasoning
  effort before a fresh Run or auxiliary capture binds its model. An absent role
  keeps the caller's proposal; a refusal is never replaced by another provider.
- `ModelContextContract` contributes role-free Scope content. Runtime wraps each
  contribution as untrusted reference data after the original request.
  `userMessage` is the caller's latest authored message and `project` is the
  calling Run's Project.
- `ModelInputContract` transforms the complete request in order. Output keeps the
  model, reasoning, Tool definitions and output reservation; `ValidateModelInput`
  checks it.
- `ModelObserverContract` observes a captured model call or stream without
  changing it.
- `ToolProposalContract` may change a Tool call's arguments before approval and
  keeps its ID and name.
- `FeedbackContract` turns an admitted payload into the JSON Runtime retains with
  the command acknowledgement.
- `CompactionContract` supplies the summary format and retention instructions.

Each Run or auxiliary capture freezes the order and bindings of these roles;
recovery uses the captured bindings rather than running a role again.

## Lifecycle hook sources

`plugin/hookprovider` publishes `flame.hooks.v1`. An installed source discovers
ordered `hook.Hook` values and evaluates trusted lifecycle events with private
original receipts. `Discovery.IncludeRepository` is Runtime's trust decision: an
untrusted repository is never read during execution discovery. Runtime owns
repository trust, event delivery, final Tool admission and approval; a command's
`allow` advice cannot override them.

## Model adapters

A model adapter contribution declares `modelProviders` as a path beneath
`io.github.tangerg.flame/` containing its JSON array of supported provider IDs.
Installation advertises a selection role per provider. A credential-bearing
operation requires an explicit selection for that provider. `modelprovider`
captures one immutable client per open receipt; reopening after a restart builds
a fresh handle from that receipt and never rereads credentials.

Profiles and chat handles carry Scope catalog models with explicit pricing
rates. Embedding calls use Scope's typed request and response. A response
may accompany a provider failure. Rebuild the adapter and host together
when the method schemas change. Complete waiting runs on the installation
that captured them before switching to the new contract.

[`model`](../model/README.md) owns the provider/model/reasoning choice shared
with Runtime.
