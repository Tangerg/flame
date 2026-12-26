# Saved usage reports

`flame.usagereports` saves immutable accounting snapshots. Use its workspace
or terminal view to capture a daily or weekly report, inspect a saved report
or confirm deletion. Both views use the same report IDs. The package exposes
no model Tool.

## Interpret a report

The period is a rolling one or seven days over the recorded model calls. The archive fixes the UTC bounds before asking Runtime for its observation time, the usage of each day and the totals in one `usage.report` response. Later writes do not revise a saved report.
Use the original ID and UTC bounds to distinguish similar captures.

The archive preserves exact numbers, unavailable prices and missing
observations. An unobserved total differs from zero. A failed read keeps the
last accepted report visible and reports the error.

## Save, recover and delete

- A capture reads the usage first and then saves the report together with its
  receipt in `PLUGIN_DATA/reports.db`. One that failed, was canceled or was
  interrupted saved nothing.
- Repeating a command returns its original answer. A new observation requires
  a new command. A [full archive](contracts/limits.ts) refuses new captures
  until a report is deleted.
- Deletion removes the saved report. Repeating its capture does not bring it
  back.
- A release with another report format refuses the archive at start, and
  `plugins.log` names the file. Keep it with its release and start with a new
  one, as the [data policy](../../DEVELOPMENT.md#pre-release-data-policy) says.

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
