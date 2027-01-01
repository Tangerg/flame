# Plugin author SDK

`github.com/Tangerg/flame/sdk/go/plugin` supplies Flame's model roles, Tool
authoring, host methods and receipt contracts for installed backends. A plugin
has at most one backend, the Frame process unit `backend`: Runtime starts the
packaged executable and speaks Frame's process wire over stdio. The SDK lives in
the independent `sdk/go` module; its closure contains no Runtime host or private
business implementation.

| Name               | Import                                                    | Responsibility                                                          |
| ------------------ | --------------------------------------------------------- | ----------------------------------------------------------------------- |
| `plugin`           | `github.com/Tangerg/flame/sdk/go/plugin`                  | Model roles, host methods, Tools and receipts                           |
| `backend`          | `github.com/Tangerg/flame/sdk/go/plugin/backend`          | Process entry, backend activation and resource cleanup                  |
| `backendtest`      | `github.com/Tangerg/flame/sdk/go/plugin/backendtest`      | Isolated activations for Go tests                                       |
| `plugincontract`   | `github.com/Tangerg/flame/sdk/go/plugin/contract`         | Flame capability composition, scope and value points                    |
| `process`          | `github.com/Tangerg/flame/sdk/go/plugin/process`          | Backend unit ID, import and export slots, environment variables         |
| `researchartifact` | `github.com/Tangerg/flame/sdk/go/plugin/researchartifact` | Read an accessible Project document revision or retained PDF extraction |
| `pluginstorage`    | `github.com/Tangerg/flame/sdk/go/plugin/sqlite`           | [Commands, receipts and state in a private database](sqlite/README.md)  |
| `frame`            | `github.com/Tangerg/frame/sdk/go`                         | Typed methods, capabilities, implementations and lifetimes              |
| `framecall`        | `github.com/Tangerg/frame/sdk/go/call`                    | Invocation, origin, target and identity-conflict values                 |
| `extension`        | `github.com/Tangerg/flame/sdk/go/extension`               | Flame invocation origins and call/installation scope policy             |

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
The supported names are `model-input`, `model-selection`, `model-provider`, `research-artifact`,
`run-context` and `run-maintenance`. Consumers and providers package their own
copy of the same public descriptor. The selected provider retains document bytes and
checks access to the requested Project and revision.

Use [modelprovider/adapter](modelprovider/adapter) to expose Scope clients.
Pass each published profile and its chat, embedding, discovery and verification
functions to `adapter.NewCatalog`. Publish the catalog IDs with the package
and serve `Catalog.Unit()` from the native backend. Runtime supplies the
connection on each request. A fixed endpoint refuses overrides, a closed
catalog admits only its published model IDs, and an interactive-only profile
excludes automatic work. Omitting verification reports an unsupported check
without making a request. See [Providers](../../../plugins/providers/README.md)
and [Coding Plan](../../../plugins/coding-plan/README.md).

`plugins.contract` describes each operation's audience, callable state and
budget. The host reserves whole contracts or individual methods during
assembly. Call-scoped methods always require their captured host invocation.
A published method describes the wire format. It cannot grant the right to
invoke it, even if a different package republishes the same reference.

## Backend unit

```go
func main() { backend.Main(newUnit) }

func newUnit(data string) (backend.Unit, error) {
	contracts, err := notes.NewContracts()
	if err != nil {
		return backend.Unit{}, err
	}
	return backend.Unit{
		Contributions: map[string]*plugincontract.Capability{"notes": contracts.Capability},
		Prepare: func(ctx context.Context, setup backend.Setup) (backend.Prepared, error) {
			db, err := pluginstorage.Open(ctx, setup, filepath.Join(data, "notes.db"), notesSchema)
			if err != nil {
				return backend.Prepared{}, err
			}
			methods, err := implementNotes(contracts, db)
			if err != nil {
				return backend.Prepared{}, err
			}
			return backend.Prepared{
				Contributions: map[string][]frame.Implementation{"notes": methods},
				Receipts:      pluginstorage.Receipts(db),
			}, nil
		},
	}, nil
}
```

`backend.Main` takes a function that declares the unit. It serves the unit
and holds the lease on the absolute data directory Runtime passes in
`PLUGIN_DATA`, puts the package name from `PLUGIN_NAME` on every log line, and
cancels on interrupt or termination. Each contribution ID is the declaration's
contribution ID. `Requirements` declares a requirement slot named by
`process.RequirementSlot(contribution, requirement)`. Its planned providers
arrive in `Setup.Requirements`.

The process sees the variables of the user's account and its configured inputs.
Start another program with `environment.Account(os.Environ())` from
`github.com/Tangerg/flame/sdk/go/environment`, so that it does not learn the
inputs.

Every unit imports `host` and one `runtime.<namespace>` per Runtime method
namespace, and exports `receipts` and `tools` alongside its contributions.
`Setup.Runtime` exposes all methods through a single client. The imports must
come from the backend's own host unit. In an isolated package `Setup.Runtime`,
`Setup.Host` and `Setup.Installation` are empty. Rebuild the backend when these
imports change. Frame verifies the exact set at startup. A saved
provider choice needs new approval when its contribution contract changes.

