# Memory

The backend owns durable memory items, human review and edits, rejected fact
history, the extraction ledger, curation watermark, publication and derived
embedding cache. Runtime owns committed conversation, compaction and model
configuration. It supplies a captured conversation and the actual compaction fact;
the backend decides whether extraction and curation are due. Publication uses the
same watermark compare-and-set and human-review invariants as every other write.

Extraction and curation use the exact same target. Workspace-scoped facts keep
the resolved directory name, including spaces. The ledger records the local
calendar day of capture alongside the capture instant.

Publication reads the complete current project, including user items, pinned
proposals and rejection tombstones. The domain selects obsolete proposals for
pruning and admits new proposals in model order up to the remaining capacity.
Storage applies the complete plan in the same transaction as the watermark and
receipt. A failed insert rolls back every item change in that publication.

Curation reads pending and active automatic predecessors independently of the
active-only prompt/search view. Each publication captures the IDs and revisions
of whole records actually included in its model input. Fold may prune an obsolete
proposal only when that exact revision was observed. Records omitted by the input
budget or revised during model work survive. Restart reads the same durable
predecessors; no second generation store or compatibility reader is introduced.

Extraction and curation accept only a complete JSON array of fact strings, with
`[]` as the empty result. The response decoder owns this structure; the Domain
alone normalizes content, enforces cardinality and content bounds, and deduplicates
facts. Markdown lists, preambles, code fences, nested arrays, non-string or blank
items, and trailing commentary reject the entire proposal before publication.
A malformed extraction creates no ledger entry; a malformed curation preserves
its pending ledger and watermark for a later independently admitted maintenance
activity. Deduplication does not make partially valid model output authoritative.
An observed invalid reply settles the original maintenance command as an
`invalid_facts` refusal. Its receipt survives restart and replay without another
model call. Failed model exchanges or receipt/publication writes retain their
unconfirmed outcome; a known validation decision cannot confirm failed storage.

Each item owns a positive exact `revision`. Editing content, pinning, reviewing,
or explicitly reactivating a record advances that revision; derived embeddings
and unchanged edits do not. Update, review and deletion require the caller's
observed `expectedRevision`. A stale command is refused before changing data,
while replay of an acknowledged command returns its original receipt. The
content identity is unique within each target. Editing into another item's content
refuses with `duplicate_content` and retains that refusal in the original receipt;
neither item's content, pinning nor revision changes. The published item operations
use `v3` and maintenance uses `v2`: fields are camelCase and published items omit
the private embedding. The former methods are removed. The private
schema requires revisions and refuses older data directories without conversion.
Retain the old directory separately and open a fresh directory for this build.

The installed stdio process opens only `PLUGIN_DATA/memory.db`, under an exclusive
process lease. Its local declaration binds `memory-provider` to the `memory`
server and export with the exact [public consumer contract](../../packages/go-sdk/plugin/memory/README.md). The first-party and independent backends bind this same published contract; changing an implementation module does not redefine its schemas. Multiple candidates may be enabled; product composition explicitly
selects one installation/contribution for new calls. Runtime connects human `plugins.call` operations, Run context reads and
source-qualified Memory Tools to that exact generation. Closing a component cannot stop this process.

`search_memory` returns content with its exact item ID, scope and revision.
`list_memories` pages through active and pending items in the current project or
the shared user scope. `add_memory`, `update_memory`, `delete_memory` and
`review_memory` enter the same application and domain owners as human commands.
Writes require the user's corresponding intent. Update and review compose an
`item` object containing scope, ID and observed revision with their change fields;
delete consumes that same item object directly. The item contract alone owns its
revision bound. Item mutations carry the scope and observed revision. Project scope
resolves the Run's captured Flame Project, or its workspace directory when the
Session belongs to none; a model cannot supply a different target. Directory
memories therefore never reach a Project implicitly, and two Projects sharing one
repository keep separate memory. User memory remains shared.
The original Tool JSON, result or business refusal commits in the same private
receipt database as the mutation. Read-only recovery returns that original
outcome after later edits, deletion or backend restart without redispatching.

