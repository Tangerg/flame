# Knowledge base

[Build and enable the package](../README.md#build-a-distribution), configure
Runtime's embedding role and open **Project research** from a Project. It
holds the Project's materials, the conclusions drawn from them and the
deliverables made from those. The library owns source documents, retained
revisions, citations and their vector index in `PLUGIN_DATA/knowledgebase.db`.
Reading a stored source requires no embedding.

## Add source material

- **Text or Markdown** uses UTF-8. A form feed starts a numbered page.
  Import with `expectedRevision: 0` for a new ID. Replacing a document
  requires its current revision and scope. To move a text document, use
  the move operation. Deletion retires that identity.
- **PDF** requires [Deliverables](../deliverables/README.md) in the same
  Project. Enable it before Knowledge base captures its optional dependency.
  Reconnect after changing the selected release. Render the native PDF there,
  choose **Copy research reference** and paste it under **Add material**. Use a
  complete retained extraction. For a document without readable text, supply a
  transcription of page 1. Correct other pages against the original page.
  A correction keeps changes to other pages. If the same page has been
  edited elsewhere, compare the two texts and continue editing the one you
  choose. Save it separately. A different source PDF or preview requires a
  new correction.
- **Visibility** includes shared documents and those in the selected Project.
  Omitting the Project selects the shared library. A model can use only its
  Run's captured Project. A PDF stays with the Project that granted access.
  Archiving a Project leaves its documents intact.

Open the latest revision to replace, move or delete a material. The dialog
keeps the revision you opened. If someone changes the material, review the
latest revision and start again. A destination must still be an active Project
when you submit a move.

See the [operation reference](package/io.github.tangerg.flame/contracts/API_REFERENCE.md)
for typed requests. A shared text import can use the following input.

```json
{
  "content": {
    "id": "guide-1",
    "title": "Guide",
    "source": "docs/guide.md",
    "text": "Flame owns durable Runs."
  },
  "expectedRevision": 0
}
```

## Verify a claim

1. Find a material by its title, or search the contents with Enter, and open
   the passage. A positive similarity score is only a retrieval signal. Check
   the exact document revision, page and inclusive line range.
2. Select the words, or press a line's number and extend from it with Shift.
   Part of a single line is cited by one-based Unicode code-point columns,
   more than one line always as a whole. Cite a table with its header, inspect
   the rows left out and verify OCR values against the original page.
3. Accept the conclusion with the reason its passages show it. An unfinished
   one stays on this device when local storage is available. If saving fails,
   choose **Retry** before leaving the project. **Copy link** preserves the revision and the
   passage. After a source edit, a passage that only moved is found again and
   one that changed has to be cited again. A material moved outside the Project
   withdraws affected text and links from that Project.
4. Accept a deliverable against current claim revisions and the exact native
   document revision. Revalidate after a change to either. A new head needs
   a new acceptance. Open the deliverable to inspect its original claims and
   method. A newer conclusion can supersede a claim whose quoted text is
   still current. Use the `review-research-evidence` Skill to reuse a reviewed
   method and inspect competing evidence.

Project research and Work inbox use `review-project.v1` to read the material
catalog, latest claims and deliverable summaries together. Both the review
and an individual Work read check access after the deliverable provider
answers. A provider failure leaves the other results available and reports
how many deliverables could not be checked. A missing document is a reason
to review its deliverable.

**Work inbox** shows open requests and the latest failed, timed-out or lost
root Run of each idle Session. Copying a Session keeps its history without
duplicating issues. Starting new work takes the previous issue out of the
inbox, even when the new question arrives during an inbox refresh. The
project name helps distinguish Sessions with the same title. A request shows
the approval target, first plan step or first question and question count.
Open it to answer in its Session or child transcript.
Open a Run to see its project, timing, model and failure details. An interrupted refresh
keeps earlier entries that could not be checked and offers a retry. Losing
access removes the affected entries. Sessions already read replace their
previous results, including resolved issues.

Each project shows how many conclusions, PDF pages and deliverables need
review and whether background work is paused. If one check fails, the
others still run. Retry the incomplete checks from **Project review**.
Open a project to inspect its items. Pages without text count individually
and share a row for each PDF. Open the row for the first missing page or
choose a specific page. The same page choices are available in the list of
materials and the reader. A short ID distinguishes materials with the same
title across these views. Accepted deliverables that are still current
stay in **Project research**.

## Retrieval and recovery

The corpus admits 32 active documents of up to 131,072 code points each.
Indexing uses chunks up to 1,024 code points and batches up to 32 chunks.
The [library](backend/library.go) publishes a revision and its complete index
together. The catalog records the page numbers still missing text at
publication. A page correction updates that list and keeps the original
extraction gaps. Listing materials reads only the catalog. Reading a passage
loads its exact revision of the text.

Changing the embedding provider, model or endpoint can yield
`embedding_space_changed` even at the same dimension. Reindex the current
revision from its stored content. Source reads remain available.

Every message that starts a Run retrieves up to four chunks from the shared
library and the Session's Project with its last 4,096 code points. The
[context contribution](backend/context.go) places them beside the message as
reference data. An empty selection needs no embedding. After the query
embedding returns, one snapshot determines which documents are visible,
ranks the chunks and supplies the text of the best matches. A document
moved out of the Project during the call cannot enter the reply.

An embedding refusal or invalid index is logged and the Run starts without
passages. A storage failure stops the read. Disable the package to stop
automatic retrieval.

Import and reindex check the revision before embedding, and the index and its
receipt commit together. A stale revision fails before model work, and a failed
or interrupted import changes nothing. `embedding_failed` says that the model
refused or did not answer. The receipt of a finished import answers
without embedding again.

## Development

The [contract publisher](contractgen) owns generated descriptors and bindings.
From the repository root run `make generate` after contract changes and
`go test -count=1 ./plugins/knowledgebase/backend/...` to test the backend.
