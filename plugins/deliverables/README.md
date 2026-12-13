# Professional deliverables

`flame.deliverables` creates, imports, revises, inspects, renders and exports
editable documents, workbooks and presentations through one declared plugin
capability. Its workspace component and model tools use that same application.

## Ownership

An immutable revision's native DOCX, XLSX, PPTX or PDF bytes own its content.
The document aggregate owns its identity and current revision. A change requires
the exact expected current revision and creates a new revision; it never rewrites
history. Restoring an earlier revision is such a change: the new revision
carries that revision's exact native bytes and names it, and every revision in
between stays in history. Structured creation instructions are command
evidence, not a second editable document. Imported packages are edited by
explicit, bounded operations on selected parts. Unsupported edits are refused
rather than round-tripped through a lossy reconstruction.

The private SQLite archive owns revisions, derivative assets and original command
receipts. Receipts bind the validated canonical input by digest, so retired upload
chunks leave no payload in the ledger. Business payload bytes and pending-command
admission are budgeted independently of retained outcomes. Completed identities
remain readable and cannot recreate a discarded upload or removed document.
Preparation produces native bytes and evidence. The archive advances the current
document, publishes the revision and settles the command in one transaction.
The backend SDK owns transaction admission and fences the original connection
after an unconfirmed rollback. Reads and receipt lookup resume only after reopening.
A cancellation observed before publication can be confirmed in its original
receipt. When a confined worker has exited and cleanup succeeds, an Office or
PDF deadline settles as `engine_timeout`. Owner shutdown settles active and
waiting work as `engine_closed` or `formats_closed`. These receipts are
available before and after restart. When a process takes exclusive ownership of
the archive, any remaining
pending admission has no committed archive change. Startup records an
`interrupted` receipt for each such command. A retry uses a new command identity.
Runtime continues to own runs, model work,
authorization and tool recovery. The plugin has no independent agent or job loop.

Inspection, rendered PDF, page images, checks and visual-review observations are
derived evidence tied to an exact source revision and hash. A new revision has
no inherited render or review. Structural validity, formula results, successful
rendering and visual review are distinct observations. None establishes that
the author's statements are true. A result opens its exact retained revision in
the reader. PDF revisions and links to retained render pages show their preview
first. Render evidence is available on demand, with errors shown beside the
preview. The document library keeps its filter and position for the return.
The reader offers the current revision from a historical revision's title.
Opening a revision from the library, switching revisions, or saving a new one
keeps that exact address in the current pane for recovery. Returning to the
library clears the address.
The component keeps an explicit viewed marker per revision in the graphical
client's profile. Result cards show that marker alongside the format. The
preview uses Word body text, on-slide text or worksheet names from that revision.
The Work Index lists an unviewed current revision when a retained Tool result
ties it to a Session. Saving a newer revision leaves the earlier result card
addressable and projects the new head into the review list once its Tool result
is committed. Imported or author-created files enter this list through a
recorded Agent result.
File saving belongs to the host and does not advance a document's review or
delivery state.

A document records the Project it was created or imported in: the calling Run's
captured Project for a model Tool, the active Session's Project for the workspace
component. A model never names one. Inside a Project, `list` returns only that
Project's documents; elsewhere it lists every document. Operations on a known
document identity are not scoped. Runtime owns the Project itself, so archiving
one changes no document.

## Format boundary

`contracts/content.ts` publishes the supported content and edit vocabulary.
`backend/formats` owns native creation, package admission, inspection and local
editing. DOCX and PPTX creation use native editable Office objects. XLSX creation
retains typed values and formulas; formula caches supplied by a model are never
accepted as calculated results. Imported files retain the original bytes, and
local edits preserve untouched package parts. Macros, active embedded payloads,
unsafe relationships and packages exceeding admission limits are refused.

PDF is an import, inspection and explicit-edit format and an Office-rendering
output. Preview uses page images from the actual PDF, not a separately authored
HTML approximation. The catalog states supported operations and fidelity limits.
Template workflows import an original file and apply those local operations;
there is no claim of arbitrary Office feature support.

| Format | Native creation                                                                                        | Revision operations                                                                                    |
| ------ | ------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------ |
| DOCX   | Rich text, headings, lists, tables, PNG/JPEG images, headers, footers, page numbers and references     | Replace exact text runs; append or insert paragraphs; delete body blocks; set paragraph styles         |
| XLSX   | Typed cells, formulas, styles, comments, tables, merges, freeze panes and editable bar/line/pie charts | Set exact cells; invalidate dependent caches; recalculate through LibreOffice; export one sheet as CSV |
| PPTX   | Editable text, shapes, tables, charts, images, notes and masters                                       | Replace exact text; set element frames; add text boxes and shapes; delete elements; replace chart data; insert slides from a layout; reorder, duplicate or delete slides |
| PDF    | Produced by the actual Office renderer                                                                 | Import passive classic-xref PDFs; rotate/reorder pages; fill supported AcroForm fields                 |