Optional model work uses the public SDK's invocation-scoped `CallbackRef`, bound
to this concrete backend generation. Runtime owns one lazily opened loopback
callback endpoint, shared by concurrent calls. Memory publishes its caller budget
from the Go business owner as `contracts/caller-policy.generated.json`; the same
generation emits the Core caller's compiled projection. The calling operation
allocates two calls for extraction plus curation or query plus corpus embedding.
Each admitted generation request resolves and releases its utility model. A Run
that needs no extraction or curation can settle its Memory receipt while the
utility provider is unavailable.
The published `SearchToolName` identifies the only model Tool that receives this
embedding grant. Memory management receives its captured workspace without model
authority and does not resolve an embedder. Its component lists and adds project
memory under `context.project` when the active Session has one, and under the
folder otherwise. Installed Memory Tool completion,
including an unconfirmed reply, invalidates human reads so they reread the owner.
The shared callback endpoint imposes no Memory policy. The reference carries no Runtime bearer
or provider credential and expires when the owning call or backend generation
ends. Withdrawal cancels and joins admitted callbacks, including incomplete
request bodies. Standard MCP sampling is not used. An absent embedder or failed
optional embedding request permits keyword ranking; a storage failure remains
an error. The Tool's configured collaborator-resolution failure is explicit
before dispatch rather than being treated as an absent model role. The same rule
applies to human search. Callback references travel only in invocation metadata,
never in search or maintenance business input or durable routing/receipt records.

Keyword fallback separates Latin words from unspaced Chinese/Japanese text and
uses overlapping two-character terms for the latter. Corpus document frequency
weights distinctive terms before the existing reciprocal-rank fusion with vector
results. A Chinese question no longer has to appear verbatim in a memory item to
match. This remains a bounded lexical fallback, not a second semantic model or a
guarantee that a positively ranked item answers the question.

Text embedding now uses the public SDK `flame.model/embed-texts.v2` callback.
Workspace, Project and optional vector-space identity use `plugin.ToolContext`; callback
credentials travel only in the existing public callback metadata. The private
Memory scope codec and embedding method are deleted. Rebuild Runtime and this
backend together; no legacy metadata reader is retained. This changes neither
private data nor command receipt formats. Core constructs its operation-scoped
grant from the published caller policy and public SDK contracts, without importing
the private backend. Query collaborators inherit the same admitted invocation
as the backend query, including original origin and parent identity.

The actual Memory tool adapter captures the Run workspace, original invocation
metadata and the executable's concrete callback session before dispatch. The
generic MCP pool knows no Memory service type or model DTO. After preparation it
rechecks source/configuration/session authority and cancellation; refusal releases
the grant without calling the backend. Every dispatched call releases its grant
after settlement, including a failed or missing reply.

Human commands prepare an immutable management mutation inside a Frame read
lease, then apply it and commit its reply in the same private transaction. Known
business refusals are decided while writes are prohibited and commit only their
receipt. Unexpected write failures roll back both business changes and receipt;
they cannot be reclassified as known refusals. The management mutation determines
whether a change is needed; a separate notification flag does not own that fact. A same-key redelivery
returns the original reply; changing the method or input is an idempotency conflict.
Runtime retains immutable installation, release, method and input routing before
dispatch, and stores no competing business outcome. An unresolved command pins
its release against selection, configuration and uninstall, including after
Runtime/database restart. Disable/re-enable keeps the original binding. After
dispatch admission, retries only query that owner's receipt: a missing receipt
never authorizes resubmission. An unavailable new owner returns
`plugin_unavailable`; an unavailable original dispatched owner remains an unknown
outcome and is never replaced by a current provider. Run context reads omit
this optional feature when its selected owner is unavailable. Another enabled
candidate never silently takes over. An available selected owner's failures remain
explicit. An admitted command with an unconfirmed transport reply invalidates human
reads without claiming success; the next read consults the backend. Disabled curation
leaves committed extraction pending and resumes its fold after restart. Human edits
and review remain authoritative throughout.

Maintenance durably binds its original command before model work. A malformed
Session ID or whitespace-only workspace on a compaction returns a replayable
`invalid_input` refusal before model dispatch. An admitted command with no final
reply remains unconfirmed across restart. A subsequent maintenance command may fold the
retained pending ledger.
Publication commits watermark, items and the original maintenance reply in one
short private transaction. Receipt failure rolls publication back and preserves
the ledger. Model I/O stays outside transactions so human edits and review remain
available. A completed duplicate returns the original Published value, rather
than reevaluating whether a new generation is due. Receipt lookup after transport
loss or a backend restart performs no model work.

Disable and uninstall withdraw the generation and its capabilities. They
retain its private data. Reenable uses the same installation directory; a new
installation receives a different directory. Restart restores private facts from
the same database. Old Runtime memory tables are not read or migrated.
The private command table stores original admitted JSON in `business_input_json` and the
typed value/refusal envelope in `reply`. Fingerprints derive from that original
input, including its exact numeric lexemes. A null reply represents private
admission without a known outcome; it is not a successful empty result. Former
call-context input, completed-only, digest-only and bare-result databases are refused without conversion;
retain that directory separately and use a fresh directory for this breaking change.

