# Flame backend capabilities for TypeScript

`@flame/backend-sdk` authors a managed Node backend. A backend is the Frame
process unit `backend/<name>`: Runtime starts its packaged entry and speaks the
Frame process wire over stdio. Besides the contributions it declares, every
backend imports the Runtime Protocol and exports its command receipts and its
model Tools — the same unit the Go SDK serves. Portable method admission uses
`@frame/sdk/node`. Exact JSON uses `@frame/sdk/json`.

The release builder omits checkout-specific module comments from chunks.
Source maps retain portable source names. Moving a checkout must not change
the release digest for otherwise identical inputs.

A Flame capability declares its composition and scope. Each method must also
declare its own `target`, including when it matches the capability scope.
Rebuild the backend and regenerate affected descriptors and bindings when
upgrading. A format change to a method schema changes its contract identity.

```ts
import { Backend, Capability, parseJSON } from "@flame/backend-sdk";

const backend = new Backend({ name: "notes", toolSummary: "Read notes." });
const contract = new Capability(parseJSON(publishedDescriptor));
backend.contribute("notes", contract);
backend.implement(
  contract.portable.method("notes.read"),
  decodeInput,
  (context, input) => readNotes(input),
);
backend.onSetup(({ runtime, defer }) => {
  // runtime is absent when the package is isolated.
});
export default backend;
```

The entry module default-exports its `Backend`. `buildBackend` wraps it in a
bootstrap that routes every log to stderr before the author module is
evaluated, since stdout carries only Frame frames, and then serves it. Ending
stdin or a termination signal closes the unit the way Runtime's close request
does.

The backend name must equal the `managedBackends` id that starts it, and each
contribution ID is the declaration's contribution ID. `requires` declares a
requirement slot whose planned providers arrive in `SetupContext.requirements`.
Setup failures begin closing the resources acquired for that activation;
register cleanup with `defer`.

A model Tool is a query or a command. Register one that changes nothing with
`backend.queryTool` and any other with `backend.commandTool`, which needs
`toolReceipts`. The descriptor requires a stable `name`, a short action `title`
for people, a `description` whose first line explains when to use it, and an
object `inputSchema`. Use `toolSummary` on the backend for the directory's
one-sentence overview.

A model Tool call's `context.toolContext.cwd` follows the Run's execution
directory, including an isolated worktree. Use the captured `project` identity
for project data. Only a workspace grant supplies the original `workspaceCwd`.

The decoder receives the admitted input value. Commands and Tool calls also
receive frozen evidence in `context.command`. Use `originalCommand(context)`
to require it. Its `id`, `kind`, published `method`, canonical `input` and
`inputDigest` identify the request before application decoding or argument
rewrites. Queries never acquire command evidence. Register `receipts` and
`toolReceipts` to return retained outcomes after a lost reply. A command reader
returns the original `CommandReply` or `undefined` when there is no retained
outcome. The SDK encodes the receipt for Runtime. Rebuild backends with the
current SDK when upgrading the receipt contract. Use `admitReply` at the
storage boundary and `decodeReply` to return its value or throw the retained
refusal. The application decides what to retain and when to settle.

A Tool that throws a `Refusal` rejects the call with its public message. Any
other error of a query is a failure that names only the Tool; its error category
and source location go to stderr. After such an error of a command, its Tool
receipt decides how the call ended:

| `toolReceipts` returns | Outcome                                  |
| ---------------------- | ---------------------------------------- |
| `{ result }`           | The original result                      |
| `undefined`            | A failure: the call never took effect    |
| `{}`                   | Unknown, which ends the Run tree as lost |

Return `undefined` only for a call the backend never admitted. Settle a command
even when its call was canceled. Runtime reads the receipt after a call whose
answer was lost, and the SDK first waits for a call that is still running.

A successful Tool returns `{ output }`. A refused invocation carries
`failureKind: "rejected"`. Use `refusedTool(reply.failure)` to publish a
stored refusal with the same message as a live refusal. Use `failureKind: "failed"` for a definite unsuccessful outcome, including a reported engine
failure. Return the same output and kind when reading a Tool receipt. Only
public feedback belongs in the output. A failed engine with no feedback
returns `{ output: {}, failureKind: "failed" }`.

`ToolBlock` uses `kind` to distinguish text with optional citations from
media. A media source contains bytes, an absolute URI or an owner-defined
reference (`{ kind: "reference", ref }`).

`@flame/backend-sdk/sqlite` supplies `Database` for synchronous private SQLite
transactions. A file receives the declared objects it lacks, in the same
exclusive transaction that admits it, so a newer plugin can add a table and keep
existing data; an object the file already holds must be declared with exactly
the same statement, and a changed or unknown object refuses the file. Changing
an existing object needs a new object and an explicit data move. Admit the
plugin's schema first, then transfer the original idle `node:sqlite` connection
to this owner and register `close` with the setup Lifetime. External I/O must
finish outside `transaction`; its callback cannot return a promise. A failed
mutation rolls back before another operation is admitted. If rollback cannot be
confirmed, the owner fences all new statements and transactions before closing
the original connection. Reopening and reading the original durable evidence
establishes whether a lost commit succeeded.

A trusted backend declaring `receiptDatabase` opens the path from
`receiptDatabase(process.env)`. Include `...receiptView("commands")` in
the schema for command rows with `id`, `method`, `digest` and `reply`.
For a shared table with a `kind` column use `receiptView("commandsAndTools")`
to exclude Tool receipts. This view lets the host verify the original
decision after withdrawal without activation or a second receipt store.

List streaming queries that start each subscription with a full snapshot
in the descriptor's `snapshotStreams`. This promise participates in identity.

Build with the compiler provided by the Flame authoring project:

```js
import { rolldown } from "rolldown";
import { buildBackend } from "@flame/backend-sdk/build";
import protocol from "@flame/backend-sdk/protocol" with { type: "json" };

await buildBackend({
  input: absoluteSource,
  directory: absoluteOutput,
  compiler: rolldown,
  target: protocol.constants.nodeTarget,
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
Use `admitInvocation` to recover persisted caller evidence before interpreting
it. Frame checks the wire shape and the backend SDK checks the Runtime origin.
The receiving backend still enforces the target scope and access policy.

Use `compileSchema` from
`@frame/sdk/node` to validate standalone Tool inputs and outputs.
`Capability.portable` holds the generic Frame contract. `Capability.identity`
also binds the Flame composition and scope. Backends pass the value Frame
admitted to decoders, handlers and encoders; reading the caller's source again
can change both the validated input and the recorded outcome.

In the Flame declaration, a managed Node backend names the packaged entry:

```json
{
  "managedBackends": [
    { "id": "notes", "runtime": "node", "entry": "backend/start.mjs" }
  ]
}
```

The package builder maps the entry to author source and bundles the complete
module graph. Installation does not run npm or a compiler. Runtime selects its
managed Node executable and leases the release. See
[Usage Reports](../../../plugins/usagereports/README.md) for a consumer with
durable business receipts.

The authoring tool generates Flame capability projections with
`flame-sdk feature --feature descriptor.json --out package/contracts --ts component`.
Generated schemas and method types come from Frame portable contract
generation; Flame adds only its composition, scope and capability identity.
