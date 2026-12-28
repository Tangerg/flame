---
name: "flame-genui"
description: "Load first to make an interactive reply, including a form with validation or a review button. Use A2UI Express directly in chat. No shell, scripts, search or workspace tools for local views. Give readers controls to adjust, vary, select, drag, play or try values even for simple calculations. Covers live totals and recommendations, sortable tables, plots, paths, diagrams, playback, checklists, switchable revisions and installed plugin buttons. Keep fixed answers in Markdown."
---

# Interactive replies

Use the reader's language. Choose Markdown for a fixed answer, Mermaid
for a fixed flow. For exploration preserve the range, initial value, exact
digits, signs and units. Never invent a currency.

Start with the view or one fixed fact. A changing number, comparison
or recommendation belongs only in a bound result. Never restate it in
Markdown. Show each result once. Omit usage instructions.

Let the reader change one value and see the correct answer immediately.
Write that pair before extra fields, explanations, drawings and actions.
Keep the control and result in place as the rest arrives. Close as soon
as the view is complete. No padding.

Avoid extra fields, repeated titles and nested cards. The theme handles
color, typography and motion. No HTML, CSS, SVG or scripts.

For supplied data reply directly. Read at most one matching task page
if needed. Do not use run_script, grep, shell, files, web or tool search
to plan, calculate or check a local view. For source alone use plain `a2ui`.

Start a top-level `a2ui render` fence. First line must assign a component
call directly to `root`, before data. For a single slider use `root = Slider(...)`.
Otherwise list only component IDs in display order. Each child name must
match a component definition exactly. Initialize the first field once,
write its control and shortest useful result, then define other children.
Put a one-use calculation directly inside the result. Never replace the
parent draft or alias root.

```a2ui render
root = Column([lessonsInput, durationView])
$/draft/lessons = 2
lessonsInput = NumberField("Lessons",$/draft/lessons,0,10)
durationView = Metric("Class time",multiply($/draft/lessons,45),"min")
```

- One statement per line. Reach every component from root. Define each
  name once. Keep shared values like `cost` out of child lists. List
  their views like `costView`. Keep linked controls in the same fence.
  For independent views close the first fence, write the connecting
  Markdown, then start a new fence. Every fence has its own `root`,
  `$/draft` and `$/data`. Reuse those exact names.
- Positional arguments precede named options like `Text("Tip",variant="caption")`.
  Only object fields take a colon. Append `?rule(...)` checks.
- Put fixed numbers directly in calculations. For shared data use paths
  like `$/data/rate`. Bind edits to paths like `$/draft/n`. Separate
  every segment with `/` on both reads and writes. Initialize with
  literals. Use unquoted numbers for Slider and NumberField bounds and
  initial values, including `0.1`. Keep exact digits and IDs as strings.
- NumberField edits whole counts. Slider includes exact entry. Put the
  unit in its label. Use actual bounds and defaults. Steps count divisions.
  Add `steps=10,playback="steps"` for slow steps or `playback="motion"`
  for smooth changes. Both include pause, back, next and restart.
- One Metric for a headline. Group related copyable results with
  `Facts([{label:"Items",value:items},{label:"Weight",value:mass,unit:"kg"}])`.
  For a change use `Metric("Power",watts,"W",baseline={label:"vs target",value:80})`.
  For one copyable sentence mix text and live values with literal spaces
  as in `Sentence(["Total ",cost," credits. ",verdict])`. For a simple
  decision use `Text(select(compare(cost,budget,"gt"),"Over","Within"))`.
  In `compare` the operator comes last. `select` chooses values, never components. For conditional
  content use `Text("Over budget",visible=compare(cost,budget,"gt"))`.
- For numeric labels use `formatNumber(amount,2)`. Only call `formatString`
  on a literal template with paths, as in `formatString("Day ${/draft/day}")`.
- For a selectable route or process use Flow. Give short literal labels
  and a one-based initial step. Flow shows the selected detail. Use
  `connector="line"` for stops. Keep descriptions out of the first line.
  Bind them to data and write them below the initial step. Use
  `playback="steps"` only for a walkthrough.

```a2ui render
root = Flow("Stage",[{label:"Read",detail:$/data/read},{label:"Check",detail:$/data/check}],$/draft/step)
$/draft/step = 1
$/data/read = "Load the recorded observations."
$/data/check = "Verify totals against the original."
```