`plugins/memory/contractgen` is the canonical consumer-contract publisher.
`internal/contract/contracts.go` binds the published SDK descriptor to local
codecs for server registration. Runtime and CLI consume the generated public Go
projection in `packages/go-sdk/plugin/memory`; components consume the generated
TypeScript projection of that same descriptor. None imports private Domain or
Application implementations.

Model prompts and their resource envelope belong to `internal/coordination`.
The workflow validates its fixed input limit directly; each request carries only
its output-token allocation. The caller policy is a generated projection of that
workflow budget. Extraction and curation share its existing ledger/publication
workflow; callback I/O and transactional receipt publication remain in `backend`.
The backend's own `cmd/contracts` only projects an already published consumer
contract and caller policy. Independent author kits include required internal
implementation source but exclude the canonical publisher.

Run `make generate` from the repository root after owner changes. It publishes
the consumer contract before implementation, SDK and component projections.
Generated operation frames are defined projection types; each consumer explicitly
converts the shapes it needs. The package builder includes generated namespace
resources in the compiled release. Do not edit generated artifacts or copy schemas.

The published snapshot owns its identity pattern, closed scope/origin/status
vocabularies and Unicode content boundary. These derive from the private Go model
and its existing constants, with canonical JSON and Go/TS consumers regenerated
together. ItemID publishes its actual patterned string contract. Core has no
Memory business record or business enum. The `context.v1` query prepares the
pinned prefix and relevant recall from one active user and Project snapshot.
Memory owns stable pinned order, relevance ranking, budgets and section text.
Runtime binds each referenced item to the selected release, frames recall as
reference data and checks capacity for the complete request. Private lifecycle
admission stays with the backend. A schema change requires rebuilding
the ordinary ESM component against the exact generated capability.

Management pages publish Capacity as a projection of MaxVisiblePerTarget, enforced
by the generated schema const. The existing private owner alone defines target
capacity and management page width. Input Limit and output Rows bounds derive from
MaxManagementPageItems; omitting Limit uses that owner's default. Complete collectors
must retain the captured binding/capacity, reject drift/cumulative overflow and never
return partial success on continuation failure. Core exports no Memory capacity.

External read refresh uses the generic plugins.dataChanged signal. The ordinary
component retains a tracked generation-owned subscription, cancels it on retirement
and rereads its bound owner on change/resync. Private commit/curation and generic
command recovery notices carry no result or business records. A lost acknowledgement
can invalidate reads but cannot settle the original command. Subscription failure
remains visible while accepted data is retained.
The backend publishes the named `memory` capability. Runtime validates the full
contract and declared export for queries and captures the contribution/export and
complete capability for original command recovery. Human, Tool and automatic
entrances retain the same private business and receipt owners.

Build packages using [the local application workflow](../README.md). Backend
source lives in [`backend`](backend) as part of the independent first-party Go
module. Verify from `plugins` with the workspace enabled: `go test ./...`,
`go vet ./...`, and `go build ./...`.

## Component consumer

`component/useMemory.ts` reads and submits through the public component context
and the generated method maps. The component owns traversal and presentation;
the backend owns business changes and immutable receipts. Headless integration
fixtures live with their test consumer instead of publishing another client API.

## Shared presentation

Scope and primary actions share the workbench toolbar, with search always visible.
Secondary filters retain a visible active count and clear action while folded.
Entering an editor folds those controls without changing the selected filters,
so the form remains readable in short viewports.
An accepted nonempty page with no matching records offers a local search-and-filter
reset. Both that action and secondary-filter clearing return focus to search;
secondary-filter clearing retains the query. Neither reads the backend, changes
the captured target or discards an open draft. Empty or unavailable targets do
not offer a reset that would imply retained records.

The resource is ordinary prebuilt ESM from `component/component.tsx`, using shared React,
public SDK and UI provider context. Build `icons` and `ui`, install plugin dependencies,
and use `node tooling/plugins/build-components.mjs` (or `--check` for exact reproduction).
The former HTML guest/channel and separate static control build are removed.
Presentation changes use the ordinary Memory resource rebuild and exact-digest
publication; they do not require a Runtime or SDK contract change.

The ordinary Memory component consumes the generated CAPABILITY_JSON and typed
method maps through the public SDK. Its exact own installation/contribution binds
reads and human mutations; no public operation selects another current provider.
The backend still owns validation, business changes and original command receipts.