Workbook creation preserves worksheet names exactly. The native writer accepts
up to 31 UTF-16 code units per name. A longer name fails before a revision is created.

The catalog is the executable schema and limitation reference. Imported PDF object
streams, encryption, signatures, attachments and active content are refused. PDF
text-body rewriting, redaction and arbitrary Office object restructuring are
outside the declared edit vocabulary. Unsupported form glyphs fail rather than
producing a falsely successful appearance update.

Create a DOCX run with a URL or add an optional link when appending a paragraph
in the revision editor. A link copied from Project Research opens the exact
inspected source selection. Native export retains both the hyperlink and its
editable display text.

Content JSON uses Frame's exact numeric codec before projection. Values that cannot
be represented faithfully are refused at authoring boundaries. Imported workbook
numbers outside that projection remain native decimal text in inspection; CSV
retains their original numeric lexemes. Formula-like string values are escaped
for spreadsheet consumers, and missing or error formula caches prevent CSV export.

### PDF scan evidence

For imported PDF revisions, the render report retains embedded text in page
order. When Tesseract is configured, it also reads pages where Poppler found
no embedded text. Each such page carries an OCR, empty or failure observation
beside the original preview. The extracted text uses a form-feed separator
between pages, including empty pages. A render retains up to 256 KiB of UTF-8
text and reports truncation when the extraction exceeds that limit.
OCR preserves multiple interword spaces
for fixed-layout table inspection. Use the original preview to verify text
and placement before citing it. Rendering leaves the native revision intact.
In a Project, copy the research reference from a retained render to import its
extraction in Knowledgebase. The reference selects the native revision, render
and original page evidence without rendering or copying the PDF again.

Configure Poppler text extraction, an absolute Tesseract executable and the
read-only directory that contains `eng.traineddata`. Admit the binary, library and trained-data roots
through the existing installation settings. OCR shares the renderer's
confinement, limits, cancellation and scratch cleanup.

## Interaction

The workspace page supplies guided document, table and slide creation, advanced
schema-based input, resumable imports, revision history, local edit forms, actual
page previews, attributed reviews and download controls. Semantic document
operations are available as model tools. Binary staging and transport
(`upload`, `append`, `discard`, `download`) remain typed host/UI operations;
models can inspect staging metadata with `list_uploads` and import an already complete,
verified upload by identity. Models export immutable asset metadata instead of
moving a file through base64 tool messages. The additional read-only `view_page` tool
returns an actual retained PNG so a model can examine the render it is reviewing.
Every method declaration explicitly selects its `model` or `host` audience;
adding a new method cannot silently expose a new transfer operation to the model.
`backend/model.ts` names, titles and describes each model Tool and its input.
A Tool whose method name is a noun takes a `<verb>_<object>` name, such as
`read_slides` for `slides` or `list_revisions` for `history`. A model method
without a Tool there stops the backend at startup.

Pass the format's create object directly as `content`. For edits and suggestions,
pass the array from the edit schema as `operations`. The objects retain the
format's original keys. Only the typed methods use `contentJSON` and
`operationsJSON`. The Tool boundary encodes those payloads before projecting
numeric pagination fields. Lists default to one full page. Creating or importing
a file without `provenance` records no sources, assumptions, units or instructions.

### Live editors

A PPTX, XLSX or DOCX revision opens in its format's editor. Each editor reads
the revision's projection (`slides`, `sheets` or `blocks`) and collects changes
in a local draft with undo. Saving submits one edit against the draft's base
revision. The browser stores each draft by installation, format and document,
so editing one document leaves other open documents' drafts available. A reload
restores the recorded draft when its operations still fit the editor's staged
edit vocabulary. Storage that is full or unavailable keeps the draft in the page.

When the current revision moves past the draft's base, the draft is compared
operation by operation. Clean changes are re-addressed to the current revision,
changes it already contains are dropped, and changes made on both sides keep the
current value unless the user keeps theirs, which then carries the current value
as its precondition. The native write still refuses anything that changed after
that choice.

"Hand to Agent" appends the saved revision's document, revision and selected
identities to the conversation's Composer draft through `context.composer`. The
user chooses whether to ask a question, request suggestions or request an
edit and can add instructions before sending. A question requests an answer
in chat only. The model resolves the identities with the same projection. A Slides reference can be sent while edits are
unsaved. It names the revision shown beneath the local draft and leaves the draft
in the editor. Word and workbook references require the draft to be saved or
discarded. Hosts without a Composer
collaborator get "Copy reference for Agent" instead.

