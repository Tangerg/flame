# Generated interfaces

An answer can mix Markdown and A2UI Express. Each top-level `a2ui render`
fence describes one independent surface. A plain `a2ui` fence shows source.
Keep fixed explanations in Markdown. An interactive answer lives in the
assistant message. It needs no presentation tool. Discover installed
operations only when the user wants to act on an actual service.

````markdown
Choose how many results to review.

```a2ui render
root = Column([count, send])
$/draft/count = 5
count = Slider("Results", 1, 10, $/draft/count, steps=9)
send = Button(Text("Review results"), variant="primary", action=Event("followup", {count: $/draft/count}, userMessage="Review these results"), ?areComponentsValid(["count"], "Check the result count."))
```

You can also reply with a number.
````

## Authoring

The plugin ships [flame-genui](package/skills/flame-genui/SKILL.md).
The selected Skills provider contributes its description to the Run's
directory. The model loads instructions with `load_skill` and optional
[examples](package/skills/flame-genui/references) with `read_skill_resource`.
[DESIGN.md](scripts/DESIGN.md) owns the advice for choosing and composing
views. Its opening travels with the core Skill. Each `##` section names
one task and travels with just that reference. The generator rejects
missing, extra or repeated sections. This is an authoring source. The
Host owns theme, density, type and motion. The model gets semantic
options and needs no extra resource call for styling.

Edit the [instructions](scripts/instructions.md), task examples in
[scripts](scripts), [task directory](scripts/generate-skill.mjs) and
[catalog](contracts/catalog.ts). The core covers adjustable estimates,
shares, progress, playback and text revisions. Row wraps, Grid collapses
and Column stacks. Use a semantic `gap` to group items. Use one Metric
for a headline and Facts for related readings with one copy. Entries
may carry individual units. Choose `layout="rows"` for aligned names or
the default responsive columns. Use Sentence for a copyable result with
embedded calculations. For a template containing only literal text and
paths, use the SDK's `formatString`. Use ordinary Express calls for math.

Keep summaries stable. Put the changing conclusion in the same surface
as its inputs. A task page includes the supporting views, examples and signatures
for that interaction. For a sampled curve, the plot page covers both
the initial reading and the sortable sample table. The core covers search,
simple charts, summaries, required inputs and a reviewed chat reply.
Use explore for grouping, ranking, standalone tables or selected records.
Keep local calculations in the same view. A chat follow-up needs no
operation discovery. Names can recur across tasks.
Their sole definitions live in the renderer catalog.
Run `make generate` to refresh the Skill. The SDK's Express rules supply
argument, identifier and escape conventions. Its pruning transforms scope
each reference. The build reads ordered component properties from the
SDK's experimental catalog inspector. The catalog document supplies function
arguments and the fields of each Diagram shape, including which are required.
Check these against the official signatures on upgrades.
A star marks literal structure. Examples must pass the strict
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
the fence to [GenUIBlock](component/component.tsx). [ExpressBlock](contracts/express.ts)
feeds appended text to the SDK's Express stream with `wrapped: false`.
The host owns the Markdown boundary. The SDK emits v1.0 messages. Each
block creates its own surface and updates its components and data.
The installed source reuses the read-only React catalog for each display
locale. It never shares a processor, action controller or mutable data
between blocks. Model instructions cannot grant permission for any
message or action.
The SDK's RendererState owns
the declared components and defaults. [ExpressSurface](component/expressSurface.ts)
projects changes to one mounted React processor. Only this live DataModel
holds the reader's current values. The Host supplies an opaque identity scoped
to the transcript, Session, history, Run, Item, text block and fence.
The message-local ID still identifies actions on the wire.

