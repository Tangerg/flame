# Flame backend capabilities for TypeScript

`@flame/backend-sdk` owns the Flame managed MCP authoring protocol and its
application capabilities. `@flame/backend-sdk/mcp` supplies the backend author,
Flame composition and scope metadata, callbacks, streaming and command receipts.
Portable method admission and schema validation use the released `@frame/sdk/node`
Capability; exact JSON uses `@frame/sdk/json`. The Runtime executes managed
backends through Frame process, Host, runner and lifetime ownership.

A connected backend describes its contracts and validates inputs during the
handshake. Operations and Tool calls enter only after activation succeeds.
Setup and activation failures begin closing the resources acquired for that
activation.

Request errors are delivered to the MCP caller. `Backend.close()` and
`serve()` also report failures belonging to the backend lifetime. Frame's
`close_unconfirmed` means an owner still owes release evidence. A
`close_failed` error carries a released outcome with its recorded and omitted
diagnostics. `Backend.wait()` observes the original owner's eventual outcome.

```ts
import { Backend, Capability, parseJSON } from "@flame/backend-sdk/mcp";
import { runtime } from "@flame/backend-sdk";

const backend = new Backend({ name: "example.notes", version: "1" });
const contract = new Capability(parseJSON(publishedDescriptor));
backend.implement(
  contract.portable.method("notes.read"),
  decodeInput,
  async (context, input) => {
    const client = await runtime(context);
    return readNotes(client, input);
  },
);
backend.bindCapability("notes", contract);
export default backend;
```

`runtime(context)` creates the public Flame client from the current call's
captured callback and invocation. For setup, call `runtime(context, invocation)`
with an explicit original invocation. The helper keeps the fixed loopback RPC
endpoint, refuses redirects and proxy substitution, retains Unicode invocation
identity, and uses the captured response budget. Cleanup is reserved on the
original call Lifetime before discovery starts. It does not create another
resource owner.

`@flame/backend-sdk/sqlite` supplies `Database` for synchronous private SQLite
transactions. A file receives the declared objects it lacks, in the same
exclusive transaction that admits it, so a newer plugin can add a table and keep
existing data; an object the file already holds must be declared with exactly
the same statement, and a changed or unknown object refuses the file. Changing
an existing object needs a new object and an explicit data move. Admit the
plugin's schema first, then transfer the original idle
`node:sqlite` connection to this owner and register `close` with the setup Lifetime.
Use its statements immediately; do not retain statements or use the original
connection after transfer. Business rules and receipt formats stay with the plugin.
External I/O must finish outside `transaction`; its callback cannot return a promise.
A failed mutation rolls back before another operation is admitted. If rollback
cannot be confirmed, the owner fences all new statements and transactions before
closing the original connection. Failed close remains retryable; an uncertain
connection never supplies a receipt or a read projection. Reopening and reading
the original durable evidence establishes whether a lost commit succeeded.

A model Tool call's `context.toolContext` names the calling Run's working
directory and captured Project. Key project-scoped objects on that Project, not
on a directory or a model argument.

Use `toolCommandId(context)` to derive the Flame Tool's private command identity.
`toolReceipts(backend, handler)` exposes the Flame Tool receipt contract through
the same Flame backend. Return `{}` for an absent receipt. A recorded receipt carries
`{result: {output, isError?}}` with the original structured ToolOutput.
The backend validates this result against the published schema before replying. The helper does not cache results or repeat business execution.

Build with the compiler and budgets provided by the Flame authoring project:

```js
import { rolldown } from "rolldown";
import { buildBackend } from "@flame/backend-sdk/build";
import protocol from "@flame/backend-sdk/protocol" with { type: "json" };

await buildBackend({
  input: absoluteSource,
  directory: absoluteOutput,
  compiler: rolldown,
  target: protocol.constants.nodeTarget,
  maximumFrameBytes: protocol.constants.maximumFrameBytes,
});
```

The consumer protocol projection contains Flame declaration admission, Node
target, Tool command prefix, Tool receipt, and the managed MCP frame budget.
The MCP wire constants and cross-language identity fixtures are generated from
`packages/go-sdk/plugin/mcp` into `src/mcp/protocol.generated.json`. The separate
`src/protocol.generated.json` projects Flame runtime callbacks and Tool receipts.
Callback authority syntax and token width come from that Go owner. Both bindings
admit the captured endpoint and refuse URL repair, empty query/fragment delimiters
and unusable ports before opening HTTP.
Use `declareMethod(descriptor)` when declaring a standalone method: it returns
the actual Frame method after portable admission. `Capability.portable` holds
the generic Frame contract; `Capability.identity` also binds the Flame
composition and scope. Method descriptions do not change either callable identity.
Frame admission methods return the captured value they validated. Backends pass
that value to decoders, handlers and encoders; reading the caller's source again
can change both the validated input and the recorded outcome. MCP tool results
retain their `_meta` extension payloads and exact numeric evidence after SDK validation;
known tool errors do not have to satisfy a successful result's output schema.

In the Flame declaration, a managed Node backend names the packaged entry:

```json
{
  "managedBackends": [
    { "id": "notes", "runtime": "node", "entry": "backend/start.mjs" }
  ]
}
```

The package builder maps the entry to author source and bundles the complete
module graph. Installation does not run npm or a compiler. The Runtime selects
its managed Node executable and leases the release. Portable packages need no
OS suffix. See the [Frame SDK](https://github.com/Tangerg/frame/tree/v0.9.0/sdk)
for portable admission and lifetime rules and [Usage Reports](../../../plugins/usagereports/README.md)
for a Flame consumer with durable business receipts.

The authoring tool generates Flame capability projections with
`flame-sdk feature --feature descriptor.json --out package/contracts --ts component`.
Generated schemas and method types come from Frame portable contract generation;
Flame adds only its composition, scope and capability identity projection.
