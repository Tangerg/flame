# Flame design philosophy

Flame has several clients and one durable execution history. A user can start a
Run in a terminal, answer an approval in the browser and inspect the result
after restarting Runtime. Each step must refer to the same work, even if an
earlier client never saw the reply.

## Why Runtime owns the durable facts

A fact needs one place that can advance it. Otherwise a reconnect forces the
client to decide which of two histories wins. Put that decision where its
evidence and transaction already live.

- Runtime commits the Run opening. A client can stop observing, lose a reply or
  reload its view without canceling or resubmitting the Run.
- A provider authors a Goal decision. Runtime checks the captured incarnation
  and commits the decision. Neither a cached Plan nor the current selection
  can supply a missing decision for an earlier request.
- An installed backend commits its own effects. A command receipt from that
  backend can prove completion after a disconnect. A transport error alone
  leaves the caller uncertain.
- A client owns drafts, focus and selection. A saved draft may restore an
  editor. Only the committed user Item establishes what entered history.

The [project rules](PROJECT_RULES.md) name the owners. The
[Runtime architecture](runtime/docs/ARCHITECTURE.md) traces the operations
and recovery paths that enforce those boundaries.

## Behavior belongs with the fact

A type earns behavior by protecting a decision. A Run can reject a transition
using its own state. A use case can order the transaction and external effects
around that decision. A wire record can carry the result as plain data. When a
caller needs several fields to reconstruct a decision, move the question back
to its owner.

## Layering and public contracts

A layer is defined by what it may know. The layer that knows the task
chooses which operations to combine. Move a guarantee down when the lower
layer can express it in its own terms and enforce it for every caller.
Follow the [allowed dependencies](docs/architecture/workspace.md#dependency-direction)
and use the owner's public contract directly where permitted. An intermediate
layer earns its place by protecting a guarantee.

A public method can still leak its implementation. Returning an internal
handle so callers can finish the work makes them learn its lifetime and
failure rules. Expose the complete operation and accept the choices that
belong to the caller. State when the work is complete and what a failure
means.

Leaks run both ways. Suppose a store lists all revisions with their version
numbers but promises no ordering. A caller that treats the first entry as
current can break when the store changes its index. If the store decides
which revision is current, ask it for that revision. Conversely, adding a
report mode to the store makes it depend on one report's requirements.
The report can sort the revisions by version itself.

Source dependencies and runtime calls can point in different directions.
Start with concrete collaborators. When Application needs an external effect,
it declares the narrow port it needs. An adapter implements that port and
Bootstrap supplies the adapter. Application can call it without importing the
adapter or exposing its vendor types. Even one implementation can justify
this boundary when it protects authority, lifetime or translation.

## One execution path

The Go binding and HTTP share admission, replay and dispatch. A new transport
should translate its input and expose the same result. Keeping a second copy of
policy in a client would make the outcome depend on how the user connected.

The identity of work survives changes to its surroundings. A captured
continuation retains its original chain. A fresh provider selection starts a
distinct exchange. The host derives the Session and Run of a model call from
the admitted invocation. A caller-supplied Session ID cannot retarget it.

This matters for accounting. Every request that leaves for a model has one
record with its model, usage and price, and every total adds up these records.
A lost answer consumes a slot and leaves its usage unknown. A request that
never left consumes none. A copied Run carries the figures of its original,
because the calls stay with that original.

## Explicit composition

The component that starts work owns its cancellation and join path. Bootstrap
owns the Runtime graph. A connection owns its subscriptions. A backend receives
only the grants for its installation and invocation. Shutdown must let accepted
work settle before releasing the resources it can still use.

See [backend authority](docs/decisions/installed-backends-on-frame.md),
[Tool identity](docs/decisions/tool-identity-and-policy-ownership.md) and
[client boundaries](docs/reference/consumers.md) for concrete examples.

## Repair the source

A fallback that guesses a missing receipt or reconciles two writable copies
hides the point where the guarantee was lost. Find the first write that
allowed the ambiguity. Repair it, migrate the callers and remove the repair
logic downstream. Verify the same interruption through the public boundary.
The [refactoring guide](REFACTORING.md) describes how to make that change.
