# Private SQLite command receipts

This package keeps a plugin's commands and their ends in the plugin's own
database, next to the data that they change. Frame's `sqlite.Database` owns the
connections, transactions, commit acknowledgement and recovery fence.

`CommandsSchema` is one table. A row holds the method and the exact input of a
command from its admission on, and the encoded reply from its end on. A row
without a reply belongs to a command that was interrupted, and nobody can say
whether it took effect. Open the database with this schema and return
`Receipts(db)` as `Prepared.Receipts` of the backend.

## How a command ends

A `CommandPlan[R]` is an end together with the write that goes with it.
`NewCommandPlan(result, apply)` ends with a result, `NewFailurePlan(end, apply)`
without one. The reply is encoded first, and only if it decodes as `R` again.
Then the write and the reply commit in one transaction or not at all. Every
command ends through a plan:

| Function      | Use it for                                                                    |
| ------------- | ----------------------------------------------------------------------------- |
| `Invoke`      | A change of the private database                                              |
| `InvokeAfter` | The same, when the decision first needs slow work that has no effect          |
| `Perform`     | An effect that the database cannot undo, such as a request to another service |
| `Once`        | Slow work before one of the others that a repeated command must skip          |

`CommandImplementation` serves `Invoke` as a method of a contract, and
`CommandTool` serves it as a Tool.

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

Frame refuses a private format that no longer matches. Use a fresh data
directory during development.

## Single-value state

A plugin whose private state is one revisioned value, such as a policy, declares
`SnapshotSchema(table)` and opens it with `OpenSnapshot(ctx, db, table, initial)`.
The initial value is written as a parameter only when the row is absent. `Read`
decodes strictly and reports `ErrStoredSnapshot`; `Replace` plans the update as a
command's durable effect. The domain value keeps its revision and validation.
