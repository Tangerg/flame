# Private SQLite command receipts

This package binds a plugin's original command input, business decision and receipt
to its private database. Frame's `sqlite.Database` owns the physical connections,
transaction lifetime, commit acknowledgement and recovery fence. Runtime routing
evidence contains no competing business result.

## Local commands

`Command`, `CommandImplementation` and `CommandTool` accept a preparation callback that returns an
immutable `CommandPlan[R]`. They open one independent Frame write transaction and
run preparation under `RunReadSnapshot` within that transaction. The read lease
allows the original snapshot to be inspected but physically prohibits mutation
and promotion to a writer.

Preparation validates the input, reads the current business state and asks the
domain owner for its decision. A classified business refusal becomes the original
receipt without any business write. A successful preparation calls
`NewCommandPlan(result, apply)`. The plan accepts a reply only if the stored
bytes decode as the declared result. An unreadable reply stops the command
before `apply` and leaves no settled receipt. A nil `apply` represents a
successful decision requiring no mutation. The plan does not retain a second
mutable copy of the typed reply.

After the read lease ends, the command applies the decided mutation and inserts
its receipt in the same transaction. Repositories use the Frame
`sqlite.Database.Executor` inside that scope. Related standalone repository
operations compose their decision and write with `Database.RunInTx`. Every
unscoped read enters `Database.Read` or `Database.RunReadSnapshot`; rows and
connection capabilities must be consumed before that callback returns.

The classifier is used only during preparation. A mutation, cancellation, receipt
write or transaction failure rolls the complete write-set back, so the command
never took effect and retains no receipt. When the commit acknowledgement is
indeterminate, Frame fences its database and the command returns
`ErrCommandUnconfirmed`, which asserts `frame.ErrOutcomeUnknown`. The original
retained receipt is then the only evidence that can establish the outcome after
reopening.

`CommandImplementation` consumes the typed input supplied by Frame.
`CommandTool` consumes the Tool's typed projection of its model arguments.
Both store the invocation's exact input, including numeric lexemes and original
field names. For custom typed handlers, `Invoke` takes the original Frame
invocation and a preparation closure over the typed arguments. Use
`Command` for an admitted wire document that has no typed
handler. It decodes the document after the replay check. A completed
same-key redelivery returns the original reply without preparing or applying
again. Reusing an identity with a changed method or original input is
`frame.ErrConflict`. A pending receipt remains unconfirmed;
its absence never authorizes an external retry.

`ReadReceipt` and `Receipts` project the original method/input binding
without entering the command, and report separately whether the database ever
admitted it. Use `errors.Is` for identity conflicts instead of
matching error strings or importing Runtime internals.

## Commands with external work

`AdmitCommand[R]` captures the exact input before external I/O. It returns an
`Admission[R]` and an error. Only `NewlyAdmitted()` authorizes the first external
attempt. A repeated command usually needs just one branch.

```go
admission, err := pluginsqlite.AdmitCommand[Result](ctx, db, method, id, input, nil)
if err != nil {
	return Result{}, err
}
if !admission.NewlyAdmitted() {
	return admission.Replay()
}
```

`Replay` decodes a settled reply and returns `ErrCommandUnconfirmed` when no
receipt was observed. Use `ReplayWith` for a Tool's stricter result decoder.
`ResumeCommand[R]` reads an existing admission without creating work. Recovery can
inspect `Input()` and `Settled()` before reconciling pending work against the
original external owner. When a captured request and its admission arrive
separately, `BelongsTo` checks the database handle, method and command ID
before settlement. Each admission describes the instant it was read.
A later settlement is visible through a new read.

Use `CompleteCommand` when external work produces a proposal that still needs a
local decision. Its preparation and mutation use the same read-then-write protocol
as `Command`, with the existing pending row as the receipt owner. A settled row
returns its original reply without repeating preparation. `CompleteCommand` owns
an independent transaction, so a returned result has passed the physical commit
boundary. Put related business writes in its plan instead of nesting this call in
another transaction.

`CompleteExternalCommand` uses that same protocol after an authoritative external
acknowledgement. It preserves the acknowledgement across cancellation of the
original request and bounds settlement with the package's single external
settlement timeout. The caller supplies the same preparation callback and does not
recreate the cancellation policy.

`Admission.Complete` attaches an authoritative result to an existing local
transaction. `Admission.SettleExternal` independently persists an external
acknowledgement and optional business evidence under the same bounded cancellation
policy. Both operations require the `plugin.EncodedReply[R]` returned by
`plugin.EncodeReply`. The result type must match the admission. A zero reply
is refused before any evidence write. Repeated settlement must match the
original reply byte for byte and never repeats the evidence callback.

A private database that dispatches durable work to Runtime includes
`RuntimeTargetSchema`. Bind the authenticated `Discovery.store` with
`BindRuntimeTarget`. Record `Discovery.scope` with each captured request.
A release change may grant a new command scope within the same store.
Only reconcile a pending request under its original scope.

Private schemas include `CommandsSchema` and use Frame's `OpenSchema` for admission.
Frame owns all backend write connections and transactions. Incompatible
private formats are refused without conversion; development builds use a fresh
data directory.

`CommandsSchema` also declares the read-only `flame_receipts` view over
settled and pending rows. It stores no second copy. For trusted installations
that opt in, the host can read the original file after withdrawal, without
creating a database, running schema admission or loading backend code.
The view exposes `id`, `method`, exactly one of canonical `input` or its
`digest`, and the encoded `reply`. Only a matching, non-null, validated reply
proves a decision. The host discloses no withdrawn reply body.

## Single-value state

A plugin whose private state is one revisioned value, such as a policy, declares
`SnapshotSchema(table)` and opens it with `OpenSnapshot(ctx, db, table, initial)`.
The initial value is written as a parameter only when the row is absent. `Read`
decodes strictly and reports `ErrStoredSnapshot`; `Replace` plans the update as a
command's durable effect. The domain value keeps its revision and validation.