Unmounting releases the processor, event subscriptions and captured Runtime
access. A weakly keyed snapshot retains edited draft values and completed
operation results for an unchanged block while scrolling or resizing.
For a growing block, restore only fields actually edited in the same
source prefix. Check the component ID, type, draft path and value shape.
For a keyed row, the field belongs to the list and record ID. Resolve
its new position from the incoming IDs before projecting it. Losing or
duplicating an edited record is a binding failure. Never copy edits
onto the next occupant of a position.
A cleared field stays absent. Replacing the draft without an edited field
keeps its control mounted. New defaults apply to untouched values, including
siblings in a replacement object. Reset uses the final defaults.
The same snapshot retains tab selection, expanded panels and table order
outside templates. During streaming, keep the first available tab selected
so a late panel earlier in the list cannot interrupt an edit. A position in
a dynamic list cannot identify a record across edits. Template controls
keep their choices locally. Dialogs, focus, hover, unfinished native input
and playback stop with their mount.
Switching Sessions or histories creates a new transcript. A new transcript
or a replacement source starts fresh. The Runtime never persists these
local edits. An unclosed or rejected block
keeps its original source and available diagnostics in a closed disclosure.
After an interruption, invalid binding, syntax or catalog failure,
the last strictly admitted prefix in this transcript remains visible as
an incomplete read-only preview. It has disabled inputs, no playback
authority, recorded image access or external actions. Reconstruct it
once from the original prefix, excluding any provisional text. A policy
or capacity rejection, or a block with no such prefix, has no preview.
Another disclosure preserves unsent fields with their paths or record
identities. No pending confirmation survives the transition.
If the reply stops after a block closes, that block keeps its local controls
and edits. Submission, installed actions and recorded images stay unavailable.
The summary distinguishes syntax, unsupported options, invalid references,
policy violations and display limits. A placeholder marks pending content.
Closed blocks with pending external actions explain when submission unlocks.
The SDK streams partial text, labels and descriptions. Writes stop on
a failed preview. Only report a partial error when the fence closes or
the answer stops, except for capacity errors, which appear immediately.

The SDK can combine complete statements and synthesized string endings
in a single response part. A strict SDK parse of the original statement
prefix determines when to reconsider local interaction. Provisional
updates never initialize an editable field or authorize a write.
Declare the root, the initial field, its control and a short live result
before longer data and drawings. For totals, declare all required operands
before the amount. Give each Flow step a short explanation and add longer
tips as conditional text. Put mutation buttons after the live results.
Keep related results in the same fence.

A reachable control can edit an initialized draft field once its local
dependencies pass the [policy](contracts/policy.ts).
[Binding admission](contracts/bindings.ts) tracks readiness by component
and A2UI data scope. An initialized direct field in a top-level draft
template can be edited early when every record has a unique, nonempty
string ID. Each row waits for its own field, label and checks. A missing
sibling or an optional Flow detail can arrive later. Check declared field defaults against the catalog's
literal value types before enabling the control. Range input works
before its diagram. Direct dragging
and associated playback wait for that drawing. Mount checks after their
references resolve. Neither late checks nor closure replace the surface.
Position-only, nested and indirect template edits, template actions,
reset and structural list mutations wait for closure. Only direct
relative fields may write to a keyed row before then.

The renderer uses the catalog's pending presentation for an unresolved
field, reading, table or figure. An editable template row with undeclared
siblings reserves room for a labeled field so a late input does not move
the controls in every following row. Known diagram dimensions reserve the
same aspect ratio as the drawing. A bad resolved reading is local to
its component. The next changed value can restore it. Graph violations
still reject the block. The data model and theme own values and motion.

The [policy](contracts/policy.ts) admits one surface from a single catalog.
Define each name once per block. Components and calculations share the
same namespace. Check the SDK's assignments as they arrive and again
against the final source. This keeps a reused name from changing a
calculated value into a component ID on replay. Data paths are separate.

Source and structural limits apply even when forward references remain
unresolved. Before each parser update, the plugin checks
the 512 KiB source limit and allows up to 1,024 consecutive spaces or tabs
across chunks, including in string literals. Exceeding either limit shows
the unmodified source. On close, the plugin checks the complete
graph and captures the declared draft for reset. Controls
write under `/draft`. Source data lives under `/data`. Local calculations,
plots, diagrams and revisions never read Runtime state.
Recorded images resolve only after completion. External actions connect only
after the answer completes. Only recorded command references require a
command subscription. Rendering and replay never invoke actions.

