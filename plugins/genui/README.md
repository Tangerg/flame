# GenUI

GenUI displays recorded A2UI 1.0 messages inline using Flame's trusted
[catalog](contracts/catalog.ts). The A2UI processor validates the graph and
owns bindings. The [document schema](contracts/document.ts) limits messages,
operations, depth and bytes. Presentations cannot supply executable code,
HTML, arbitrary imports or renderer RPC.

## Present a surface

1. Call `genui_catalog` with the default `kind: "catalog"` for the exact
   protocol schema, available components and functions.
2. Call `genui_present` with a title and messages. Each initial `createSurface`
   names `https://flame.app/a2ui/catalog/v1` and sets `sendDataModel: false`.
   Omit `operations` for a view without plugin actions.
3. Bind editable controls under `/draft`. Recorded `updateDataModel` messages
   can update named presentation fields under `/data/`. The Runtime observer
   owns the read-only `/data/operations/<id>` subtree. Use strings for
   identifiers and exact quantities.

A draft stays with its original Run and Item across row remounts. Rendering
history, reopening a dialog or inspecting a value never submits an operation.
`resetDraft` restores the initial draft. `followup` takes `{message, payload}`
and submits to the original Tool interaction.

## Attach an action

Use `genui_catalog` with `kind: "operations"` to find an installation,
contribution and method. Inspect the exact method's input and output schemas.
Capture that contract, installation digest and target in the presentation.
An event names the operation and supplies explicit A2UI context.

The user reviews the target, method and submitted data before a command
runs. Runtime permissions still apply. An active or recoverable command
blocks another submission across views. Recovery reads the original receipt
through the SDK journal. A later installation cannot take over the action.

## Show verifiable data

Bind tables and charts to returned rows under `/data/operations/<id>/data`.
Use row-relative paths for nested values. Mark identity columns `rowHeader`
and numeric columns `quantity`. Name units in labels. Keep missing values
absent from charts. **Inspect value sources** shows the collection path,
original zero-based indices, fields and any captured operation identity.

Use `Evidence` for a title, location, revision and excerpt. To check a
source on demand, add a child Button that invokes a declared query with the
source identifiers. Displaying the citation alone performs no lookup.

## Verify

[Runtime's installed renderer tests](../../runtime/internal/bootstrap/plugin_renderers_test.go)
exercise catalog discovery, recorded Tool identity and restart. Inspect
`/lab/a2ui.html?scenario=data` and `/lab/a2ui.html?scenario=sources` in the
[UI lab](../../apps/web/lab/README.md) for draft editing, tables and evidence.
Check native selection, IME and focus under the actual Host and production CSP.
