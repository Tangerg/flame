# Knowledge base

Knowledge base owns imported user documents, revisions, deterministic Unicode-safe
chunks and their vector index in `PLUGIN_DATA/knowledgebase.db`. Runtime owns model
construction, embedding dispatch/evidence, execution, approval and accounting.
The document catalog and citation reads load source material independently of
its embeddings. Searches load vectors for shared documents and the requested
Project. Development databases using the former combined snapshot schema
require a fresh plugin data directory and reimport of the original material.

Build this package with the ordinary first-party builder documented in
[`../README.md`](../README.md). Installation requires the built package, including
its executable. Enable it and configure Runtime's embedding role before importing
documents. Open **Project research** from a project home or the workspace view catalog.

The research inbox projects decisions that need recheck, unreadable PDF pages,
and recent background Runs waiting for input or requiring review. It also reads
the current Project background pause policy. Selecting a decision or source
opens the retained revision. Selecting a Run opens its original Session, where
the Runtime owns the pending reply or cancellation.

Open **Work inbox** from the workspace view catalog to see pending requests
and execution issues across Sessions. The inbox reports no pending work only
after both lists finish loading. It keeps items already found if a later page
fails and shows that the check is incomplete. Select a question or approval
to open its original conversation or Subagent transcript at the request.
Select an execution issue to inspect the Run outcome. Expand a Project to see its pause policy,
source gaps, claim rechecks and reviewed deliverables. Each research entry
opens the exact retained revision. The view makes no changes to Runs, evidence,
acceptances or files.

## Operations and tools

The `knowledgebase-operations` contribution exports the Go-owned
`flame.knowledgebase.v1` collection contract. Its generated descriptors and typed
TypeScript bindings are in `io.github.tangerg.flame/contracts`. Use ordinary
`plugins.call` or the generic CLI `plugins call --request ...` entrance with the
installed contribution's exact release and contract.

- `flame.knowledgebase/import.v1` accepts `content` (`id`, `title`, `source`, `text`,
  optional `project`) and `expectedRevision`. Zero creates a new identity.
  Replacement requires the revision returned by list/import and the material's existing
  Project scope. Omit `project` when replacing shared material. Use
  `flame.knowledgebase/move.v1` to transfer a text material between Projects.
  This example creates a shared guide with
  `{"content":{"id":"guide-1","title":"Guide","source":"docs/guide.md","text":"Flame owns durable Runs."},"expectedRevision":0}`.
- `flame.knowledgebase/list.v1` takes an optional `project` and reads document headers.
- `flame.knowledgebase/read.v2` accepts a material `id`, optional `project` and
  optional retained `revision`. The overview returns the source and index
  identity, page count and any PDF extraction gaps. Request `page` for its
  complete text, or `range` for exact inclusive lines within one page. A
  single-line range can also select inclusive Unicode code-point columns. These
  reads use retained material directly.
- `flame.knowledgebase/read-table.v1` projects a fixed-layout table from the
  exact material `id`, `revision`, inspected `header` page and line, and ordered
  `ranges`. Each populated cell has exact inclusive, one-based Unicode code-point
  columns on its source line. `knowledgebase_read_table` uses the same query and the
  Run's captured Project.
- `flame.knowledgebase/reindex.v1` accepts `id` and `expectedRevision`, rebuilds the
  index from that exact stored revision and advances the document revision. A
  concurrent edit or deletion refuses publication without replacing its result.
- `flame.knowledgebase/search.v2` accepts a nonblank `query`, `limit` (1–8) and an optional
  `project` and returns chunks with the document header, one-based chunk number,
  starting page, line and Unicode code-point column, and cosine score.
- `flame.knowledgebase/delete.v1` accepts `id` and `expectedRevision`. Deletion
  removes content/index and retires the identity permanently. Import a new ID to
  recreate a document; an old inspected revision cannot authorize a later incarnation.

Document queries include shared material and the named Project's own documents.
Omitting `project` selects the shared library. Listing research claims or accepted
Work requires a `project`. A malformed Project ID returns `invalid_project`,
and a whitespace-only search returns `invalid_search`.
Another Project's document is reported as not found. Runtime owns the Project itself,
so archiving one changes no document. Model Tools and the context contribution read
within the calling Run's captured Project and never accept one from model arguments.