- `resetDraft()` is a renderer-only function. A button can restore the
  closed block's declared defaults and discard unfinished browser edits.
  Reset never sends an event or restores the reader's early edits as defaults.
  `setValue`, `adjustValue` and
  `toggleValue` are renderer-only button actions with SDK user activation.
  Template-relative edits require a list in the draft. All editable paths
  are checked against the component graph, including empty templates.
- `append`, `remove` and `move` act on a named list immediately below
  `/draft`. Each record has a unique nonempty string `id`. Append assigns
  the ID on activation. Bind edits to fields relative to a template row.
  Only structural actions can change list membership and order. Moving
  or removing an item waits for unfinished native input in that list.
  A record taking over a template position gets fresh editor state.
- [Group checks](contracts/form.ts) use A2UI's resolved field validity
  and the browser's unfinished edits. Each group names only the inputs it
  needs in the same data scope. A hidden field's declared checks still apply.
  Groups cannot recursively validate themselves. A blank TextField presents
  the check message as a requirement. Invalid entered text and unfinished
  native input use error feedback. Neither changes SDK validity.
  Search and TextField keep unfinished IME composition in the editor.
  The draft and dependent results use the last committed text until
  composition ends. A partial native date, time or number survives
  ordinary appends and closure. Escape or Reset discards
  the private state of an incomplete editor and preserves focus if it held it.
- Flow displays ordered choices and the selected explanation. A one-based
  step binds to a numeric draft field. A null step leaves the group unselected.
  Click, keyboard selection and optional step playback update the same field.
  The shared control stacks as available space decreases.
- A filterable ChoicePicker keeps its selection while narrowing the list.
  It names the selected options outside the results. Search is local to the
  control and only the selected values enter the draft.
- A number TextField holds a string. A Slider holds a number in a finite
  range with a positive span. Its steps count divisions. NumberField
  uses `useLiveCount` and `QuantityField.Bound` for a bounded whole number.
  Clearing a count removes the bound A2UI draft value so dependent estimates
  become unavailable. An out-of-range edit stays local until corrected or
  discarded with Escape. Focus stays in the field after a correction.
  Both states fail any group check naming the field.
  `adjustValue` preserves the field type. For DateTimeInput specify both
  flags and enable at least one. Local times can include seconds. A
  partially filled date, time or numeric string blocks its group even
  when the browser reports an empty value. Escape clears the incomplete
  input. Declared checks still apply to an empty field. Generated controls
  cannot request passwords.
- Button content is Text or a labeled Icon. Results, inputs and copy
  actions cannot be nested in the activation target.
- `Event("followup",{count:$/draft/count},userMessage="...")` requires a
  nonempty message. A binding or calculation can supply it. List only
  the fields to send in the optional context map. The keys `message` and
  `userMessage` are reserved so that text has a single source. Resolve
  the message and context at activation, check the size and show both
  for approval. Confirmation sends only those values as ordinary Agent
  input for the captured Session, Run, Item and block. Recover an uncertain
  submission through its original receipt. The Host observes pending
  Agent input for the lifetime of that transcript block and Runtime.
  A remounted controller uses its fresh capture for explicit recovery.
  Results appear beside the button that was used. Tab reaches the check
  while delivery is unconfirmed. If that button leaves the interface,
  the block itself offers the check. Editing a field changes only the
  draft, including while the check is running. When a receipt arrives
  under the focused check, focus stays on the result so the next Enter
  cannot submit the form again.
- For installed actions the model discovers `genui_operations`. An optional
  case-insensitive `query` filters plugin names, contribution IDs and method
  names before pagination. The model selects a listed method by installation,
  contribution, method and target without a search term or offset. A
  successful selection returns an opaque event name. The model receives the
  method declaration and schemas. The backend's own eligibility and budget
  do not describe the person activating a button.
  The [resolver](component/recordedOperations.ts)
  reads the earlier Tool record from this GenUI installation and release
  in the same Run. Historical Markdown stays readable after an update.
  An action requires its original GenUI release as well as the target
  release, contract digest, operation and destination pinned by the record.
  Missing or ambiguous records leave the actions unavailable.
  Their event context contains method input only. Supplying `userMessage`
  on an operation is an error.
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

