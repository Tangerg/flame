# Sales analysis

Sales Analysis owns exact inputs and completed calculations in its private
`PLUGIN_DATA/analysis.db`. Runtime owns command admission, recovery, Project
identity and installation. Deliverables owns the editable Office bytes and
their revisions.

Dataset and result operations take a Runtime Project ID. An invalid ID returns
`invalid_project`. Looking up an exact revision or result in another Project
returns `not_found`.

Enable the package and open **Sales analysis** from a Project. Import a UTF-8 CSV
of up to 64 KiB and 2,000 records with the following header and columns.

```csv
date,revenue_usd,refund_usd,cost_usd
2026-01-05,100.10,0.00,40.01
2026-02-05,210.00,10.00,120.24
```

Dates are calendar dates in `YYYY-MM-DD`. Amounts are nonnegative USD decimals
with up to two decimal places, without a currency symbol or separators. An
invalid or missing field excludes the record and reports its original line.
A malformed CSV or wrong header refuses import. No valid rows means no result.
The original CSV and SHA-256 remain available on the exact input revision.

**Calculate** executes the retained SQL definition in a private in-memory SQLite
database. CSV values and the selected cost factor are bound parameters. The
definition records the actual SQLite version and SQL digest. A factor of 10,000
basis points uses recorded cost. Scenario costs are rounded half up to the
nearest cent per record before aggregation. Scenario margin is revenue minus
refunds and scenario cost. The calculation reconciles the retained monthly
aggregates with input record counts and raw amount totals before settlement.

Import a new revision of the same dataset to add a month or correct source
data. Recalculating or importing retains earlier CSVs and calculations.
An exact result is current only on its dataset's current revision and until
another calculation is completed for that revision. A parameter draft belongs
to the view and is applied by an explicit command. Reopening a retained result
performs a read. The `read_sales_result` Agent tool reads an exact result
within its captured Project.

The **Delivery reference** names the installed Analysis package, Project
and exact result. Paste it in Deliverables under **Publish sales analysis**.
The native workbook contains editable monthly rows and an editable chart.
The Word report summarizes the same result. Deliverables verifies the source
under its captured Analysis dependency and records its reference and
calculation evidence in each native revision. It can update the same publication
at the inspected head. Word and Excel updates preserve unrelated manual edits.

The installed `sales-analysis` contribution publishes the
`flame.analysis.v1` collection. Its generated API reference and typed
descriptors are in `package/io.github.tangerg.flame/contracts`. Build and install
it with the ordinary first-party package builder.

## Supplier quote normalization

The optional `quote-comparison` contribution normalizes decimal quote prices
to one selected currency and common unit. Each offer supplies the observed
price, currency, exchange rate to the comparison currency, covered quantity in
the common unit, and tax terms. Arithmetic is exact until each unit price is
rounded half up to two decimal places. The spread is computed from the rounded
prices in the result. Invalid prices or terms are reported per offer.
Knowledgebase supplies the cited prices from their original material revisions.
