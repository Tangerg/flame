---
name: review-supplier-quotes
description: Compare supplier prices on a common basis and review the exact source cells in a Project.
---

Use the Project of the current Session. Read the retained pages with
`knowledgebase_read_document` and inspect the fixed-layout cells with
`knowledgebase_read_table`. In Project research, ask the user to verify any OCR
price or unclear term against its original document. Keep the material ID,
revision, page, line and inclusive columns for each selected price. Confirm the
common currency and unit, each offer's conversion rate and quantity in that
unit, and the applicable tax rate and inclusion. Capture a separate
`termsSource` citation from the same material revision for the quoted terms that
inform those choices. Use confirmed terms and decimal strings.

Use `genui_catalog` to discover the installed `knowledgebase-operations`
contribution and its exact `flame.knowledgebase/compare-quotes.v2` query. In
`genui_present`, declare the captured query with id `compare`. Give the user a
button whose `compare` event context contains the original Project, the
selected Analysis installation, the common basis and the offers with their
exact citations and terms. Let the button run the query on request.

Bind the table and comparison chart to `/data/operations/compare/data/rows`.
Use the row fields `label`, `state`, `calculation/state`, `calculation/unitPrice`,
`evidence/excerpt`, `evidence/documentId`, `evidence/revision`,
`evidence/page`, `evidence/firstLine`, `evidence/firstColumn` and
`evidence/lastColumn`. Label the standardized unit price with the confirmed
basis and show the returned rule from `/data/operations/compare/data/rule`.
Keep the comparison and original price bound to the query output. A row in
`recheck` retains the inspected price and `termsEvidence` excerpts and needs
new evidence before it can be compared. Open the excerpt whose `needsRecheck`
is true. The group summary requires current evidence for the full selection.
An `unavailable` row has no accessible evidence. Leave missing values empty.

For more source context, offer a separate button for the original page using
the captured `flame.knowledgebase/read.v2` query with the Project, material
ID, revision and page. Bind an Evidence excerpt to the read's returned
`text`. Keep the inspected price and its line and columns in the comparison.

Use Project research to open the original selection, accept conclusions or
recheck affected decisions. Use the Deliverables workflow to update the
reviewed report. Do not accept an inferred price or rerun a query to reconstruct
a historical outcome.