A link names a document, optionally a revision and an object: a slide or
element, a sheet's cell or a document block. "Copy link" in each editor links
the shown object and pins the revision when the editor shows an earlier one or
the object is a document block, whose identity is a position; otherwise the link
follows the head. Opening a link reads the head when it names no revision and
selects the object once the editor shows that revision. A newer link or archive
selection retires any earlier pending head lookup. A completed create,
import, edit, recalculate or restore tool call shows its revision in the
conversation with "Open", which opens that exact revision beside it.

"Agent suggestions" are edits the model proposed with `suggest` against the
exact revision it read, instead of changing the document. The native format
process admits the editor's staged operations and requires each text run to
appear in that revision's editor projection. It then tests the complete edit
against the native bytes without publishing a revision. The person picks edits
and adopts them into the local draft, where they review and save as usual.
Adoption replaces overlapping edits at the exact revision. A deletion covers
the entire object and its editable contents. Undo restores the previous draft.
A suggestion on an earlier revision becomes a draft on that
revision and reaches the head through the draft's reconciliation; a draft on
another revision has to be saved or discarded first. Adopting or dismissing
settles the suggestion once, and the model can read the outcome.

"Comments" holds threads anchored where they were made: the revision, the
editor's object (a slide or element, a cell or a block) and that object's text
then. A Word block's position belongs to its original revision. Showing its
thread from a different revision opens that exact revision and block. A cell,
slide or element can be shown in the current revision while its identity is
present there. If it is gone, the thread opens the original location and retains
its quote. People open, reply to, resolve
and reopen threads; the model reads them with `list_threads` and answers with
`reply`, optionally naming the revision that addresses the comment, and never
resolves one. The three handoff actions ask for an explanation, a proposal
or an edit. Each adds a draft reference anchored to the original revision with
the thread version, object, quote, first comment and exact selected message. It does
not submit a Run. A reply naming a revision opens its Changes comparison.
Resolution and reopening require the exact thread version shown. A reply or
status change advances that version. Replies append to the current thread
independently. A stale decision fails with `thread_conflict`. Replaying a
confirmed decision returns its original receipt without changing the thread. Each message records its author's original invocation, not a name.
The archive owns threads with their document, so removing the document removes
them, and they count toward the archive's capacity.

Each annotation is stored as one record. SQLite derives its document key,
identity and filter state from that record. Follow the `next` cursor even when
a page has fewer entries than requested. Large annotations can fill a page
on their own. A settled suggestion always
includes the time of the decision and the ordered, zero-based indices
adopted into the draft (empty for dismissal). That receipt does not claim
publication. A later human save can link the unmodified choices to a new
revision. The archive checks the original document, parent revision, decision,
unique indices and exact operation values. The revision and its links commit
together. Editing a choice drops that attribution, undo restores the prior
step, and rebasing drops the old links. Reviewers can open the saved comparison
from the decision history.

Activity for a revision is a read-only view of its creation, comments, suggestion
decisions, published choices, renders and page reviews. It uses the original
timestamps and links to the relevant objects, comparisons and renders. A render
lists pages without a human review of that exact render. Coverage includes
requests for changes. It does not imply acceptance. A model review, a viewed
revision or a review of a different render cannot satisfy that coverage.

Both lists read all bounded pages, retain prior results on failure
and flag incomplete data. The archive reports open threads and pending
suggestions. A head associated with a recorded tool result stays in the Work
Index while either count is positive, even if the head has been viewed.

"Changes" lists what the shown revision changed since an earlier revision of
the same document, by default its parent. The list is derived in the component
from both revisions' projections, so it covers what the editors show: slides
added, removed or moved and their element text, frame, chart-data and notes
changes; cells by sheet; and document blocks. Block identities are positions,
so blocks are aligned by their exact XML and paired by text. Text changes are
marked word by word, and a change that still exists in the shown revision
selects its target. A chosen earlier revision stays the base while the editor
follows the head, so the list keeps everything since that revision.

**Slides.** Each element's native frame is drawn as a selectable box; this is an
editing surface, not a rendering, and actual page images remain the render
evidence. Elements can be dragged, resized, nudged with the arrow keys (Shift
moves an inch) or reached from the element list, which also lists elements
without a frame. Frame, text, chart-data, legend position and deletion changes
go to the draft. An editable chart title uses the native title text runs. Legend
position has its own precondition, so it can merge with a concurrent title or
data edit.
Inserting, reordering, duplicating and deleting slides and adding a text box or
shape submit immediately and need an empty draft; the editor then selects what
was added. A new slide takes its layout's title and body placeholders, each
with one empty run, so the same text editing fills them.