`Prepare` runs once per activation and returns an implementation for
every member of every declared contribution. Acquire resources here and
register them with `Setup.Cleanup`. The runner can terminate the process
as soon as the activation acknowledges shutdown, before `Serve` returns.
If registration fails, `Cleanup` releases the resource immediately.
When shutdown interrupts registration, a successful release reports
cancellation. Return the error so the runner can distinguish cancellation
from a failed release.

Both `Prepare` and `Activate` must return within Runtime's
[backend startup deadline](../../../runtime/README.md#backend-startup).
`Activate` starts owned background work only after the unit is served.
`Setup.Background` attributes that work to the installation and is
admitted only for a backend that declares a background contribution.
`Setup.Announce` tells the readers of a contribution that its data changed
outside a command.

`Unit.Open` prepares the same unit in the calling process and returns the
exports `Serve` would offer Runtime. In tests, pass the setup returned by
`setup, stop := backendtest.NewSetup(t)`. The test waits for cleanup on exit.
To test a restart, call `stop()` before opening the same directory with a
fresh setup.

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

`modelprovider`, `hookprovider`, `goalworkflow`, `planworkflow`,
`skillprovider`, `codeintel`, `codemode`, `mcpconnector` and `runmaintenance`
publish the contracts that Runtime consumes. The root package publishes the Run
context, model input, selection and observer, Tool proposal, feedback,
compaction, Session title and Session Markdown contracts.

## Outcomes and receipts

A command ends in one of three ways, and its owner alone states which:

- a result,
- a failure, after which the command had no effect,
- `Unconfirmed`, when nobody can learn anymore whether it took effect.

`plugin.Refuse(err, classify)` turns the errors that the owner classifies into a
refusal, and maps a command conflict. `frame.RefusalOf(err)` recognizes one. An
error with a second cause is never a refusal.

When one validation error has both a category and a diagnostic cause, declare
the category with `errkind.New` from `sdk/go/errkind` and return
`category.Wrap(cause)`. A classifier can match the category with `errors.Is`.
Use `errors.Join` for independent failures, such as a write and its cleanup.

The backend keeps how each command ended next to the data that the command
changed. The same identity and input return the original end; a changed input
under that identity is `frame.ErrConflict`. `EncodeReply(value, end)` seals an
end in an immutable `EncodedReply[T]`, before the owner commits the effect. It
verifies that a result can be read back as `T`. A store retains `reply.JSON()`.
A contributed command uses `reply.ForMethod(method)` to validate its result
before the write and return the stored JSON even when a Go decoder normalizes
the value. A failure or unconfirmed outcome has no result to validate.

`DecodeReply[T]` reads exactly one `value`, `failure` or `unconfirmed` from the
receipt. Use `framevalue.JSON` for nullable output. A pointer denotes omission,
and a missing required field cannot become a zero value during replay.
[`plugin/sqlite`](sqlite/README.md) does all of this for a private SQLite file.

Return `&plugin.Unconfirmed{Message: message}` when the other side of a request
did not say whether the write took effect, such as after an HTTP 502 or a broken
connection. A typed caller reads an unknown outcome. The model reads the message
and can check the remote state.

`Prepared.Receipts` is the store. `Read` finds how a command ended, by its
identity, method and input digest:

| The store holds               | The command                               |
| ----------------------------- | ----------------------------------------- |
| A reply                       | Ended as the reply states                 |
| The admission, but no reply   | Was interrupted and may have taken effect |
| Nothing (`admitted` is false) | Never took effect                         |

`Refuse` keeps a refusal as the end of a command that the store has not admitted.
The SDK calls it for every refusal, also for one that the backend gave before any
work began. It then answers the failed command as `Read` states, so the caller
and every later reader learn the same end.

Runtime calls `Read` when an answer was lost. The SDK first waits for a command
that is still running. Neither method executes a command. A release answers for
the commands of every earlier one, so keep the receipts in the installation's
data directory.

## Tools

A Tool is a query or a command. `plugin.NewQueryTool` takes a
`plugin.ToolConfig` and a typed function that changes nothing. Runtime can call
such a Tool from `run_script`, and each call still passes Runtime's ordinary
approval. `plugin.NewCommandTool` takes a `plugin.ToolCommand[P, R]` and needs
`Prepared.Receipts`. After a command Tool runs, Runtime notifies readers
that the backend's data may have changed. A query sends no such notification.

Give the Tool a stable `Name`, a short action `Title` for people and a
`Description` whose first line explains when to use it. The model
sees arguments and results in snake_case. Published wire types keep their
camelCase keys. Registration derives the model schema and the field names
for each object together. Two fields of the same object cannot share a
model name. Map keys and opaque JSON keep their spelling. Scope decodes
the projected input and calls its `Validate` method, if present, before the
handler runs.
Numbers decoded into `any` keep their original spelling as `json.Number`.
A result of Scope's type `tool.Output` reaches the model as the text and files
it holds. `Prepared.Tools` and `ToolSummary` become the `tools` export.

Return ordinary errors. A refusal rejects the call, and any other error of a
query is a failure whose text the model reads, including a cancellation. After
such an error of a command, its receipt decides how the call ended:

| The command                    | The model reads                      |
| ------------------------------ | ------------------------------------ |
| Ended with a result or refusal | That result or refusal               |
| Ended `Unconfirmed`            | A failure with its message           |
| Never took effect              | A failure with the text of the error |
| Was interrupted                | Nothing. The Run stops as lost       |

Only the last one needs a person, who has to confirm the unknown effect before
the Session goes on. Therefore see an external write through once it was sent,
and settle it even when the call was canceled.

`Execute` has Frame's typed invocation signature. Use the supplied `P` for the
decision and the invocation's original arguments for the receipt. A model Tool
and a matching Frame command can share the handler, and live and recovered
replies share one model projection. A Tool with a narrower public input maps
that input to its business request at the boundary.

Both the live reply and a retained `ToolResult` carry the same public `output`
and optional `failureKind`, Scope's `tool.FailureKind` (`rejected` or `failed`).
Success omits the kind. Retain the reported kind and output, even when the
output is empty. A private diagnostic stays with the reporting process. Use
`ToolOutcome` to restore the Scope outcome.

`ExecutionFrom` returns where the Run that calls the Tool works: its `SessionID`,
its directory as `CWD`, and the Session's own directory as `Workspace`. The two
differ while a Run works in an isolated worktree. Use the `Project` identity for
project data.

## Host methods

`Setup.Host` serves the host capability. Each call is scoped to the Runtime call
that granted it, so pass the invocation's context; background work uses
`Setup.Background`. No host method retries provider work, and a lost
acknowledgement is not proof that no model work occurred.

- `HostModel` is Scope's `chat.Model` for the backend's own work. Without a
  `Selection` it is the model the user chose for utility work. Each request needs
  an output limit. Runtime routes, observes, admits and accounts it like the call
  of a conversation, and refuses a request that exceeds the model.
- `EmbedTexts` returns vectors with the space they are in. Compare only vectors
  of one space. The refusal `model_role_unconfigured` says that the user has
  chosen no embedding model.
- `ReadConversation` writes out what the model has of a Session now, shortened to
  fit one model request.
- `ReadDocumentRangeMethod` reads a published Session document in bounded
  ranges.
- `StreamModel` continues the call that a model observer received and returns its
  complete response. A valid response observed before an outer failure is kept
  alongside a `ModelFailure`.
- `skillprovider.Library` serves the user's skill library to the chosen Skills
  provider, and `codemode` the Tools that a script can call.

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
  effort before a Run, or a call outside a conversation, binds its model. It sees
  the request it routes. An absent role keeps the caller's proposal; a refusal is
  never replaced by another provider.
- `RunContextContract` contributes text to the Run a message starts.
  `RunContext.Standing` joins the instructions, `RunContext.Relevant` goes beside
  the message as reference data under the plugin's name.
- Each `ModelInputContract` contributor sees the complete request in order.
  Return `ModelInputResult{}` to accept it unchanged, or supply replacement
  messages, options, or both. `ModelInputResult.Apply` keeps the Tool catalog,
  discovery and choice with Runtime. It checks replay records, the selected
  model and reasoning effort, and the existing output allowance. A contributor
  may reduce an existing allowance.
- `ModelObserverContract` observes a model call without changing it.
- `ToolProposalContract` may change a Tool call's arguments before approval and
  keeps its ID and name.
- `FeedbackContract` turns an admitted payload into the JSON Runtime retains with
  the command acknowledgement.
- `CompactionContract` supplies the summary format and retention instructions.

Each Run freezes the order of these roles and the release that serves each. A
plugin's process can end and start again during the Run. Recovery asks the same
releases again. It waits for one that cannot run now, and gives the Run up when
one was disabled or replaced. A call outside a conversation freezes them for
itself.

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
operation requires an explicit selection for that provider.

Each request of `modelprovider` brings the connection to use, so an adapter
keeps neither a client nor a key between requests. `Profile.Admit` is the one
rule by which Runtime and the adapter judge a connection. A model call is always
a stream, and its `StreamReceipt` binds the complete response. A response may
accompany a provider failure. Runtime sends each request once.

A Tool can return pictures. Set `ToolMedia` of the `adapter.Definition` for the
models whose API takes media in the result of a Tool. For all others the adapter
sends the pictures as input right after the results, and describes other media.

Profiles carry Scope catalog models with explicit pricing rates. Embedding
calls use Scope's typed request and response. Rebuild the adapter and host
together when the method schemas change.

[`model`](../model/README.md) owns the provider/model/reasoning choice shared
with Runtime.
