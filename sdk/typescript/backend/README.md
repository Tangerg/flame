# Flame backend capabilities for TypeScript

`@flame/backend-sdk` authors a managed Node backend. A backend is the Frame
process unit `backend/<name>`: Runtime starts its packaged entry and speaks the
Frame process wire over stdio. Besides the contributions it declares, every
backend imports the Runtime Protocol and exports its command receipts and its
model Tools — the same unit the Go SDK serves. Portable method admission uses
`@frame/sdk/node`; exact JSON uses `@frame/sdk/json`.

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

A model Tool call's `context.toolContext` names the calling Run's working
directory and captured Project. Key project-scoped objects on that Project,
not on a directory or a model argument. `toolCommandId(context)` returns the
call's Frame command identity. `receipts` and `toolReceipts` answer a caller
whose reply was lost with the retained outcome; return `{}` when none was
retained. Without them a lost reply stays unknown. Neither helper caches
results or repeats business execution.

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

`src/protocol.generated.json` projects the Runtime, host, receipt and Tool
contracts and the unit constants from the Go SDK. Use `declareMethod(descriptor)`
for a standalone method: it returns the Frame method after portable admission.
`Capability.portable` holds the generic Frame contract; `Capability.identity`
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