**Workbooks.** A sheet is a cell grid with windowed rows and fixed-width,
windowed columns. Its active cell stays mounted and is announced through the
grid's active descendant. Arrows move, Shift extends the range, Enter, F2 or
typing edits, and Delete clears the range in one undo step. Tab leaves the grid
in navigation mode; Enter or Tab commits an entry and moves to the next cell.
Composition keys belong to the active input, not to the grid's commands.
Entries become typed `setCell` values; a number that
the exact numeric codec cannot hold stays text. Cells in merges, tables and
shared-formula regions are locked with their reason, except a merge's anchor. A
formula shows its formula until the workbook is recalculated, because cached
results are never authored.

**Workbook results.** Select a destination cell, choose another workbook
in the same Project and enter a source range. Review the exact cells and
values before saving a new revision. The source is read again by the backend.
The source and destination heads must both still match at commit. Every
destination carries its native precondition. The update transfers dense
rectangles of representable scalar values within the edit limit. Formula
values require an explicit recalculation of the source, which is itself a
new revision. The update stores the source revision, hash and address pairs
as processing evidence. Opening the results section or refreshing it checks
the retained source against the current list. Choose **Preview latest values
at the saved addresses** to reread that workbook and reuse every recorded
address pair, independent of the current grid selection. If any source
value or sheet is unavailable the entire preview is blocked. Saving still
requires explicit confirmation and fresh destination preconditions.

**Documents.** Body paragraphs render with their style, list and alignment;
tables and other blocks are read-only here. Editing a paragraph's text changes
only the runs the edit touches, so untouched runs keep their formatting.
Paragraphs can take a Normal or Heading 1–3 style, be inserted after a block or
at the start, and be deleted and restored. Block identities are positions, so
every block operation carries the hash of the block's exact XML and is refused
once that block changed or moved. Text boxes, headers and footers remain
reachable through inspection items.

### Bounded model inspection

The native archive, complete typed contract and original receipts remain the
business owners. `backend/model.ts` owns only a read-only model projection; no
new evidence database or reconstructed source document is introduced. Model
text results have a 32 KiB UTF-8 limit. Structured tool results retain the complete
original value, including native identities, provenance and original reports.
The same pure command projection is used for the initial result and receipt
recovery. Actual page images remain image content, outside this text budget.

`slides` projects one PPTX revision from its native bytes in the confined format
process: slide order, top-level element identities, frames in EMUs, text runs,
notes, chart data and the slide layouts `insertSlide` accepts. It is derived on each read and never stored, so every
existing revision has it. A placeholder without its own frame reports the
layout or master frame it inherits. Element identities are the slide part plus
the element's `cNvPr` id; text-run identities remain the `replaceText` ids.

`sheets` projects an XLSX revision's sheets: dimensions, frozen panes, locked
ranges with their reason, and each cell's shown value, exact `setCell`
precondition and, when one exists, the input that reproduces it. Formula results
are blank until recalculation. `blocks` projects a DOCX body: paragraphs with
style, list and alignment facts and their text runs, table cell text, and every
block's identity and precondition hash. Both are derived per read like `slides`.
The model reads these projections with `read_slides`, `read_sheets` and
`read_blocks`.

Element edits name the exact source revision. `setFrame` and `setChartData`
carry the value they replace as `expect`, so a stale value is refused instead
of overwritten, while edits to other properties still apply on a later revision.
New charts and chart title or legend edits correct the legacy table range in
the chart's embedded workbook. Readers such as Keynote can open the resulting
chart with its original series ranges and values.

`setChartData` keeps category and series counts. It regenerates an embedded chart
workbook only when that workbook holds nothing but the chart's ranges; otherwise
the edit is refused so Office's "Edit Data" cannot revert the chart. Duplicating
a slide copies its notes and charts; deleting one removes only the parts that
deletion disconnected and refuses slides that custom shows or links still use.

`read_catalog` returns a short format, engine and limit overview. Request
`{"format":"docx","section":"edit"}` for one original edit schema, or choose
`create` or `example`; `engines` and `limits` read those exact sections. The model
does not receive every native authoring schema on each discovery call.

