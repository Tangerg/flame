# Feature operations

Generated from the feature's Go-owned method contracts.

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.knowledgebase/accept-claim.v1` | command | installation | Accept an exact research statement and reason with validated citations in one Project. |
| `flame.knowledgebase/accept-work.v1` | command | installation | Accept a reusable method version, current claim revisions, and exact native Project deliverable bytes. |
| `flame.knowledgebase/compare-quotes.v2` | query | installation | Compare supplier offers in a Project from exact price and terms evidence and the confirmed normalization inputs. Stale or unavailable evidence withdraws the affected calculation and the group summary. |
| `flame.knowledgebase/correct-pdf-page.v1` | command | installation | Correct one inspected page at its current material revision and retain the exact native PDF and render reference. |
| `flame.knowledgebase/delete.v1` | command | installation | Delete a document and its index at the inspected revision. |
| `flame.knowledgebase/import-pdf.v1` | command | installation | Index a Project PDF from an exact Deliverables render. Supply firstPageText to transcribe page 1 when the render has no readable text. |
| `flame.knowledgebase/import.v1` | command | installation | Import or replace a user document and its embedding index at the inspected revision; use zero for a new document. A document with a project is visible only within that Project. |
| `flame.knowledgebase/list-claims.v1` | query | installation | List a Project's latest research decisions and current evidence status. |
| `flame.knowledgebase/list-work.v1` | query | installation | List saved Work identities and immutable method versions in one Project. |
| `flame.knowledgebase/list.v1` | query | installation | List the indexed user documents visible to the caller with their revisions and PDF pages still missing text. |
| `flame.knowledgebase/move.v1` | command | installation | Move an inspected material to another Project without re-embedding its content. This withdraws access from the original Project. |
| `flame.knowledgebase/read-claim.v1` | query | installation | Read a retained research decision with exact source citations, checking current Project access and changes to each cited selection. |
| `flame.knowledgebase/read-table.v1` | query | installation | Read a table across selected line ranges of an exact material revision. Choose the header line and inspect cited cells and unaligned rows. |
| `flame.knowledgebase/read-work.v1` | query | installation | Read the Work's original method, claim revisions and native evidence. Its status reflects current Project access and whether evidence or the deliverable needs recheck. |
| `flame.knowledgebase/read.v2` | query | installation | Inspect an original at the current or retained revision. Omit page and range for the overview and extraction gaps. Specify a page or a range of numbered lines within one page for text. A range can select inclusive Unicode code-point columns on one line. |
| `flame.knowledgebase/reindex.v1` | command | installation | Rebuild an existing document's embedding index from its stored original text at the inspected revision through the configured embedding role. |
| `flame.knowledgebase/search.v2` | query | installation | Retrieve cited chunks with their starting page, line and Unicode code-point column from indexed documents visible to the caller. |

Capability `flame.knowledgebase.v1` exposes the declared methods. The published contract digest is `6cabfee5709ac591f72ad344a18835d5c588dfc30a5381b466438f226bc6187d`.

`capability.generated.json` preserves the published descriptor. `schema.json` and the method references are presentation projections.
