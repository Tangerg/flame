# Generated interfaces

An answer can mix Markdown and A2UI Express. Each top-level `a2ui render`
fence describes one independent surface. A plain `a2ui` fence shows source.

````markdown
Choose how many results to review.

```a2ui render
root = Column([count, send])
$/draft/count = 5
count = Slider("Results", 1, 10, $/draft/count, 9)
send = Button(label, "primary", Event("followup", {message: "Review these results", payload: {count: $/draft/count}}))
label = Text("Review results")
```

You can also reply with a number.
````

## Authoring

The plugin ships [flame-genui](package/skills/flame-genui/SKILL.md).
The selected Skills provider contributes its description to the Run's
directory. The model loads instructions with `load_skill` and optional
[examples](package/skills/flame-genui/references) with `read_skill_resource`.
Edit the [instructions](scripts/instructions.md), the forms, data, layout
and calculation examples in [scripts](scripts), and the [catalog](contracts/catalog.ts).
The main Skill carries the common signatures. Each task page adds its own
signatures with the SDK's Express prompt generator. The action guide is
maintained directly in [references](package/skills/flame-genui/references/actions.md).
Run `make generate` to refresh the Skill from the same component and function
schemas used by the renderer. In an exported author kit, run
`node scripts/generate-skill.mjs` after changing the catalog.

## Rendering and interaction

The Runtime streams and stores the original text. Web and Desktop dispatch
the fence to [GenUIBlock](component/component.tsx). The [Express stream](component/expressSurface.ts)
feeds appended text into the SDK parser and shares the processor with React.
Replacing a prefix starts a new surface. An unchanged block keeps its local
draft while scrolling. Reopening the application reconstructs the initial
view from the answer. Incomplete or invalid blocks expose their source.

The [policy](component/policy.ts) admits a single catalog and one root.
Controls write under `/draft`. Data, including exact quantities represented
as strings, lives under `/data`. While a fence is open its preview is inert. Closing it captures the initial
draft and enables local interaction. The same surface stays mounted as the
rest of the message arrives. The action controller connects only after the
answer completes. Rendering and replay never invoke an action.

- `resetDraft` restores the initial draft. `setValue`, `adjustValue` and
  `toggleValue` are renderer-only button actions with SDK user activation.
  Template-relative edits require a list in the draft. All editable paths
  are checked against the component graph, including empty templates.
- Validation uses A2UI checks. `areComponentsValid` observes the checks on
  named fields in the same data scope. Groups cannot recursively validate
  themselves. Hidden fields still participate in explicit group checks.
- `followup` sends only the specified message and payload as ordinary Agent
  input for the captured Session, Run, Item and block. Recover an uncertain
  submission through its original receipt.
- For installed actions the model discovers `genui_operations`, lists methods,
  then selects one by installation, contribution, method and target. A
  successful selection returns an opaque event name. The [resolver](component/recordedOperations.ts)
  reads the earlier Tool record from this installation in the same Run.
  The record pins the source release, contract digest, operation and target.
  Missing or ambiguous records leave the actions unavailable.
- Invoking a query or confirming a command uses the captured route and current
  Runtime authorization. Commands retain their intent through recovery.
  Only operation observations can populate `/data/operations/<id>`.

## Catalog ownership

A2UI owns Express parsing, schemas, binding, templates, function dispatch,
reactivity and validation results. The plugin uses Basic v1 controls and
functions, excluding navigation, with the SDK's built-in `@index`. The
[local functions](contracts/functions.ts) cover arithmetic, selection,
calendar comparison, group checks and draft actions following the
[Foundation catalog](https://github.com/a2ui-project/a2ui/tree/e5b34f59902b75d491eb3a9221aefa97351d8ab4/typescript/catalogs/foundation).
These are Flame catalog entries on the published SDK. A future official
replacement must retain draft isolation and user activation.

The renderer composes `@flame/ui` controls and uses a fixed icon vocabulary.
The Image component accepts inline raster data only. Data views share
row-relative pointers, filtering and selection by a unique string field.
Sorting never reorders source data. Inspecting a view shows original indices
and captured operation provenance. Numeric sorting uses Frame exact numbers.
Chart geometry and calculations use finite floating point estimates.
Only the chart renderer emits geometry. Generated text cannot run script.

## Migration and verification

Version 5 publishes catalog v2. Rebuild the plugin and refresh its Skill
together. New signatures and write constraints apply to newly rendered
blocks. Historical text stays unchanged. Blocks rejected by the current
catalog show source. No previous catalog, action aliases or storage
migration are included.

The [Runtime integration test](../../runtime/internal/bootstrap/plugin_renderers_test.go)
covers Skill discovery, operation binding and replay after restart. Inspect
the `genui-report` conversation and `/lab/a2ui.html` in the
[UI lab](../../apps/web/lab/README.md). The latter accepts `scenario=stream`,
`local`, `forms`, `validation`, `data`, `sources`, `interrupted`, `invalid`,
`invalid-action` or `invalid-template`. Check native
selection, IME and focus in the actual Host under production CSP.