`read` without a path returns the document/revision/hash identity, native asset
identity, inspection counts and whether the retained inspection was truncated
by its original format owner. For details, pass that exact `revision`, its returned
`sourceSha256` and a path
such as `["inspection","items"]`, `["inspection","checks"]`,
`["revision","provenance"]`, `["assessments"]` or `["processing"]` when present.
Paging without both source identities is refused, and the expected hash is
checked against the original native revision. A later edit cannot shift a
continuation to a different native source. The document header remains the
aggregate's current projection; its `head` can advance. Assessment headers are
append-ordered current records for the pinned native revision, not a frozen
historical list. Their original identities select immutable reports.
`read_assessment` similarly defaults to an
exact report summary; `["report","pages"]`, `["report","checks"]`,
`["report","extractedText"]`, `["report","notes"]` and `["assets"]` select
its original evidence where applicable. A rendered report still reports its
unverified font status and error/warning counts; a successful render is not
treated as a visual review.

Large selected collections return original keys/indexes, complete small entries
and explicit references for larger entries. Append an entry's `key` to the path
to read that value. `offset` continues at `nextOffset`; collection pages contain
at most 32 entries and may return fewer to fit the byte budget. Strings page by
Unicode code points, with explicit total and continuation positions, so their
original content can be reconstructed exactly. Missing paths, invalid offsets
and excessive selectors are refused. Projection pagination does not alter or
hide the format owner's separate retained-inspection truncation flag.

Create and import each have one inline disclosure entry. Closing either keeps
its local draft and native-file selection; reopening resumes the same form.
Disclosure owns expansion, while the existing forms and command/upload owners
retain their inputs and recovery state.

Display-language changes update labels and browsing dates without replacing the
captured I/O lifetime. Unsubmitted create/import/edit drafts, the selected File,
accepted pages and revision selection, pending reads and original command
observations remain with that capture. Replacing its Runtime, component namespace,
callable binding, tracking function, cancellation signal or save capability
retires the old workspace and its observers; it does not replay or retract a
command.

"New document from this revision" starts another deliverable from the shown
revision, such as a template: its first revision is a copy of that revision's
native bytes, so masters, layouts, theme, fonts and chart styles come with it,
and the source document and revision are recorded as its processing evidence.
Later changes to the source do not affect the copy, which then grows with the
usual edits, including slides inserted from the template's layouts. The model
does the same with `copy`.

A historical revision in the revision history can be restored. The restoration
expects the head that the reader shows, so a newer head refuses it; the editor
then follows the restored head, and its Changes list shows what restoring
changed.

Document and revision-history pagination keeps its controls focusable while a
read is pending and at page boundaries. Pending controls reject repeat activation;
settlement preserves the user's current focus, including a later move to another
control. Background invalidation follows the selected archive or history cursor
while navigation is pending. Read failures retain the accepted page and its
available navigation.
The exact revision being read remains a selectable option alongside each history
page, so paging does not replace its label with a raw identity or change selection.
Opening a retained document, a completed command's revision or the Inspector's
current revision from its focused control moves focus to the stable
revision-history region before the read settles. This includes the region's
first appearance and an exact revision that is already selected, which is not
read again. Activation without that focus, or from a retired context, leaves
focus unchanged. If the pending page lacks room to reveal the reader, settlement
reveals that same region beneath the shared Panel controls only while it still
owns focus. Another control's focus cancels the opening intent, including a
return to the original catalog row. Settlement retires the intent; Refresh and
background reads do not originate it.
Refresh uses the same focusable pending boundary while the list or catalog rereads.
Refresh and Back to document list remain above the shared Panel reading viewport.
Returning uses the archive row and reading position from the last catalog
opening. If that row is unavailable, focus goes to the current title search.
The catalog keeps its query, format and accepted page, and the revision reader
keeps its selection and local disclosures.
An unread selected revision uses its short identity until metadata is available.
The history region's existing identity disclosure keeps the full document and
revision identities available during reading and after failure. Native facts
appear only after a successful read; settlement preserves the open disclosure
and its focus.

Browsing dates follow the host locale and local time zone. Only the backend's
canonical ISO timestamps are interpreted; other recorded text stays unchanged.
The identity disclosure retains exact document and revision creation times from
accepted metadata, including milliseconds and the UTC designation. Missing
metadata does not acquire an inferred time.

Inspected items show a bounded content excerpt before their native kind and
identity. Expanding an item exposes the complete retained text with its original
whitespace. Preview boundaries preserve whole graphemes; empty items retain their
identity instead of invented content. Search continues to use the full retained
text and exact native identity, with the same whitespace normalization as the
excerpt. Local page boundaries stay focusable and reject unavailable activation,
keeping keyboard reading in the inspected list.