The catalog declares which children Button, ButtonGroup and Slider allow.
The SDK checks their types. Flame checks icon labels and drawing geometry.
The [drawing grammar](contracts/diagram.ts) also drives the SDK's React
binder. Keep nested dynamic properties visible in the catalog, including
data rows, angles and visibility conditions inside a repeated group.
The Skill generator captures the SDK's child reference map and complete
`Catalog.toJson()` document for the installed catalog. The document is
stored as deflated JSON to avoid shipping a second large schema tree.
The selected module decompresses it once and returns a fresh copy per
request. Runtime binding and validation still use the original schemas.
Only function implementations vary by locale. The compiler and renderer
share that catalog per locale. Their streams, surfaces and action authority
remain independent. Pruned authoring catalogs use the SDK's own schema
analysis. Regenerate after changing a component or function declaration.
The renderer composes `@flame/ui` controls and uses a fixed icon vocabulary.
Controls attach the official React accessibility and validation refs to
their focus or group target and the visible error. Keep useful visible
labels. The pinned Express compiler does not expose the protocol's
`@accessibility` envelope as a named argument. Do not invent one.
The SDK's currency, number, date and plural functions use the client locale.
Changing locale selects the corresponding catalog and restores the same
saved edits as a remount.
Only the shared Plot and Diagram renderers draw geometry. Generated text
cannot run scripts or supply HTML, CSS, SVG paths or resource URLs.

## Exploring data

The [record functions](contracts/records.ts) accept ordinary arrays.
`search(items,query,fields?)` searches only the requested row-relative
fields when provided. An empty query returns all rows. An omitted field
list searches the entire record. Scope title searches to the title even
when the records also contain status, tags or method metadata.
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
metadata stay out of the clipboard. Metric, Facts and Sentence
offer a direct copy of their current readings. Sentence interleaves literal
text with numeric and text bindings or expressions. Spaces, units and punctuation
belong to the author. A missing operand withholds the sentence and its copy.
Each live reading stays isolated across writing directions. Values never become
Markdown, expressions or actions. These explicit copies do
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
Metric, Facts, Sentence and chart readings localize numbers and mark shortened
fractions with ≈. Metric shows a signed change from an optional labeled
baseline. Missing readings omit the unit. The data table
retains the original values and decimal strings keep their spelling.
Arithmetic rejects inputs that cannot be projected safely. Missing inputs,
division by zero and reductions without observations yield no estimate.
Counting an empty list yields zero. The `count` operation counts rows
or truthy fields. Use `observed` to count values accepted by a numeric
reduction, including zero and false. The same test applies to weights.
Show coverage alongside measured subtotals when observations are missing.

Finite operands use 34 significant decimal digits for sums, differences,
products, division, integer powers, positive-divisor remainders, linear
interpolation and weighted reductions. `round` resolves halfway values
toward positive infinity. Decimal intermediates stay local to a calculation
or reduction. A2UI receives numeric estimates, so an expression chain
can still lose precision. A nonzero decimal that would become zero on
projection is unavailable. Keep exact source digits as strings for display,
sorting and comparison. Angles and roots use native numeric functions.

Use `Meter(label, value, max)` for a share or capacity, and
`ProgressIndicator(label, value, max=total)` for work completed. Both
accept a bound total. Only an omitted progress maximum means 100. A zero
amount against a positive total is 0%. A zero total, an unavailable reading
and an out-of-range amount have distinct notices. No missing reading
requests an indeterminate progress bar.

[Derived records](contracts/projections.ts) stay outside the data model.

- `records(items,fields)` projects equal-width arrays of scalars into
  named records. Each of the one to sixteen names is a unique top-level
  identifier. Use null for a missing cell. A malformed row invalidates
  the projection. Source inspection follows the original array positions.
  Use ordinary objects for nested records, editable lists and method results.
- `derive(items,name,op,a,b)` adds a fresh top-level numeric field to each row.
  A literal `{field:"rate"}` reads a relative field. A scalar or a live
  binding applies to every row. Operations share the scalar arithmetic
  implementation, including `power`. Unavailable estimates remain null.
