# Generated interfaces

An answer can mix Markdown and A2UI Express. Each top-level `a2ui render`
fence describes one independent surface. A plain `a2ui` fence shows source.

````markdown
Choose how many results to review.

```a2ui render
root = Column([count, send])
$/draft/count = 5
count = Slider("Results", 1, 10, $/draft/count, 9)
send = Button(label, "primary", Event("followup", {message: "Review these results", payload: {count: $/draft/count}}), ?areComponentsValid(["count"], "Check the result count."))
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
schemas used by the renderer. The generator assigns each entry to one
page, parses the examples with the SDK and applies the renderer's admission
policy before writing the files. In an exported author kit, run
`node scripts/generate-skill.mjs` after changing the catalog.

## Rendering and interaction

The Runtime streams and stores the original text. Web and Desktop dispatch
the fence to [GenUIBlock](component/component.tsx). The [Express stream](component/expressSurface.ts)
feeds appended text into the SDK parser and shares the processor with React.
Each mount owns one processor. The Host supplies an opaque identity scoped
to the transcript, Session, history, Run, Item, text block and fence.
The message-local ID still identifies actions on the wire.

Unmounting releases the processor, event subscriptions and captured Runtime
access. A weakly keyed snapshot retains edited draft values and completed
operation results for an unchanged block while scrolling or resizing.
Switching Sessions or histories creates a new transcript. A new transcript
or a replacement source starts fresh. The Runtime never persists these
local edits. Incomplete or invalid blocks show their original source.

The [policy](contracts/policy.ts) admits one surface from a single catalog.
The preview is inert and has source and structural limits even when forward
references remain unresolved. Before each parser update, the plugin checks
the 512 KiB source limit and allows up to 1,024 consecutive spaces or tabs
across chunks, including in string literals. Exceeding either limit shows
the unmodified source. On close, the plugin checks the complete
graph, records the initial draft and enables local interactions. Controls
write under `/draft`. Source data lives under `/data`. Display-only and
local blocks never connect to the Runtime. External actions connect only
after the answer completes. Only recorded command references require a
command subscription. Rendering and replay never invoke actions.

- `resetDraft` restores the initial draft. `setValue`, `adjustValue` and
  `toggleValue` are renderer-only button actions with SDK user activation.
  Template-relative edits require a list in the draft. All editable paths
  are checked against the component graph, including empty templates.
- `append`, `remove` and `move` act on a named list immediately below
  `/draft`. Each record has a unique nonempty string `id`. Append assigns
  the ID on activation. Bind edits to fields relative to a template row.
  Only structural actions can change list membership and order. Moving
  or removing an item waits for unfinished native input in that list.
  A record taking over a template position gets fresh editor state.
- [Group checks](contracts/validation.ts) use A2UI's resolved field validity
  and the browser's unfinished edits. Each group names only the inputs it
  needs in the same data scope. A hidden field's declared checks still apply.
  Groups cannot recursively validate themselves. Reset clears unfinished edits.
- A number TextField holds a string. A Slider holds a number. NumberField
  edits a bounded whole-number count through the shared Base UI control.
  `adjustValue` preserves the field type. For DateTimeInput specify both flags and enable
  at least one. Generated controls cannot request passwords.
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
The Image component accepts inline raster data only.
Only the chart renderer emits geometry. Generated text cannot run script.

## Exploring data

The [record functions](contracts/records.ts) accept ordinary arrays.
`search`, `filter`, `sort` and `slice` select or reorder records without
writing them back. Express inlines named expressions in their consumers.
The SDK supplies reactive bindings. Keep metrics, tables, charts and
changing explanations in one block and reference the same expression.
Keep the full time series in chronological order when ranking a subset.
Sorting a table header changes only that table. Inspecting a projection
shows its original array indices and captured operation provenance.

An optional selection pairs a unique string field with a key bound under
`/draft`. Filtering preserves the key and offers a way to clear it.
`lookup` resolves the selected record against the supplied rows. `get`
reads row-relative fields and Facts displays labeled values. Guard
record-dependent actions with `?required` on the lookup and use its
result for the payload. The SDK resolves the lookup again at activation.
An unavailable record aborts that action before dispatch.

Comparisons, thresholds and numeric
sorting use Frame exact numbers. Chart geometry uses finite estimates.
Arithmetic rejects inputs that cannot be projected safely. Missing inputs,
division by zero and reductions without observations yield no estimate.
Counting an empty list yields zero.

## Migration and verification

Version 7 publishes catalog v4. A selection object replaces separate key
and selected arguments. Move text filters into `search` on the rows.
Rebuild the Host with the shared NumberField, plugin and Skill together.
New signatures and write constraints apply to rendered blocks. Historical text stays
unchanged. Blocks rejected by the current catalog show source. No previous
catalog, action aliases or storage migration are included.

The [Runtime integration test](../../runtime/internal/bootstrap/plugin_renderers_test.go)
covers Skill discovery, operation binding and replay after restart. Inspect
the `genui-report` conversation and `/lab/a2ui.html` in the
[UI lab](../../apps/web/lab/README.md). The latter accepts `scenario=stream`,
`local`, `forms`, `validation`, `numbers`, `scopes`, `data`, `sources`,
`tasks`, `budget`, `invalid-list`, `invalid-keys`, `interrupted`,
`invalid`, `invalid-action`, `invalid-template`, `invalid-date`
or `invalid-secret`. Check native
selection, IME and focus in the actual Host under production CSP.
