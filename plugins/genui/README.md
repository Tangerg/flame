# Generated interfaces

An answer can mix Markdown and A2UI Express. Each top-level `a2ui render`
fence describes one independent surface. A plain `a2ui` fence shows source.

````markdown
Choose how many results to review.

```a2ui render
root = Column([count, send])
$/draft/count = 5
count = Slider("Results", 1, 10, $/draft/count, steps=9)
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
Edit the [instructions](scripts/instructions.md), task examples in
[scripts](scripts), [task directory](scripts/generate-skill.mjs) and
[catalog](contracts/catalog.ts). The core covers adjustable estimates,
shares, progress, playback and text revisions. Keep summaries stable and
put the changing conclusion in the same surface as its inputs. Each task page supplies an example
and the extra signatures needed for that job. Names can recur across tasks.
Their sole definitions live in the renderer catalog.
Run `make generate` to refresh the Skill. Each SDK signature includes the
literal choices from its catalog schema. A star marks literal structure. Examples must pass the strict
processor with only the core and the current page available. The same
admission policy applies at render time.
Use the SDK's positional arguments for leading values and name optional
arguments such as `visible`, `disabled`, `weight` and `selection`. Keep
assumptions in Markdown. Changes to the result or recommendation belong
in bound components alongside the inputs. Ask only for the requested fields.
Initialize data paths with literals. The SDK stores a path inside an
initializer as a plain object. Use named expressions for calculations.
An input or selection needs a writable draft binding.
In an exported author kit, run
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
The same snapshot retains tab selection, expanded panels and table order
outside templates. A position in a dynamic list cannot identify a record
across edits. Template controls keep their choices locally. Dialogs, focus,
hover, unfinished native input and playback stop with their mount.
Switching Sessions or histories creates a new transcript. A new transcript
or a replacement source starts fresh. The Runtime never persists these
local edits. An unclosed or rejected block
keeps its original source and available diagnostics in a closed disclosure.
If the reply stops after a block closes, that block keeps its local controls
and edits. Submission, installed actions and recorded images stay unavailable.
The summary distinguishes syntax, unsupported options, invalid references,
policy violations and display limits. Previews show a generation notice.
Closed blocks with pending external actions explain when submission unlocks.
The SDK streams partial text, labels and descriptions. Local edits wait for
the complete graph because a later statement can still change the draft,
its validation or the scope of a list. Finish a focused block early.
Ordinary previews keep the mounted surface on close. Blocks containing
checks rebind once to resolve forward references against the finished graph.

The [policy](contracts/policy.ts) admits one surface from a single catalog.
The preview is inert and has source and structural limits even when forward
references remain unresolved. Before each parser update, the plugin checks
the 512 KiB source limit and allows up to 1,024 consecutive spaces or tabs
across chunks, including in string literals. Exceeding either limit shows
the unmodified source. On close, the plugin checks the complete
graph, records the initial draft and enables local interactions. Controls
write under `/draft`. Source data lives under `/data`. Local calculations,
plots, diagrams and revisions never read Runtime state.
Recorded images resolve only after completion. External actions connect only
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
- A filterable ChoicePicker keeps its selection while narrowing the list.
  It names the selected options outside the results. Search is local to the
  control and only the selected values enter the draft.
- A number TextField holds a string. A Slider holds a number in a finite
  range with a positive span. Its steps count divisions. NumberField
  edits a bounded whole-number count through the shared Base UI control.
  Clearing a count removes the bound A2UI draft value so dependent estimates
  become unavailable. An out-of-range edit stays local until corrected or
  discarded with Escape. Focus stays in the field after a correction.
  Both states fail any group check naming the field.
  `adjustValue` preserves the field type. For DateTimeInput specify both flags and enable
  at least one. Generated controls cannot request passwords.
- Button content is Text or a labeled Icon. Results, inputs and copy
  actions cannot be nested in the activation target.
- `followup` sends only the specified message and payload as ordinary Agent
  input for the captured Session, Run, Item and block. Recover an uncertain
  submission through its original receipt. The Host observes pending
  Agent input for the lifetime of that transcript block and Runtime.
  A remounted controller uses its fresh capture for explicit recovery.
- For installed actions the model discovers `genui_operations`. An optional
  case-insensitive `query` filters plugin names, contribution IDs and method
  names before pagination. The model selects a listed method by installation,
  contribution, method and target without a search term or offset. A
  successful selection returns an opaque event name. The model receives the
  method declaration and schemas. The backend's own eligibility and budget
  do not describe the person activating a button.
  The [resolver](component/recordedOperations.ts)
  reads the earlier Tool record from this installation in the same Run.
  The record pins the source release, contract digest, operation and target.
  Missing or ambiguous records leave the actions unavailable.
- Invoking a query or confirming a command uses the captured route and current
  Runtime authorization. Commands retain their intent through recovery.
  Confirmation presents scalar arguments as fields, nested inputs as
  exact JSON and the captured plugin identity and target. The original
  input, release and contract digest remain inspectable. Feedback distinguishes
  receipt of query and command results from an accepted conversation input.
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
The SDK's currency, number, date and plural functions use the client locale.
Changing locale rebuilds the catalog with the same saved edits as a remount.
Only the shared Plot and Diagram renderers draw geometry. Generated text
cannot run scripts or supply HTML, CSS, SVG paths or resource URLs.

## Exploring data

The [record functions](contracts/records.ts) accept ordinary arrays.
`search`, `filter`, `sort` and `slice` select or reorder records without
writing them back. Express inlines named expressions in their consumers.
The SDK supplies reactive bindings. Keep metrics, tables, charts and
changing explanations in one block and reference the same expression.
Keep the full time series in chronological order when ranking a subset.
Sorting a table header changes only that table. Inspecting a projection
shows its original array indices and captured operation provenance.
Open the table menu to inspect sources or copy the current sorted, filtered
rows or a visible selection as Markdown. Plot exposes the same menu in its
data panel. Copy uses only displayed columns. A blank cell shows a missing
value, even in the selection button. A selection key appears in the table
only in a declared column. Hidden fields, internal source indices and tool
metadata stay out of the clipboard. Metric and Facts
offer a direct copy of their current readings. These explicit copies do
not change the original message or its source copy.

A selection pairs a unique record field with a matching key under
`/draft`. Use nonempty strings for IDs. A safe integer field can share
the numeric selection of a Slider with matching bounds and step.
Filtering preserves the key. Text selections can be cleared. A numeric
selection changes only when another value is chosen. Lists and diagrams
retain their own string IDs.
`lookup` resolves the selected record against the supplied rows. `get`
reads row-relative fields and Facts displays labeled values. A missing
field returns null. Both branches of `select` are evaluated, so either
can be null. Only the chosen branch supplies the result. Guard
record-dependent actions with `?required` on the lookup and use its
result for the payload. The SDK resolves the lookup again at activation.
An unavailable record aborts that action before dispatch.

Comparisons, thresholds and numeric
sorting use Frame exact numbers. Chart geometry uses finite estimates.
Metric, Facts and chart readings localize numbers and mark shortened
fractions with ≈. Metric shows a signed change from an optional labeled
baseline. Missing readings omit the unit. The data table
retains the original values and decimal strings keep their spelling.
Arithmetic rejects inputs that cannot be projected safely. Missing inputs,
division by zero and reductions without observations yield no estimate.
Counting an empty list yields zero.

Use `Meter(label, value, max)` for a share or capacity, and
`ProgressIndicator(label, value, max=total)` for work completed. Both
accept a bound total. Only an omitted progress maximum means 100. A zero
amount against a positive total is 0%. A zero total, an unavailable reading
and an out-of-range amount have distinct notices. No missing reading
requests an indeterminate progress bar.

[Derived records](contracts/projections.ts) stay outside the data model.

- `derive(items,name,op,a,b)` adds a fresh top-level numeric field to each row.
  A literal `{field:"rate"}` reads a relative field. A scalar or a live
  binding applies to every row. Operations share the scalar arithmetic
  implementation, including `power`. Unavailable estimates remain null.
- `groupBy(items,by,op,field?,weightField?)` emits one `{key,value}` per
  nonempty text key in first-seen order. It uses the same reductions as
  `aggregate`. Missing keys and field collisions leave the view unavailable.
  Source inspection follows all original indices through groups, derivations,
  filters and sorting. This metadata never becomes part of an action payload.
- `sequence(start,end,step?)` samples safe integers in either direction and
  yields records with a numeric `value`. The default step is 1. The range
  includes the end if reached exactly. Sampling is bounded before allocation.
  All projections that create new records must fit the surface content budget.
- `sqrt` and `power` follow estimate semantics. `addDays` and `daysBetween`
  operate on ISO calendar dates, independent of local clock changes. A Metric
  may include a labeled baseline. The change uses the same unit and makes
  no assumption about which direction is preferable.

## Visual explanations

- [Visualization](scripts/plot.md) describes Plot and Sparkline.
  Series share a unit, rows, an axis and an optional key. Numeric and time
  axes sort by position in the plot only. Calendar dates are UTC. Instants
  require a time zone. The table preserves the original values and exposes
  the same choice as the plot. Previewing a value by keyboard or pointer
  leaves the selected point marked until the user commits a new choice.
  Missing and all-zero measurements have distinct presentations.
- [Diagram](scripts/explain.md) binds logical coordinates, emphasis and labels
  with the SDK. A selectable shape needs a unique key and a description.
  Keys update a draft selection. A Slider may render a Diagram child and
  move its handle with the same bound value and limits.
- [Comparison](scripts/review.md) covers Diff and Image. Diff calculates
  changes locally. Selecting a version or copying it never edits a file.
- Image resolves the requested one-based image from the latest preceding
  user input with images (`input:1`), assistant output with images
  (`output:1`), or successful named tool (`tool:capture:1`). Only applied
  input and settled items in the originating Session, history and Run are
  eligible. For tools the recorded portable content must include inline
  media bytes. The component reads recorded evidence through the captured
  client, including deferred bodies. Replaying an answer may reread evidence
  but never calls a tool. Accepted raster types are PNG, JPEG and WebP.
  Both the encoded image bytes and decoded RGBA size are limited to 64 MiB.
  Invalid or unavailable images leave the description in the answer.

## Controlled demonstrations

A Slider with explicit divisions can opt into `playback="steps"` (slow)
or `playback="motion"` (discrete motion). Playback advances the same
draft value used by exact entry and chart selection. There is no autoplay
or persistent clock. A gesture in that surface, hidden control, background document,
or unmount interrupts playback. Reduced motion uses slow steps. A timer
cannot activate an event or an installed operation.

A Slider can display a Diagram child with or without direct dragging.
To drag between fixed endpoints use `handle={axis:"x",start:20,end:300,y:40}`
or `handle={axis:"y",start:140,end:10,x:50}`. Start and end correspond to
the slider minimum and maximum, including signed ranges and reversed axes.
For offsets and radii use an origin x,y and optional positive scale.
The radius is nonnegative. All endpoints must be distinct and inside the
diagram. Include only the Slider in the layout. The [slider range](contracts/slider.ts)
maps every discrete stop from its index, including both endpoints. The
slider, exact input, drag and playback write the same draft field. Numeric and time plots with a
selection support horizontal scrubbing. Sampling skips missing observations.

Angles use degrees clockwise on the drawing. The scalar and derived
operators share abs, sqrt, sinDeg and cosDeg (one operand), min, max,
mod with positive divisor and atan2Deg(y,x) (two operands). The origin
has no direction. Scalar lerp(a,b,t) interpolates for t in [0,1].
A trace projects ordered rows onto a polyline. It requires two or more
valid points within the figure budget. Use Plot for measurements with
gaps. Keep a computed collection in a named expression. A table, plot
or trace cannot consume a non-array fixed data source.

## From plugin results to another turn

Wrap a dependent child in `OperationResult(actionId, child)` to display it
only after a successful observation of a matching action in the same block.
Read the observed fields from the operation's data path. A refresh removes
the previous result while the request is pending. The child can filter,
select and look up the current record. The [actions example](scripts/actions.md)
shows a Reviews handoff. When a block has installed methods, its follow-up
shows the exact outgoing message and payload for approval. Cancel sends
nothing. A confirmed submission uses the captured conversation input
and its original recovery receipt. Continue with the submitted values
in a new answer. Drafts, timers and invocation targets do not cross turns.

In the conversation, a submitted form shows the action and up to four fields.
**View original** reveals the exact text sent to the Agent, including the
source identifiers. Editing, copying and search use that full text.

## Migration and verification

Publish the 12.0.0 renderer and generated Skill together with catalog v9.
Deploy the preset and Host together with the matching `@flame/ui` figure
props and `@flame/component-sdk` interaction observers. Migrate authored
buttons to passive labels and keep copies outside button actions. Use `Meter`
for bounded measurements. Pass an explicit positive total for progress
outside the default 0–100 range. Slider bounds must span a positive interval.
Historical Markdown stays unchanged. Replay uses the installed catalog.
Rejected blocks remain available to read or copy. No old catalogs or
task aliases are installed.

The [Runtime integration test](../../runtime/internal/bootstrap/plugin_renderers_test.go)
covers Skill discovery, operation binding and replay after restart. Inspect
the `genui-report` conversation and `/lab/a2ui.html` in the
[UI lab](../../apps/web/lab/README.md). Start with `choices`, `budget`, `signed`, `inspection`, `shares`, `allocation`,
`routes`, `plans` and the invalid-input scenarios. Check focus, native selection and IME in
the actual Host under production CSP. See the
[model evaluation guide](../../tooling/genui/README.md) for opt-in comparisons.
