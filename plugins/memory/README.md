# Memory

Memory stores reusable facts and proposals for human review. Runtime owns
the original conversation. The installation owns the facts that can be
recalled later.

## Scope and review

| Scope                           | Where the fact is available                                                                    |
| ------------------------------- | ---------------------------------------------------------------------------------------------- |
| User                            | Across the user's work                                                                         |
| Project                         | The Session's captured Flame Project, even when another Project uses the same repository       |
| Project scope without a Project | The granted workspace directory. Moving execution into an isolated worktree keeps this target. |

Directory memories do not automatically enter a Project. The model cannot
supply a different target. The component uses the selected Session's Project
or folder.

The target determines the scope. An empty target is user memory. A Project
ID or canonical workspace path identifies project memory. The extraction
ledger keeps the source Session and capture day. A fact proposed from
several conversations has no single source Session.

Use `memory_search` for active facts and `memory_list` to inspect active
and pending records. With the user's corresponding intent, `memory_add`,
`memory_update`, `memory_delete` and `memory_review` use the same operations
as the management view. Update and review take an `item` with the observed
scope, ID and revision. Delete takes that item directly. Copy the complete
ID returned by Memory. Malformed IDs and out-of-range revisions fail input
validation before command admission.

The list shows pending proposals first, then active facts. Within each
group pinned items come first. A cursor keeps the first page's upper
bound on update time. Unpinning a fact or approving a proposal while
paging cannot make it appear twice. Start a new list to see changes.

Adding the same text in one target returns the active record unchanged
(`changed: false`) or activates the matching pending or rejected proposal.
Editing a record to match another one fails. Content, pin and status changes
advance the revision. Embeddings and unchanged edits leave it intact.
Re-read after a revision conflict.

## What enters the model

The [context contribution](backend/context.go) adds the pinned facts to the
instructions of a Run and places up to five relevant ones beside the message
that starts it. Each part holds about 4,000 tokens. The model finds the rest
with `memory_search`.

Search combines keyword ranking with the user's embedding model. Latin words
and overlapping pairs of Chinese or Japanese characters provide lexical
matches. User and project facts with identical text share one embedding
during a search and keep their own IDs and revisions. Pinning preserves the
cached vector. Editing the text invalidates it.

Without an embedding model, or when it fails, keyword results remain.
A storage read failure is an error.

## What is learned

After a Run whose conversation was compacted, [maintenance](backend/maintenance.go)
reads the conversation and asks the user's utility model for facts. The user can
already continue meanwhile. New facts first enter a ledger. Curation turns the
first ones into proposals at once, and later ones when eight wait or a day has
passed.

One read snapshot supplies the last published position, new facts and
current memories. Each request includes up to 128 new facts within 256 KiB
and up to 96 KiB of automatic memories, pinned first and then newest first.
Only whole entries fit. Publication advances to the last fact sent to
the model. The next batch starts with the first unsent fact.

Only a complete JSON array of fact strings is accepted. An empty array means
no facts. An invalid reply ends as `invalid_facts` without advancing
the ledger or consuming pending curation work.

When the model repeats an input memory, it keeps that record in place.
An edit or deletion during curation therefore survives the reply. Curation
can withdraw only unpinned proposals whose exact revisions appeared in
its input. New proposals respect the target's capacity, existing facts
and rejections. Model work happens outside the transaction. Publication
commits the item changes and watermark together. The watermark references
a ledger entry in the same project.

## Storage and development

`PLUGIN_DATA/memory.db` belongs to one installed backend. Recovery reads
the original receipt even after later edits or deletion and never repeats
model work. Disabling withdraws capabilities. Re-enabling the same
installation reopens its data. A separate installation gets a separate store.

See the [operation reference](package/io.github.tangerg.flame/contracts/API_REFERENCE.md),
[domain](internal/agentmemory) and [coordination](internal/coordination).
Run `make generate` after changes to the [publisher](contractgen), then
[build the package](../README.md#build-a-distribution).
