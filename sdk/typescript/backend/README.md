# Flame backend capabilities for TypeScript

`@flame/backend-sdk` authors a managed Node backend. A plugin has at most one
backend, the Frame process unit `backend`: Runtime starts its packaged entry and
speaks the Frame process wire over stdio. Besides the contributions it declares,
every backend imports the Runtime Protocol and exports its command receipts and
its model Tools — the same unit the Go SDK serves. Portable method admission uses
`@frame/sdk/node`. Exact JSON uses `@frame/sdk/json`.

The release builder omits checkout-specific module comments from chunks.
The source map names authored files relative to `project` and dependencies
by package. A linked SDK and its installed tarball map to the same names.
Moving the project does not change its release digest.

A Flame capability declares its composition and scope. Each method must also
declare its own `target`, including when it matches the capability scope.
Rebuild the backend and regenerate affected descriptors and bindings when
upgrading. A format change to a method schema changes its contract identity.

```ts
import { Backend, Capability, parseJSON } from "@flame/backend-sdk";

const backend = new Backend({ toolSummary: "Read notes." });
const contract = new Capability(parseJSON(publishedDescriptor));
backend.contribute("notes", contract);
backend.onSetup(({ lifetime }, handlers) => {
  const notes = openNotes();
  lifetime.cleanup(() => notes.close(), "notes");
  handlers.implement(
    contract.portable.method("notes.read"),
    decodeInput,
    (_context, input) => notes.read(input),
  );
});
export default backend;
```

The entry module default-exports its `Backend`. `buildBackend` wraps it in a
bootstrap that routes every log to stderr before the author module is
evaluated, since stdout carries only Frame frames, and then serves it. Ending
stdin or a termination signal closes the unit the way Runtime's close request
does.