- `groupBy(items,by,op,field?,weightField?)` emits one `{key,value}` per
  nonempty text key in first-seen order. It uses the same reductions as
  `aggregate`. Missing keys and field collisions leave the view unavailable.
  Source inspection follows all original indices through groups, derivations,
  filters and sorting. This metadata never becomes part of an action payload.
- `angles(count,offset?)` yields exactly one turn in `count` equal steps,
  starting at the supplied angle modulo 360 degrees or zero. The last point
  never repeats the first. Bind `rotateField:"value"` in a repeat.
- `sequence(start,end,step?)` samples in either direction and yields records
  with a numeric `value`. The default step is 1. Values must share a decimal
  scale with safe integer ticks. The end is included if reached exactly.
  Sample counts are bounded before allocation.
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
  Set `xLabel` to name the first table column. A nonempty `tableLabel`
  displays that table inline in place of the disclosure. Numeric axes sort
  numerically in the table, independently of the plot order. Use
  `referenceX` for a fixed, exact x match with no writable `selection`.
  An absent or ambiguous reference leaves the chart unmarked with a notice.
  Pointer and keyboard previews leave the reference in place.
- [Diagram](scripts/explain.md) binds logical coordinates, emphasis and labels
  with the SDK. Tones, fills, strokes and line styles are literal choices.
  A selectable shape needs a unique key and a description.
  Keys update a draft selection. A Slider may render a Diagram child and
  move its handle with the same bound value and limits.
- [Drawing contracts](contracts/diagram.ts) admit typed marks. A group
  scales and rotates clockwise about a local origin, then translates its
  children. A repeat reads row-relative transform fields through the SDK
  data model. A template contains only primitive marks. Its label may
  read a scalar with `textField`. Use a group around a repeat for moving
  parts. There are no recursive templates. Use the regular A2UI child
  list for whole components. A mark, group or repeat with an explicit
  `visible` condition appears only when it resolves to true. Hidden layers
  retain their position in the drawing and count toward the geometry
  limit. Conditions in a repeat apply to every row.
- Give repeated targets both `keyField` and `labelField`. Keys are
  nonempty strings unique across the drawing, including literal targets.
  No nested buttons. An edit that produces duplicate keys or invalid
  geometry replaces the figure with an explanation. The inputs remain
  usable. Arc and sector take a radius or a pair of positive radii
  `r:{x:80,y:40}`. The optional `marker` indicates the live endpoint
  (`"point"`) or travel direction (`"arrow"`). A zero sweep has no stroke,
  fill or arrow. A point marker still shows the starting position.
- Preflight fixed rows against the structural limit across a block.
  Recompute the cost of each bound drawing before expanding it, charging
  every instance, primitive and vertex including trace samples. Resolved
  labels share the content byte limit per drawing. There is no partial
  truncation. SVG paths and painting stay inside the shared UI.
- [Comparison](scripts/review.md) covers Diff and Image. Diff calculates
  changes locally. Selecting a version or copying it never edits a file.
- Image resolves the requested one-based image from the latest preceding
  user input with images (`input:1`), assistant output with images
  (`output:1`), or successful named tool (`tool:capture:1`). Only applied
  input and settled items in the originating Session, history and Run are
  eligible. A tool must have returned the image itself, not a link to it. The
  component reads recorded evidence through the captured client, including
  deferred bodies. Replaying an answer may reread evidence
  but never calls a tool. Accepted raster types are PNG, JPEG and WebP.
  Both the encoded image bytes and decoded RGBA size are limited to 64 MiB.
  Invalid or unavailable images leave the description in the answer.

## Controlled demonstrations

A Slider with explicit divisions can opt into `playback="steps"` (slow)
or `playback="motion"` (a continuous demonstration). A Flow can opt
into `playback="steps"` over its ordered choices. A shared `Playback`
in each surface runs one control at a time. The Flow maps indices to
one-based steps. The Slider maps them to its exact divisions.
Slow playback visits each division every
800 ms. Motion samples elapsed time on animation frames, at 100 ms per
division for short ranges and four seconds per full sweep for denser
ones. It can skip intermediate samples under load. Both modes write only
to the control's draft value. Exact entry and manual steps always address
individual stops. An edit, hidden control, background document, preference
change or unmount interrupts playback. A reduced-motion user can explicitly
play slow steps. No autoplay, stored clock, action execution or invocation
on a timer.

