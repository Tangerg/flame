# `flame.knowledgebase.v1`

Contract digest: `fd5956502f3dc3c98e4fcf34fa17183ba0176954ee33e33c42f671423ef930ec`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.knowledgebase/accept-claim.v1` | command | installation | Accept an exact research statement and reason with validated citations in one Project. |
| `flame.knowledgebase/accept-work.v1` | command | installation | Accept a reusable method version, current claim revisions, and exact native Project deliverable bytes. |
| `flame.knowledgebase/correct-pdf-page.v1` | command | installation | Correct one inspected page at its current material revision and retain the exact native PDF and render reference. |
| `flame.knowledgebase/delete.v1` | command | installation | Delete a document and its index at the inspected revision. |
| `flame.knowledgebase/import-pdf.v1` | command | installation | Index a Project PDF from a specific retained render. Supply firstPageText to transcribe page 1 when the render has no readable text. |
| `flame.knowledgebase/import.v1` | command | installation | Import or replace a user document and its embedding index at the inspected revision; use zero for a new document. A document with a project is visible only within that Project. |
| `flame.knowledgebase/list.v1` | query | installation | List the indexed user documents visible to the caller with their revisions and PDF pages still missing text. |
| `flame.knowledgebase/move.v1` | command | installation | Move an inspected material to another Project without re-embedding its content. This withdraws access from the original Project. |
| `flame.knowledgebase/read-claim.v1` | query | installation | Read a retained research decision with exact source citations, checking current Project access and changes to each cited selection. |
| `flame.knowledgebase/read-table.v1` | query | installation | Read a table across selected line ranges of an exact material revision. Choose the header line and inspect cited cells and unaligned rows. |
| `flame.knowledgebase/read-work.v1` | query | installation | Read the Work's original method, claim revisions and native evidence. Its status reflects current Project access and whether evidence or the deliverable needs recheck. |
| `flame.knowledgebase/read.v2` | query | installation | Inspect an original at the current or retained revision. Omit page and range for the overview and extraction gaps. Specify a page or a range of numbered lines within one page for text. A range can select inclusive Unicode code-point columns on one line. |
| `flame.knowledgebase/reindex.v1` | command | installation | Rebuild an existing document's embedding index from its stored original text at the inspected revision through the configured embedding role. |
| `flame.knowledgebase/review-project.v1` | query | installation | Review visible materials, latest conclusions and Work in a Project. Changes identify why a Work needs review. Read a Work to obtain its exact citations and procedure. |
| `flame.knowledgebase/search.v2` | query | installation | Retrieve cited chunks with their starting page, line and Unicode code-point column from indexed documents visible to the caller. |