`knowledgebase_search` calls the exact same retrieval use case as the typed query,
including its host callback and explicit space-mismatch refusal.
`knowledgebase_list_documents` reads the same private headers. Tools cannot change the
corpus. `knowledgebase_read_document` uses the same overview and source selections.
For a selection exceeding the Tool's read limit, request a narrower range. Use
the accepted claim's citations to see which parts of a retrieved material were
verified. `knowledgebase_read_research` reads the accepted method,
claim revisions and native evidence for a Work ID and optional revision in
the calling Run's Project. It uses the same recheck and withdrawal rules as
the research view. Import, reindex and delete remain explicit durable commands.

The corpus admits 32 active documents, each up to 131,072 Unicode code
points. Paragraphs and fenced blocks are packed into chunks of at most 1,024
code points. Larger blocks are split at that limit. Import and reindex call the
embedding provider in batches of at most 32 chunks. The command publishes one
material revision and its complete index only after every batch succeeds.
Search uses one query embedding and a bounded scan of the private index.

## Project research

Import a UTF-8 text or Markdown file from the research view. A form-feed
character separates numbered pages, including text extracted from a paginated
source. A page reader shows line numbers so a citation can identify one
document, revision, page and range. Accept a research statement by recording a
reason and one or more inspected citations. A decision link opens that exact
claim revision in the owning Project.

Use **Copy source link** on accepted evidence to put the inspected revision,
page and text selection in a report. Opening the link returns to that selection
while the original source remains available to the Project. A later extraction
correction leaves the link's original selection intact.

Use **Inspect a table** after locating the heading and row lines in the page
reader. For example, enter `1:3` for the header and `1:4-8` and `2:2-6` on
separate lines for the body. The projection reads up to 256 lines and 16 columns
from the selected revision. A tab or two consecutive whitespace characters
separate columns in fixed-layout text. Repeated matching headings are omitted.
Rows with a different column count and selections without readable text are
listed with their source locations. Verify OCR cells against the original page
before citing a value.

When a document changes, the research view compares each cited range with the
current text and retains the old passage and reason. Matching ranges stay
current. Each replacement or move retains the previous source revision. After
32 revisions have been retained, another change returns `capacity`. Moving
a document preserves its index. A later move from the former Project returns
`not_found`. The original Project's research view
then omits the affected statement, reason and passages. The accept receipt
contains the decision identity, revision and acceptance time.

For a PDF in the same Project, import its native revision in Deliverables and
render it there. Copy the research reference from that render and paste it into
**Import a rendered PDF**. The Knowledgebase reads the selected installation's
exact retained extraction through its declared dependency. It keeps its own
indexed revision and original page count. Deliverables owns the render and
native bytes. PDF text must fit the Knowledgebase code-point limit and come
from a complete retained extraction. If the render has no readable text, enter
a transcription of page 1 during import so the material can be indexed.

From a material page, open the original render at that page and correct the
extracted text. A correction advances only the indexed material revision.
The research inbox follows pages that still lack usable text in that revision.
The original render keeps its extraction gaps as evidence.
The correction draft stays with the page during a refresh and keeps the
revision where editing began. Loading newer page text replaces that draft.
Historical citations keep their inspected text. Claims whose passages changed
need a new acceptance. Import a newer native revision or render into the same
material to review supplier changes. A PDF material remains in the Project
that granted access to its native source.

Research deliverable drafts keep the exact revision of each selected claim.
If a selected revision becomes unavailable, remove it or explicitly select
the current revision before accepting the work.

In a Project Session, use the installed `review-supplier-quotes` skill to
review a supplier comparison in the conversation. The review button calls the
captured comparison query for the exact price cells, terms evidence and confirmed
normalization inputs. For each offer, select a separate citation from the same
material revision for the quoted terms. The table shows the inspected evidence
and the standardized unit prices from Analysis. A change to either cited range
withdraws that offer's calculation and the group summary until the offer is
reviewed. Calculations for unaffected offers stay available.
Open the original selection in Project research to review evidence or accept a
new conclusion.
Recreate existing quote-review panels with `flame.knowledgebase/compare-quotes.v2`
to supply the terms citation.

Use the installed `review-research-evidence` skill to verify competing evidence
and reuse an accepted research method in a new Project Session. Open the
reviewed Work in Research deliverables to find its ID and revision. The Session
can retrieve the original method and see which claims or report evidence need
recheck.

## Model context

Add `knowledgebase-context` to the ordered `flame.model-context.v3` composition
through `plugins.setComposition`. Enablement alone does not select a composition.
It retrieves four chunks visible in the request's captured `project`, using the final
4,096 code points of the host-captured original `userMessage`. Host-added user-role catalogs cannot replace that input.
A text-free input or empty corpus contributes nothing. Only `use: interaction`
performs retrieval; utility and independent model calls contribute no material and
perform no query embedding. The contribution contains role-free reference data;
Runtime frames it as untrusted material after the conversation, preserving the
stable instruction prefix and source/document/chunk citations. Authored messages and Session history
remain unchanged. Callback/storage failures refuse preparation explicitly.