Each rendered page thumbnail opens its original PNG in the shared image reader
for local zoom and panning. The captured revision, render and page identity remain
with the preview owner. Opening, zooming or closing the image does not mark a
review accepted or change the selected page. Existing review controls continue
to own those observations.

The ordinary workflow is create/import, inspect, revise, recalculate if required,
render, examine pages, record review, and export. Each edit captures the expected
current revision. Each review captures its revision, render and reviewed page set.
An old page's successful review cannot certify a later edit. A disconnected
component retains its original command handle and consults that receipt; it
cannot turn an absent receipt into permission to execute again.
The current observation reserves its command before starting recovery or
retirement, and only that attempt can settle the outcome.

## Execution and evidence

LibreOffice is the only Office rendering and workbook recalculation engine.
Poppler reads the actual PDF and produces page previews and text. Tools are
explicitly configured by absolute paths on the Runtime host. Each invocation
uses a private profile and scratch directory, a scrubbed environment, bounded
outputs and a deadline. Linux uses bubblewrap and macOS uses Seatbelt; unavailable
confinement is an explicit refusal, never an unrestricted fallback. No model
argument can name an executable, shell command, host path or remote resource.
macOS also refuses execution under an incompatible inherited Seatbelt profile;
the plugin does not retry outside its required confinement.