The Host supplies optional frozen Session/workspace targets under client scope;
user memory remains available without a workspace. The component owns only local
scope/filter/edit and accepted page/cursor state.
One local form owns creation, editing and deletion confirmation together with its
captured target and draft. Independent record commands keep that draft; only the
submitting form's successful original command closes it, including after reconciliation.
Unknown acknowledgement retains the
original mutation handle/key, blocks new changes and exposes same-command reconciliation.
The form's primary action becomes Check original result for its own unknown
command, keeping one button through submission and recovery. Waiting actions
retain focus while blocking activation; Cancel stays reachable but unavailable
until the command is settled. A record-origin command keeps its recovery beside
the catalog and leaves an independent form blocked. Concrete refusal details and
the original identity stay visible without repeating generic recovery guidance.
FormActions groups that feedback with the current controls as one fitting reading
unit, including when asynchronous feedback arrives at large zoom.
When a focused record-recovery action retires after a known result, its existing
confirmation or refusal receives focus. A later search or draft focus choice
survives that settlement; the independent form remains open.
Record review waits keep their initiating button focusable and inert. A settled
command hands that focus to the existing catalog result before its accepted read
changes the row. If a subscription read removes the focused control before the
receipt, the same result receives focus while still showing the command's pending
state. A read never confirms the command. Review and recovery controls share the
shared removal witness; later search and draft choices retain focus. Each
restoration retains its original Runtime, callable binding, signal, tracking owner
and scope/workspace qualification. A retired source cannot target a successor
catalog or form; its in-flight command retires with it instead of blocking the
successor. Form restoration waits for the opener's committed availability;
record and recovery actions keep their own existing result destination.
Pin/Unpin selection hands the closing menu to that result even when settlement
finishes immediately. Its selection intent lasts only until popup close;
ordinary Escape retains the menu's default return, and Delete keeps its form task.
A command retains its action, target and editor/record origin for feedback and
reconciliation. Refusal names the request, an unknown result retains original
recovery, and completion means the original command has a known successful reply.
Rejecting a record and refusal of that request therefore have distinct wording.
Action names, outcome guidance and failure fallbacks render in the current display
language from the captured action and scope or ID. Original Error/RPC refusal
details remain literal, including after a pending or settled language change.
Replacing only the display locale preserves the original command promise, key,
observation and recovery. Its observer retires on component removal or replacement
of the Runtime, binding, tracking owner, component signal or scope/workspace path.
Same-target context revalidation still rereads the accepted cursor and reestablishes
the subscription without retiring that command observation.
Draft feedback stays beside the form actions; independent record
feedback stays with the catalog. An acknowledged form closes before the subsequent
catalog read, whose loading or failure cannot revoke the known result. Changing
scope retires the old scope's notices. New forms clear earlier form feedback.
Record details and update/delete forms use the captured item's localized scope
and ID. Forms group their heading, captured identity and main content with the
existing RecordGroup, keeping section spacing before actions. The shared reader
keeps the complete task together when it fits and falls back to its current
field or action group when it is taller than the available frame. Memory content
uses the shared autosizing textarea, starting at two rows and bounded to 40dvh;
long drafts scroll inside that field without losing their full value.
Local Escape cancels only the
current form, after search and nested choices have handled their own key. Pending
and unknown commands consume that Escape without discarding their task. Composition
keys leave it untouched. Cancellation returns to the connected available opener or
retained search; a later read cannot reclaim focus from another control.
When a catalog refresh removes the row that currently holds focus, focus returns
to the retained search field. This includes a saved edit whose content no longer
matches the current query.
A failed read preserves the accepted page. No optimistic item or competing result
owner is introduced. The former HTML/Memory-specific carrier/read API is removed.
Manual and subscription refreshes reread that scope's accepted cursor chain;
changing scope starts at its first page. Page identity and recorded counts sit
with the catalog summary. Read waits keep Refresh and page controls focusable
while blocking activation, and page boundaries remain reachable and inert.
Only an accepted explicit page change focuses its summary, and only while the
initiating control or unclaimed document body owns focus. A successful original
mutation still reads the newest page through its existing lifecycle.
The shared client journal preserves the original binding across client generation
changes. The generic management entry also exposes retained unary commands after
the component/client is recreated or the producer is unavailable. Actual standalone
Web controls lose committed backend replies, restart UI/Runtime, select another
Memory provider and recover the complete original receipt without redispatch.
A separate lost Core-to-UI confirmation followed by original uninstall stays
unknown against the old binding and never writes into the newly selected owner.
These controls qualify original-command recovery, not every graphical/native
Memory workflow.

## Feature boundary

Management prepares an immutable item and its persistence operation before the
transport admits the reply. Curation returns the winning publication directly
from the store; there is no parallel callback flag. The transport owns publication
after its private transaction commits, and no Core invalidation record or resource
enum enters the feature application. Failed writes and losing curation comparisons
cannot emit a successful change.
