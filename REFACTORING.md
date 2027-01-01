# Flame refactoring guide

This guide applies [`DESIGN_PHILOSOPHY.md`](DESIGN_PHILOSOPHY.md) to structural changes in Runtime and its clients. Execution details live in [`DEVELOPMENT.md`](DEVELOPMENT.md).

## Establish the boundary

Before editing:

1. Read the root `AGENTS.md` and the target module's `README.md`.
2. Inspect the worktree and preserve unrelated changes.
3. Trace the production entrypoint through composition, delivery, Application, Domain, adapters, persistence, and projection.
4. Search direct callers, dynamic registration, serialized names, generated artifacts, tests, and documentation.
5. Run the narrowest baseline that exercises the boundary.

Classify the problem as ownership, representation, dependency, lifecycle, transaction, protocol, persistence, provider translation, presentation, or test debt. Name the current source of truth before choosing a new shape.

## Prove a structural change

For every package, interface, wrapper, state flag, cache, or alternate API under consideration, answer:

- Which production consumer uses it?
- Which invariant, lifecycle, translation, or authority does it own?
- What externally visible capability disappears if it is removed?
- Does the replacement reduce concepts, call paths, or synchronization?
- Which focused test would fail if the change were wrong?
- Could the owning aggregate answer this question or perform this transition without exposing its fields?
- Is this type behavior-rich because it owns a rule, or only decorated data with forwarding methods?

Merge ownerless or forwarding-only packages into their real owner. A package split needs distinct vocabulary, consumers, lifecycle, or external translation; a package merge needs shared ownership and must reduce forwarding without creating a god package. Keep strict codecs, confined filesystem capabilities, protocol boundaries, and rich aggregates when they protect a genuine responsibility, even with one implementation.

## Change the owner first

Move an invariant onto the Domain type that owns the value or transition. Make construction validate the complete initial state, keep mutation private, and replace caller-side field conditionals with intention-revealing methods. Move I/O ordering and cross-aggregate consistency into an Application use case. Keep SDKs, SQL, filesystems, processes, transports, and terminal frameworks outside those inner policies.

## Repair an abstraction leak

Hold the [public contract](DESIGN_PHILOSOPHY.md#layering-and-public-contracts) fixed and check both directions. Could the owner change its private representation without editing callers? Could another caller use the same guarantee without adding a special case to the owner?

| Symptom | Repair |
| --- | --- |
| A lower layer imports a caller, even just for a type. | Move composition to the layer that knows both sides. If control must flow back, let the lower layer declare the callback or port it needs. Supply the implementation during composition. |
| A caller infers an outcome from private fields or undocumented ordering or timing. | Ask the owner for the outcome or a completion signal. Drop the assumption if the task never needed that guarantee. |
| Callers repeat a sequence to preserve an invariant. | Expose the complete operation at the owner. Keep the validation, failure handling and cleanup required by that guarantee together. |
| A shared operation has a switch for each consuming feature. | Move the choice to the caller. Pass the value the operation needs or compose existing operations there. |
| Callers parse vendor error messages. | Translate failures once at the adapter. Preserve the cause and expose the categories callers need to distinguish. |

Do not introduce a wrapper to break a cycle or preserve the former shape. If an upstream limitation forces a workaround, isolate it at the adapter and record the affected contract and removal condition in the [open issue list](docs/audit/upstream-issues.md).

## Replace completely

An approved breaking change must update the semantic owner, every in-scope caller, persistence and protocol encodings when affected, generated artifacts, tests, and current documentation. Delete former names, aliases, fallback readers, dual writes, old packages, and empty directories in the same batch.

Prefer responsibility-named files inside a cohesive package. Use a context namespace only when it contains several proven peer packages. Do not add facade parents, single-child namespaces, or packages named after generic roles.

## Verify by risk

- Exercise Domain transitions and rejections through the public operation that owns them.
- Application changes require exact success and failure ordering.
- Persistence changes require strict round trips and malformed-state rejection.
- Protocol changes require generation, validation, and binding parity.
- CLI changes require fresh-root command tests, captured streams, and a real Runtime lifecycle where the boundary changed.
- Use a real PTY for input, resize, focus and restoration. Inspect appearance interactively at representative dimensions. Follow the [project test rules](PROJECT_RULES.md#tests).
- Graphical client changes require the frontend check pipeline, plugin disposal, connection replacement, and surviving feature-consumer tests. Native host behavior requires verification on its supported platform.
- Lifecycle changes require deterministic cancellation and shutdown tests.
- Goal, Plan, steer, compaction, long-context, long-execution, restart, and recovery changes require focused end-to-end lifecycle coverage.
- Structural changes require surviving consumer tests and [dependency-direction checks](docs/architecture/workspace.md#dependency-direction). Enforce new import restrictions in the existing checks. Verify behavioral guarantees, including failures, through the public contract.

After each batch, search for retired symbols and paths, run the focused check, run proportionate module checks, inspect the complete diff, and verify that no unrelated path is staged.