Linux also requires `/usr/bin/prlimit` and a read-only procfs mount inside its
private PID namespace. Dynamic loaders use `/proc/self/exe` to resolve libraries
relative to their executable; an empty procfs cannot satisfy that dependency.
A host that prohibits the private mount is refused. Hosts enforcing
[AppArmor user-namespace restrictions](https://documentation.ubuntu.com/security/security-features/privilege-restriction/apparmor/#apparmor-unprivileged-user-namespace-restrictions)
must permit bubblewrap to create its private namespaces; CI loads Ubuntu's
packaged `bwrap-userns-restrict` profile. The sandbox applies address-space, CPU,
single-file and diagnostic-output limits before executing any renderer, including
version probes. Debian-family packages also require read-only access to the shared
LibreOffice configuration in `/etc/libreoffice`. macOS applies CPU, single-file and
open-file limits before execution
and samples resident memory every 25 ms, terminating the process on excess or
measurement failure. This sampled threshold allows brief overshoot; it is not a
kernel address-space limit. All bounds are published by `contracts/limits.ts`. Optional
`FLAME_DELIVERABLES_TOOL_ROOTS` is a JSON array of specific canonical installation
directories needed by tools outside the system directories. General home,
workspace and root directories, or paths overlapping plugin data, are refused.
Private plugin data must also remain outside every fixed system read root.
On Linux, configure the distribution's `libreoffice` entry point, whose startup
wrapper owns profile initialization and restart within the private PID namespace.
Homebrew Poppler on macOS requires both its `Cellar` and `opt` directories as
installation roots because its dynamic libraries use `opt` symlink paths.
Fonts in user homes are not exposed. macOS runs the pinned LibreOfficeKit native
worker directly with `process-fork` denied. The desktop `soffice` launcher depends
on desktop IPC and GUI services even with `--headless`, so it is not an accepted
macOS installation. The native worker uses the same private profile, resource
limits and process owner; no GUI, network or child-process permission is added.
Its release manifest and executable are verified before invocation, and its
report identifies the pinned LibreOffice core and native package versions.

The private LibreOffice profile disables macros and external-link updates and sets
`OOXMLRecalcMode=0`, the engine's always-recalculate-on-load mode. It leaves
`DisableActiveContent` unset. LibreOffice loads charts as embedded objects, and
that switch renders every chart blank. Package admission already refuses OLE,
ActiveX, macros, external data and fields, so the only embedded objects that
reach the renderer are admitted chart workbooks. The sandbox still denies
network access and child processes.
The Office adapter prepares that profile and captures its invocation and output
paths together. The rendering owner retains confinement, resource limits and
cleanup of the invocation directory.
Workbook recalculation uses the same profile on macOS and Linux, including for
files saved in manual calculation mode with stale formula caches.
The macOS PDF export limits embedded images to 300 DPI; page preview dimensions
remain independently bounded.
Each page is rasterized separately with bounded pixel dimensions; outputs must be
regular, unlinked files with admitted sizes. A process returning zero without its
required PDF, workbook or page image is a failure. Retirement terminates and joins
the confined process and any Linux descendants before removing scratch. Unconfirmed process exit retains the
private directory and prevents another engine call.

Recalculation is an explicit conversion into a new native revision, retaining its
original. The resulting workbook is inspected for missing cached results and
formula errors. Engine versions and exact source/output hashes accompany the
observation. LibreOffice's rendering and conversion can differ from Microsoft
Office; page images require actual visual review before claiming visual quality.

Native package parsing runs in a separate single-operation managed Node process
inside the same OS confinement boundary. Parsing operations run one at a time in
arrival order, so open editors reading a revision and an edit of it wait for each
other instead of being refused; at most eight are admitted at once, beyond which
a call is refused as busy. Its invocation directory and packaged
code are read-only, and the OS boundary isolates network access. Node permissions
add a code-only filesystem grant and deny child-process creation; they do not own
network isolation. Parsing has a 256 MiB JavaScript heap, a 2 GiB memory budget
and a 60-second deadline. The external Office/PDF operation has a 4 GiB memory
budget and a 120-second deadline. Linux enforces the memory budget as address
space; macOS uses the resident-memory observation described above. Both callers use one process owner
to join cancellation with actual process exit; unconfirmed exit retains scratch,
closes the caller to subsequent operations and is not a known success.

Configure these installation inputs in Flame. Environment names are the backend
projection of those inputs, not an alternative configuration owner.

| Installation input        | Backend projection              | Value                                                                                        |
| ------------------------- | ------------------------------- | -------------------------------------------------------------------------------------------- |
| `office-executable`       | `FLAME_DELIVERABLES_OFFICE`     | Absolute staged `dsoffice` path on macOS; distribution LibreOffice entry point on Linux      |
| `pdfinfo-executable`      | `FLAME_DELIVERABLES_PDFINFO`    | Absolute Poppler `pdfinfo` path                                                              |
| `pdftoppm-executable`     | `FLAME_DELIVERABLES_PDFTOPPM`   | Absolute Poppler `pdftoppm` path                                                             |
| `pdftotext-executable`    | `FLAME_DELIVERABLES_PDFTOTEXT`  | Absolute Poppler `pdftotext` path; optional text extraction                                  |
| `tesseract-executable`      | `FLAME_DELIVERABLES_TESSERACT` | Absolute Tesseract executable for PDF scan recognition                                        |
| `tesseract-data-directory`  | `FLAME_DELIVERABLES_TESSDATA`   | Absolute admitted directory containing `eng.traineddata`                                      |
| `tool-installation-roots` | `FLAME_DELIVERABLES_TOOL_ROOTS` | JSON array of specific read-only installation directories when system roots are insufficient |

Creation, inspection, native editing and native export do not require Office or
Poppler. Native parsing still requires bubblewrap and `prlimit` on Linux, or
Seatbelt on macOS. Office rendering needs LibreOffice, `pdfinfo` and `pdftoppm`; PDF rendering
needs the latter two. Recalculation needs LibreOffice. An unconfigured engine is
visible in the catalog and refuses only operations requiring it. Format processing
currently requires Linux or macOS; Windows does not silently run without limits.

### macOS Office installation

From this plugin directory, stage the pinned native package for the current
architecture into an absolute installation directory:

```sh
node scripts/office-toolchain.mjs --output /absolute/toolchains
```

The command prints the executable path to use for `office-executable`. Add its
package directory (the parent of `bin`) to `tool-installation-roots`, alongside
Homebrew's `Cellar` and `opt` directories when using Homebrew Poppler, or `/opt/local`
when using MacPorts. CI builds against a pinned MacPorts ports tree on both macOS architectures.
MacPorts can use a matching binary archive or build from the pinned port's
verified source. The three PDF executables are installed under `/opt/local/bin`. Homebrew
[no longer publishes new Intel bottles](https://docs.brew.sh/Support-Tiers), so
MacPorts is the supported Intel installation route. Existing
macOS installations must replace their `soffice` input and its installation root
with these values while the backend is quiescent, then select the rebuilt plugin.
No artifact data migration is required.

`backend/office-release.json` pins the Apple Silicon and Intel package URLs,
archive integrity, manifest and executable hashes. Installation verifies the
archive before extraction and every manifest file before publishing the directory.
The full package, including licenses, notices and corresponding source, is retained.
`--offline` uses the prepared archive cache; `--arch arm64` or `--arch x64` stages a
specific macOS architecture. Reusing an installation checks its files again and
refuses corruption; replace a damaged, quiescent installation as a unit. Runtime
activation does not download or repair tools.

## Delivery

Uploads and downloads use bounded, offset-checked chunks. The archive admits the
declared byte count and SHA-256 before importing an upload. Export can return the
native file, the rendered PDF or a ZIP containing the native revision, available
derivatives and a source-bound evidence manifest; XLSX also exports one inspected
sheet as CSV. Saving uses the public
`ComponentContext.saveFile` capability. Browser download requests are distinguished
from confirmed native writes and user cancellation.

Files remain in `PLUGIN_DATA/deliverables.db`; the plugin does not invent a second
workspace file identity. Sources, units, assumptions and reproducibility notes are
author-supplied provenance and remain distinguishable from observed checks.
External sharing and messaging continue to belong to their existing connectors.

## Development

The thread version and suggestion selection constraints require a fresh
development archive. Preserve older data separately. The current schema does
not open or convert those archives. Rebuild the host and installed plugin
together to use the new descriptor.

Install dependencies at the repository root. Generate contracts and components
with `make generate`. The [Go plugin SDK](../../sdk/go/plugin/researchartifact)
owns the Research Artifact contract. This plugin publishes its implementation
from the SDK descriptor in `contracts/research-artifact.json`. The author
export includes this descriptor. A provider can expose its document reader as a workspace view
with material `document`. The research link target is JSON with `document`
and `revision` IDs and an optional `render` containing the render `id` and
one-based `page`. The view validates that selection before opening it.

Build and export through the ordinary first-party tooling:

```sh
node tooling/plugins/build-packages.mjs --plugin deliverables --output /absolute/new/packages
node tooling/plugins/build-author-kit.mjs --plugin deliverables --output /absolute/new/author --offline
```

The managed Node backend is bundled with its dependencies. Activation performs
no npm install. LibreOffice, Poppler and the platform confinement tool are external
host prerequisites; their binaries are not included in the plugin archive.

For explicit host qualification, configure those environment projections and run
`FLAME_DELIVERABLES_NATIVE_TESTS=1` with the backend test runner. The native tests
exercise the production confinement, actual DOCX/XLSX/PPTX rendering and observed
workbook formula results. Ordinary tests remain independent of host renderer
installation. For the mixed-PDF qualification, configure the Poppler and
Tesseract settings and set `FLAME_DELIVERABLES_OCR_TESTS=1` when running
`engine.native.test.ts` or the Runtime research scenario. Workspace CI
configures LibreOffice, Poppler and Tesseract, and verifies the same English OCR
data on both platforms before running checks. The native save panel requires
qualification on macOS.

The public component SDK now requires binary `saveFile`; `saveTextFile` has been
removed from the host contract. Rebuild the host and external SDK consumers
together. Existing installations must explicitly install/select the rebuilt
release. Private archive schemas are exact: an incompatible directory is refused
and must be retained separately, with no implicit conversion or compatibility
reader.

## Design references

[Claude file creation](https://support.claude.com/en/articles/12111783-create-and-edit-files-with-claude)
motivates a complete editable-file workflow across documents, spreadsheets,
presentations and PDF. [Manus native PowerPoint](https://manus.im/blog/manus-ppt-slides)
supports authoring native editable chart/table/master objects directly.
[ChatGPT Slides](https://help.openai.com/en/articles/20001605-creating-and-collaborating-on-slides-in-chatgpt)
emphasizes revision and review of the exported result. Flame implements those
principles through its existing plugin lifecycle rather than another artifact or
agent runtime.

ExcelJS remains confined to the managed workbook writer; it is not a Web startup
dependency. Its supported styles, typed cells, formulas, tables, validation,
conditional formatting, images, chart-part edits and imported-package preservation
must survive any replacement. ExcelJS 4.4.0 is the latest release in the
[upstream release channel](https://github.com/exceljs/exceljs/releases); its deprecated
transitive archive/CSV dependencies remain maintenance debt. A dependency update
must inspect that selected tree and audit results, then run workbook creation,
import, local-edit and actual LibreOffice recalculation/rendering regressions before
adoption. A new upstream release, a relevant advisory or an independently reviewed
maintained replacement triggers this work. Cross-major overrides of archive or
filesystem dependencies do not establish API compatibility and are not used to
hide installation warnings. The current pin is retained until that qualification
succeeds; an empty advisory result does not remove this maintenance requirement.

The native writers are [docx](https://docx.js.org/),
[ExcelJS](https://github.com/exceljs/exceljs) and
[PptxGenJS](https://gitbrent.github.io/PptxGenJS/); PDF edits use
[pdf-lib](https://pdf-lib.js.org/). They do not own Flame revisions or receipts.
Workbook calculation belongs to LibreOffice, not model-supplied formula caches.
Its [command-line interface](https://help.libreoffice.org/latest/en-US/text/shared/guide/start_parameters.html)
and [recalculation enum](https://docs.libreoffice.org/sc/html/calcconfig_8hxx_source.html)
define the engine invocation/profile behavior. Bundled dependency licenses are
retained in `package/THIRD_PARTY_NOTICES.txt`.
