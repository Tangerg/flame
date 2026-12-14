# Memory

Memory stores reusable facts and proposals for human review. Runtime owns
the original conversation. The selected installation owns the facts that
can be recalled later.

## Scope and review

| Scope | Where the fact is available |
| --- | --- |
| User | Across the user's work |
| Project | The Session's captured Flame Project, even when another Project uses the same repository |
| Project scope without a Project | The granted workspace directory. Moving execution into an isolated worktree keeps this target. |

Directory memories do not automatically enter a Project. The model cannot
supply a different target. The component uses the selected Session's Project
or folder.

Use `memory_search` for active facts and `memory_list` to inspect active
and pending records. With the user's corresponding intent, `memory_add`,
`memory_update`, `memory_delete` and `memory_review` use the same operations
as the management view. Update and review take an `item` with the observed
scope, ID and revision. Delete takes that item directly.

Adding the same text in one target returns the active record unchanged
(`changed: false`) or activates the matching pending or rejected proposal.
Editing a record to match another one fails. Content, pin and status changes
advance the revision. Embeddings and unchanged edits leave it intact.
Re-read after a revision conflict.

## What enters the model

Search combines keyword ranking with available embeddings. Latin words
and overlapping pairs of Chinese or Japanese characters provide lexical
matches. An absent embedder or failed optional embedding request permits
keyword results. A broken configured binding or storage failure remains an
error. The [search Tool](backend/agent_memory_search.go) receives embedding
authority only for its call.

[Maintenance](backend/maintenance.go) uses the completed Run and actual
compaction evidence to decide whether extraction or curation is due.
Only a complete JSON array of fact strings is accepted. An empty array means
no facts. An invalid reply settles as `invalid_facts` without advancing
the extraction ledger or consuming pending curation work.

Curation can prune only automatic proposals whose exact revisions appeared
in its input. Human edits, pins, rejections and records outside the input
budget remain protected. Model work happens outside the transaction.
Publication commits the item changes, watermark and receipt together.

## Storage and development

`PLUGIN_DATA/memory.db` belongs to one installed backend. Recovery reads
the original receipt even after later edits or deletion and never repeats
model work. Disabling withdraws capabilities. Re-enabling the same
installation reopens its data. A separate installation gets a separate store.

See the [public consumer contract](../../sdk/go/plugin/memory/README.md),
[operation reference](package/io.github.tangerg.flame/contracts/API_REFERENCE.md),
[domain](internal/agentmemory) and [coordination](internal/coordination).
Run `make generate` after changes to the [publisher](contractgen) or caller
budget, then [build the package](../README.md#build-a-distribution).