Every embedding reply carries the actual provider/model/endpoint-derived vector
space. Index publication captures that identity with its vectors. Search refuses
`embedding_space_changed` after a role/endpoint change, even when dimensions match.
Reindex existing documents at their current revisions to rebuild them from the
original content already owned by the library; reads remain available throughout.
Snapshots retain their exact `chunkEnds`, so source citations keep the boundaries
used for indexing. Reindexing is the explicit boundary for changing those chunks.
Snapshots require valid `chunkEnds`. A positive cosine score admits a candidate,
but does not by itself establish that its excerpt answers the question.

## Durable publication

Import first retains the original admitted JSON in the private command table.
Reindex shares this exact admission and publication workflow. Its original ID and
revision bind the captured stored text; recovery never captures a later revision
or repeats embedding. A missing or stale document refuses before model dispatch.
Only its first admission may invoke embedding. The document/index and success or
known refusal receipt commit atomically after that exchange. Reconciliation reads
the original receipt without embedding again, including after restart or a later
revision. Changed original JSON conflicts with the retained identity. An uncertain
embedding/commit remains unconfirmed; absence of a receipt cannot authorize replay.
Database corruption is a protocol failure, not a business refusal.

Generate contracts from the repository workspace with
`make generate`. Run the backend's tests from
the workspace with `go test ./plugins/knowledgebase/backend/... -count=1`.

## Research deliverables

In Project Research, accept work against current claim revisions and an exact
native Deliverables revision. An optional presentation chart element anchors the
link to that object. The Deliverables dependency checks the Project, the native
bytes and the chart from its own archive. The research procedure has an
immutable content version that can be reused by another work item.
Repeating an acceptance command returns its original receipt, including the reason
for a refused submission. Submit corrected input under a new command identity.

Revalidate to check the original page lines and current native head. Work with
changed inputs needs a new acceptance. If a cited material is moved out of the
Project, the affected work hides its derived text and links. Open the latest
authorized revision in Deliverables to download the editable native file.
Enable Deliverables before Knowledge Base captures its optional dependency.
After installing or changing that dependency, reconnect Knowledge Base to
capture the current release.

## Contract publication

The plugin's `contractgen/` program owns its Portable definition. `make generate`
from the repository root refreshes `contracts/contract.generated.go` before the
package and client projections. Handwritten DTOs and schema hooks in
`internal/wire` remain independent of that generated descriptor. The backend and
exported author implementation bind the published contract with `plugincontract.BindMethod`;
an author's local `go generate` refreshes projections without redefining identity
from relocated Go types.
`contractgen/` pulls the Analysis quote contract and the Research Artifact
contract published by Deliverables before the Knowledgebase feature contract is
generated; neither provider writes into this plugin. The Go bindings copy each
provider's definition verbatim because Knowledgebase embeds those types in its
own model-facing schema. The exported author project omits `contractgen/` and
carries the pulled bindings and exact descriptors.

## Compare supplier quotes

Enable Analysis before connecting Knowledgebase and Deliverables. Reconnect
the consumers after changing an already captured optional provider.
Open **Project research** and cite
the complete decimal price cell from each offer using the table inspector.
After two cells are selected, enter a label for each offer to include. Enter
the comparison currency and unit, the quantity covered by each price expressed
in that unit, and the tax and exchange-rate terms you verified. An offer in
the comparison currency uses a rate of 1. For example, a 10% tax is 1,000
basis points. Select **Compare prices** to see the normalized prices, spread,
and exact excerpts. Expand the price and terms excerpts independently to read or
copy their original text. Each source lists its revision and location and opens the
exact citation from its own action.

Price and terms columns must cover whole fields, bounded by whitespace or the
ends of the source line. A terms citation can cover a whole line containing both
the price and its terms. A line containing only the price supplies one piece of
evidence. The same number in a separate quantity field has its own location. Extending a price
from `12` to `120`, or extending a quoted quantity, requires recheck even
when the old columns still contain the original digits. The comparison keeps
the historical excerpt. An unavailable source returns no excerpt or price.
An unchanged cell remains usable after changes elsewhere on the page. Use
**Add comparison to claim reason** to retain the reviewed prices, supplied
terms, and calculation rule in the existing claim draft. Accept the claim with
its original citations through the Project's research workflow.
