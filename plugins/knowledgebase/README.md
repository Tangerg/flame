# Knowledge base

[Build and enable the package](../README.md#build-a-distribution), configure
Runtime's embedding role and open **Project research**. The library owns
source documents, retained revisions, citations and their vector index in
`PLUGIN_DATA/knowledgebase.db`. Reading a stored source requires no embedding.

## Add source material

- **Text or Markdown** uses UTF-8. A form feed starts a numbered page.
  Import with `expectedRevision: 0` for a new ID. Replacing a document
  requires its current revision and scope. To move a text document, use
  the move operation. Deletion retires that identity.
- **PDF** requires [Deliverables](../deliverables/README.md) in the same
  Project. Enable it before Knowledge base captures its optional dependency.
  Reconnect after changing the selected release. Render the native PDF and
  paste its research reference into **Import a rendered PDF**. Use a complete
  retained extraction. For a document without readable text, supply a
  transcription of page 1. Correct other pages against the original preview.
- **Visibility** includes shared documents and those in the selected Project.
  Omitting the Project selects the shared library. A model can use only its
  Run's captured Project. A PDF stays with the Project that granted access.
  Archiving a Project leaves its documents intact.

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

1. Search for relevant material, then open the source. A positive similarity
   score is only a retrieval signal. Check the exact document revision, page
   and inclusive line range. Single-line selections use one-based Unicode
   code-point columns.
2. For a fixed-width table select the header and ordered row ranges.
   Inspect omitted rows and verify OCR values against the original page.
3. Record the statement, reason and inspected citations. **Copy source link**
   preserves the revision and selection. After a source edit, recheck changed
   passages. A material moved outside the Project withdraws affected text
   and links from that Project.
4. Accept a deliverable against current claim revisions and the exact native
   document revision. Revalidate after a change to either. A new head needs
   a new acceptance. Use the `review-research-evidence` Skill to reuse a
   reviewed method and inspect competing evidence.

**Work inbox** shows pending decisions and execution issues across Sessions.
A partial scan retains earlier results and reports incomplete coverage.
Open the original Session or child transcript to respond.

## Retrieval and recovery

The corpus admits 32 active documents of up to 131,072 code points each.
Indexing uses chunks up to 1,024 code points and batches up to 32 chunks.
The [library](backend/library.go) publishes a revision and its complete index
together. Changing the embedding provider, model or endpoint can yield
`embedding_space_changed` even at the same dimension. Reindex the current
revision from its stored content. Source reads remain available.

Add `knowledgebase-context` to the ordered `flame.model-context.v3` composition
using `bindings.compose` to enable automatic retrieval. Interaction calls
use the last 4,096 code points of the original user message to retrieve four
chunks. Runtime labels the material as untrusted reference data. Utility and
independent calls perform no retrieval.

Import and reindex check the revision before embedding, and the index and its
receipt commit together. A stale revision fails before model work, and a failed
or interrupted import changes nothing. The receipt of a finished one answers
without embedding again. Preserve incompatible development stores separately and
reimport into a fresh one.

## Development

The [contract publisher](contractgen) owns generated descriptors and bindings.
From the repository root run `make generate` after contract changes and
`go test -count=1 ./plugins/knowledgebase/backend/...` to test the backend.
