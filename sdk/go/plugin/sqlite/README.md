# A plugin's private database

This package keeps a plugin's commands and their ends in the plugin's own
database, next to the data that they change. Frame's `sqlite.Database` owns the
connections, transactions, commit acknowledgement and recovery fence.

`CommandsSchema` is one table. A row holds the method of a command and the digest
of its input from its admission on, and the encoded reply from its end on. The
input itself is not kept, because it can be large or hold a secret. A row
without a reply belongs to a command that was interrupted, and nobody can say
whether it took effect. During `Unit.Prepare`, call
`Open(ctx, setup, path, schema...)` with the plugin's own tables and indexes.
It includes `CommandsSchema` and registers the database with the activation.
Return `Receipts(db)` as `Prepared.Receipts` of the backend.

Frame closes independent resources concurrently. If a session must write its
final report before the database closes, give both to one owner. That owner
opens the database with Frame's `OpenSchema` and `CommandsSchema`, then registers
one cleanup with `Setup.Cleanup` to finish the sessions and close the database.

## How a command ends

A `CommandPlan[R]` is an end together with the write that goes with it.
`NewCommandPlan(result, apply)` ends with a result, `NewFailurePlan(end, apply)`
without one. A result must be readable as `R` before the write starts. The
write and the encoded reply commit together. A failure plan can record the
failed attempt in the same transaction. Every command ends through a plan.

| Function      | Use it for                                                                    |
| ------------- | ----------------------------------------------------------------------------- |
| `Invoke`      | A change of the private database                                              |
| `InvokeAfter` | The same, when the decision first needs slow work that has no effect          |
| `Perform`     | An effect that the database cannot undo, such as a request to another service |
| `Once`        | Slow work before one of the others that a repeated command must skip          |

Use `CommandImplementation` for a contributed method. It checks the encoded
result against the method's output schema before committing. The first call
and a repeat both return the JSON from the receipt. `CommandTool` serves
`Invoke` as a Tool and projects the typed result for the model.

`Invoke` decides and applies in one transaction. An interrupted command never
took effect and leaves no row, so its caller can send it again. The decision runs
on a read-only snapshot, and its classifier turns business errors into refusals.
None of these functions retains a refusal given before the command was admitted.
The SDK keeps it through the store, as it does for the backend's own checks.

`Perform` records the command before its effect starts. `Accept` joins that
transaction, and its error admits nothing. `Run` performs the effect and returns
the plan. It alone decides how far its caller can still interrupt it. When nobody
can establish the effect anymore, it returns an `Unconfirmed` that says so. A
row without a reply is never carried out again.

A repeated command with the same identity, method and input returns the original
reply. With another method or input it is `frame.ErrConflict`.

A command that starts lasting work of its own does not need a second record of
its end. [Schedules](../../../../plugins/schedules/README.md) embeds
`ReceiptStore` and reads the end of a requested run from the run itself.

Repositories use `Database.Executor` inside a transaction and `Database.Read`
outside one.

## Data that refers to Runtime

A database that keeps Sessions, Runs or other Runtime identities includes
`RuntimeTargetSchema`. Call `BindRuntimeTarget` with the `store` from
`runtime.describe` before serving it. The data then belongs to that store. An
update of the plugin keeps the command scope of its installation, so the new
release continues what an earlier one accepted.

## Stored values

[`sqljson`](../../sqljson/column.go) keeps a Go value as one JSON document in a
column. The shape of the document is part of the table's definition. A database
whose tables have another definition is refused when the backend opens it, and
`plugins.log` names the data directory and the reason. Use a fresh one during
development.

A plugin whose state is one value, such as a policy, keeps it in a `State`.
`NewState(table, initial, restore)` names the table, the value before the first
change and the constructor that checks a stored one. `Schema()` declares the
table. `Read` returns the value. `Update` ends a command with the next one, and
nothing else changes it.

`Vector` stores an embedding. Take the identity of a row and the columns that a
query searches from the document with generated columns, so that they cannot
disagree with it.
