# Saved usage reports

`flame.usagereports` saves immutable accounting snapshots. Use its workspace
or terminal view to capture a daily or weekly report, inspect a saved report
or confirm deletion. Both views use the same report IDs. The package exposes
no model Tool.

This release stores the Runtime `usage.report` contract in a new archive
format. Start with a fresh plugin directory. Keep older captures with the
matching distribution for inspection.

## Interpret a report

The period is a rolling one or seven days over the recorded model calls. The archive fixes the UTC bounds before asking Runtime for its observation time, the usage of each day and the totals in one `usage.report` response. Later writes do not revise a saved report.
Use the original ID and UTC bounds to distinguish similar captures.

The archive preserves exact numbers, unavailable prices and missing
observations. An unobserved total differs from zero. A failed read keeps the
last accepted report visible and reports the error.

## Save, recover and delete

- A capture reserves its original command before requesting accounting.
  The backend commits the immutable report and receipt together in
  `PLUGIN_DATA/reports.db`. A failed query settles as `accounting_unavailable`.
  Cancellation before publication and captures still pending on exclusive
  reopen settle as `interrupted`.
- Reconcile an uncertain command before starting another. A new observation
  requires a new command. The [archive limits](contracts/limits.ts) apply
  to report count and canonical accounting bytes. A full archive refuses
  new captures until a report is removed.
- Deletion removes the saved payload and records its exact ID. Replaying
  the original capture cannot recreate it. A previous deletion cannot
  remove a later capture. Keep the original deployment for historical
  receipts under the [development data policy](../../DEVELOPMENT.md#pre-release-data-policy).

## Build

Edit [the report template](contracts/report.template.json) and run `make generate`
to update consumers. The backend uses `@flame/backend-sdk`, `node:sqlite`
and the distribution's Node companion.

From the repository root, choose fresh absolute output directories.

```sh
node tooling/plugins/build-packages.mjs --plugin usagereports --output /absolute/new/packages
node tooling/plugins/build-author-kit.mjs --plugin usagereports --output /absolute/new/author --offline
```

The author export uses committed source, packed public SDKs and prebuilt
tools. In the exported directory run `npm run generate`, `npm run typecheck`
and `npm run package -- --output /absolute/new/release --archives /absolute/new/archives`.
Install the complete release and select its digest.