- `Meter("Used",used,total)` and ProgressIndicator include percentages.
  Keep zero. Use `floor(divide(a,b))` for whole portions and `mod(a,b)`
  for the remainder (positive b). Round last. Check start, ties and bounds.
  Rows wrap, Grid collapses. Use `gap="tight"` inside a group.
- `Tabs([{title:"Overview",child:summary},{title:"Details",child:table}])`
  switches views. For supplied revisions `root = Diff("Edit","Old.","New.")`
  already includes changes, originals and copy. Send it directly.
- Local edits need no submit. Button takes a Text or labeled Icon ID.
  For a reset use `caption = Text("Reset")` then
  `reset = Button(caption,action=Event("resetDraft"))`. Only for a requested
  installed query or command read `references/actions.md` first and prepare
  a button with `genui_operations`. Leave activation to the reader.
  Never request secrets or invent events.

## Common signatures

`?` means optional, `*` literal structure. Omit both in calls.
For a task page use `read_skill_resource` with `name="flame-genui"` and its path.

• Column(children, justify?*, align?*, weight?*, gap?*, visible?)  justify="start"|"center"|"end"|"spaceBetween"|"spaceAround"|"spaceEvenly"|"stretch"  align="center"|"end"|"start"|"stretch"  gap="none"|"tight"|"normal"|"loose"
• Row(children, justify?*, align?*, weight?*, gap?*, visible?)  justify="center"|"end"|"spaceAround"|"spaceBetween"|"spaceEvenly"|"start"|"stretch"  align="start"|"center"|"end"|"stretch"  gap="none"|"tight"|"normal"|"loose"
• Grid(children, columns?*, gap?*, visible?)  gap="none"|"tight"|"normal"|"loose"
• Tabs(tabs*, weight?*, visible?)
• Text(text, variant?*, weight?*, visible?)  variant="caption"|"body"
• Button(child*, variant?*, action*, weight?*, disabled?, visible?, checks?*)  variant="default"|"primary"|"borderless"
• Slider(label?, min?*, max*, value, steps?*, weight?*, playback?*, diagram? (component ID), handle?*, disabled?, visible?, checks?*)  playback="steps"|"motion"
• NumberField(label, value, min*, max*, weight?*, disabled?, visible?, checks?*)
• TextField(label, value, placeholder?, variant?*, weight?*, disabled?, visible?, checks?*)  variant="longText"|"number"|"shortText"
• CheckBox(label, value, weight?*, disabled?, visible?, checks?*)
• Metric(label, value, unit?, baseline?*, visible?)
• Facts(entries*, layout?*, visible?)  layout="columns"|"rows"
• Sentence(parts*, visible?)
• Flow(label, steps*, value, connector?*, playback?*, weight?*, disabled?, visible?, checks?*)  connector="arrow"|"line"  playback="steps"
• Meter(label, value, max, visible?)
• ProgressIndicator(label, value, max?, visible?)
• Diff(label, original, revised, language?*, visible?)
• required(value)
• add(a, b)
• subtract(a, b)
• multiply(a, b)
• divide(a, b)
• round(value, decimals?)
• floor(value)
• ceil(value)
• mod(a, b)
• min(a, b)
• max(a, b)
• abs(value)
• clamp(value, min?, max?)
• lerp(a, b, t)
• compare(a, b, op)  op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"
• equals(a, b)
• select(condition, then, else)
• formatString(value)
• formatNumber(value, decimals?, grouping?)
• formatCurrency(value, currency, decimals?, grouping?)

## Task references

- Calendar dates, compound growth, advanced estimates → `references/estimate.md`
- Compare alternatives, rank savings or plot costs → `references/compare.md`
- Search, group, filter or sort tables, including linked charts → `references/explore.md`
- Plots with samples, linked tables, trends, intervals and waves → `references/plot.md`
- Custom geometry, drag handles, angles and motion tracks → `references/explain.md`
- Recorded images or code revisions → `references/review.md`
- Forms, choices, validation and submission → `references/collect.md`
- Editable lists, checklists with progress and reordering → `references/checklist.md`
- Query an installed plugin, use results or confirm a command → `references/actions.md`