The declaration gives the Host the contribution IDs and the slots from
`requires` before it plans imports. The `onSetup` callback receives those
providers in `requirements`, the optional `runtime` client, and the activation's
`lifetime`. Pass `lifetime.signal` to work that lasts for the activation.
Register each resource with `lifetime.cleanup` as you open it. Setup failures
start closing the same resources. Loading the module and completing
`onSetup` share Runtime's
[backend startup deadline](../../../runtime/README.md#backend-startup).

Bind methods and Tools on the callback's second argument, `BackendHandlers`.
Use `handlers.implement` for a single reply and `handlers.implementStream` for
a stream. Registration ends when setup returns. Each handler can close over
the resources it needs.

A model Tool is a query or a command. Register a read with
`handlers.queryTool` and an effect with `handlers.commandTool`. A command
Tool requires setup to return a receipt store. This lets the Host recover
the reply after a lost connection. Runtime notifies contribution readers
after a command Tool runs. A query sends no such notification.

The descriptor requires a stable `name`, a short action `title`
for people, a `description` whose first line explains when to use it, and an
object `inputSchema`. Use `toolSummary` on the backend for the directory's
one-sentence overview.

A model Tool call's `context.execution` is where the Run that calls it works:
`cwd` is its directory and `workspace` the Session's own directory. The two differ
while a Run works in an isolated worktree. Use the `project` identity for project
data.

The decoder receives the admitted input value. Contribution commands and
command Tools receive frozen evidence in `context.command`. Use
`originalCommand(context)` to require it. Its `id`, published `method`,
canonical `input` and `inputDigest` identify the request before application
decoding or argument rewrites. Queries never acquire command evidence.

A command ends with a value, with a `Refusal`, or interrupted. The store that
`onSetup` returns keeps these ends, so that a caller whose answer was lost still
learns the end. It covers contribution commands and command Tools. `read` finds
a command by its identity, method and input digest:

| `read` returns | The command                                   |
| -------------- | --------------------------------------------- |
| `{ reply }`    | Ended as the retained value or refusal states |
| `{}`           | Was interrupted and may have taken effect     |
| `undefined`    | Never took effect                             |

`refuse` keeps a refusal as the end of a command that the store has not
admitted. The SDK calls it for every refusal, also for one that the backend gave
before any work began. It then answers the failed command as `read` states, so
the caller and every later reader learn the same end. Frame answers a canceled
caller at once, so the SDK lets a call and a receipt of one command take turns.

Only a refusal's message is public. Of any other error, `plugins.log` receives
the category and the source location. Use `reportFailure` to log a cause that an
answer cannot tell.

A command Tool has two parts. `execute` returns the command's value, which is
what the receipt retains, and `result` shows a value to the model. A retained
call therefore reads like a live one:

```ts
handlers.commandTool(descriptor, {
  execute: (context, input) => notes.create(context, input),
  result: (note) => ({ output: { details: note } }),
});
```

A Tool that throws a `Refusal` rejects the call with its public message. Any
other error of a query is a failure that names only the Tool. An interrupted
command Tool leaves its outcome unknown, which ends the Run tree as lost.

A successful Tool returns `{ output }`. Use `failureKind: "failed"` for a
definite unsuccessful outcome, including a reported engine failure. Only public
feedback belongs in the output. A failed engine with no feedback returns
`{ output: {}, failureKind: "failed" }`.

`ToolBlock` uses `kind` to distinguish text with optional citations from
media. A media source contains bytes, an absolute URI or an owner-defined
reference (`{ kind: "reference", ref }`).

`@flame/backend-sdk/sqlite` keeps the data of a plugin and the ends of its
commands in one SQLite file:

```ts
backend.onSetup(({ lifetime }, handlers) => {
  const db = Database.open(join(dataDirectory(), "notes.db"), [
    Commands.schema,
    "CREATE TABLE notes (id TEXT PRIMARY KEY, text TEXT NOT NULL)",
  ]);
  lifetime.cleanup(() => db.close(), "notes database");
  const notes = new Notes(db, new Commands(db));
  registerNotes(handlers, notes);
  return notes.commands;
});
```

An empty file receives the schema. A file with any other schema is refused, and
`plugins.log` names it. The backend owns the file alone until its process ends.
Statements are synchronous, and a `transaction` cannot return a promise.

`Commands` runs a command once and keeps its end. Choose by what it does:

| Method        | The command                                                         |
| ------------- | ------------------------------------------------------------------- |
| `invoke`      | Changes only the database                                           |
| `invokeAfter` | First needs slow work without an effect, which a repeated one skips |
| `perform`     | Has an effect that the database cannot undo                         |

A command of the first two kinds commits together with its receipt. Its result
must be a JSON value. A contributed method also checks it against its output
schema before the transaction commits. The caller receives the same snapshot
as a later reader, even if the backend then edits its working copy. A command
that failed or was interrupted never took effect. A custom store can use
`originalCommand(context).captureResult(value)` to capture the same snapshot.

`perform` hands `admit` to the
command, which calls it right before its effect can begin. From then on only a
value or a `Refusal` tells how the command ended.

`JSONColumn` keeps the documents of one schema. Their form is part of the table's
definition, so a file whose documents have another form is refused when it is
opened, not when one of them is read. `readPage` reads a list newest first. Its
cursors match `CURSOR_PATTERN` and stay valid when an entry is removed.

`dataDirectory()` is where Runtime keeps the data of the installation, and
`packageDirectory()` holds its installed files.

List streaming queries that start each subscription with a full snapshot
in the descriptor's `snapshotStreams`. This promise participates in identity.

Use `@flame/plugin-build` as a development dependency alongside the
Backend SDK. The [builder](../build/backend.mjs) uses this SDK's
bootstrap and Node target.

```js
import { buildBackend } from "@flame/plugin-build/backend";

await buildBackend({
  project: absoluteProjectDirectory,
  input: "backend/start.ts",
  directory: absoluteOutput,
});
```

Run `make generate` after changing a Go contract. The compiled
`flame-sdk backend-protocol` command takes `--node-release` and `--directory`
and writes both files to that directory. `src/protocol.generated.json` projects
the Go SDK's unit constants, fixed `imports` and fixed `exports`. Each
`runtime.<namespace>` import has an independent Frame descriptor. Setup binds
all of them from the same host into a single client, so a call such as
`runtime["usage.report"]` still uses the full method name.
The same admitted Tool descriptor supplies the request and result types in
`src/tools.generated.ts`. Rebuild providers after descriptor changes.
A changed contribution contract digest requires a new explicit choice.
Frame checks the wire shape of a caller's evidence and the backend SDK its Runtime
origin. The receiving backend still enforces the target scope and access policy.

Use `compileSchema` from
`@frame/sdk/node` to validate standalone Tool inputs and outputs.
`Capability.portable` holds the generic Frame contract. `Capability.identity`
also binds the Flame composition and scope. Backends pass the value Frame
admitted to decoders, handlers and encoders; reading the caller's source again
can change both the validated input and the recorded outcome.

The Flame declaration names the packaged entry:

```json
{
  "backend": { "runtime": "node", "entry": "backend/start.mjs" }
}
```

The package builder maps the entry to author source and bundles the complete
module graph. Installation does not run npm or a compiler. Runtime selects its
managed Node executable and leases the release. See
[Usage Reports](../../../plugins/usagereports/README.md) for a small backend
with a database.

The authoring tool generates Flame capability projections with
`flame-sdk feature --feature descriptor.json --out package/contracts --ts component`.
Generated schemas and method types come from Frame portable contract
generation; Flame adds only its composition, scope and capability identity.