Initial content and new declarations appear in place. Discrete input
can animate a reading while the rest of the answer is streaming.
A drag or continuous playback suppresses reading transitions in this
surface. Discrete changes use the theme's timing. Text, copy and submitted
values always reflect the bound data. A transition cannot write back.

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
operators share abs, floor, ceil, sqrt, sinDeg and cosDeg (one operand), min, max,
mod with positive divisor and atan2Deg(y,x) (two operands). The origin
has no direction. Scalar lerp(a,b,t) interpolates for t in [0,1].
A trace projects ordered rows onto a polyline. A single sample shows a
point. Every row needs valid coordinates within the figure budget. Use Plot for measurements with
gaps. Keep a computed collection in a named expression. A table, plot
or trace cannot consume a non-array fixed data source.

## From plugin results to another turn

Wrap a dependent child in `OperationResult(actionId, child)` to display it
only after a successful observation of a matching action in the same block.
Read the observed fields from the operation's data path. A refresh removes
the previous result while the request is pending. The child can filter,
select and look up the current record. The [actions example](scripts/actions.md)
shows a Reviews handoff. Every follow-up shows the exact outgoing
message and payload for approval. Cancel sends
nothing. A confirmed submission uses the captured conversation input
and its original recovery receipt. Continue with the submitted values
in a new answer. Drafts, timers and invocation targets do not cross turns.

In the conversation, a submitted form shows the action and up to four fields.
**View original** reveals the exact text sent to the Agent, including the
source identifiers. Editing, copying and search use that full text.

## Migration and verification

Publish the 19.0.0 renderer, catalog v13 and generated Skill together
with the matching Host and `@flame/ui`. This release adds catalog
capabilities without changing the Runtime [preview contract](../../runtime/README.md#read-history-and-evidence)
or the stored Markdown format. Older clients cannot display the new
catalog options. Upgrade clients and installed plugins together.

An installation on 18.x stays on that release until you review the new
major version. To keep following [bundled updates](../../runtime/README.md#first-party-initialization),
use the plugin manager's update from the distribution catalog. Review
the 19.x candidate and select its digest. If the current plugin is in
use, finish the active work and check the selection and staged digest
again before switching.

Selecting a [manually uploaded ZIP](../../apps/cli/README.md#upload-and-enable-a-release)
pins the installation. Even an identical ZIP lacks the catalog provenance
required for distribution management.

A follow-up uses the standard `userMessage` argument and puts submitted
fields directly in `context`. Use `resetDraft()` for a local reset.
Compare historical answers on both releases with the
[offline reviewer](../../tooling/genui/README.md#compare-historical-answers).
Review changed values, action targets and rejections before publishing.
Historical Markdown stays unchanged. Replay uses the installed catalog.
Rejected blocks remain available to read or copy. For a completed answer
the reader can copy a correction request from the source disclosure.
Only the category and the SDK's available line and column are copied
from the failure. Syntax and binding requests also explain path separators
and unique names. Catalog requests point to the Skill for the root call,
argument order and supported options. The request excludes the block
text, property paths, draft, service output and action identifiers.
Copying sends nothing. No older catalog or compatibility adapter is installed.

The [Runtime integration test](../../runtime/internal/bootstrap/plugin_renderers_test.go)
covers Skill discovery, operation binding and replay after restart. Inspect
the `genui-report` conversation and `/lab/a2ui.html` in the
[UI lab](../../apps/web/lab/README.md). Start with `coverage`, `reference`, `choices`, `budget`, `signed`, `inspection`, `shares`, `allocation`,
`routes`, `plans` and the invalid-input scenarios. Check focus, native selection and IME in
the actual Host under production CSP. See the
[model evaluation guide](../../tooling/genui/README.md) for opt-in comparisons.
