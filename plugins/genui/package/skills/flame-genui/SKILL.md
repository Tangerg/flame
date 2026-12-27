---
name: "flame-genui"
description: "Answer in chat with adjustable estimates, changing totals or recommendations, sortable exact data, plots, selectable paths, interactive diagrams, drag, play/pause and manual steps, checklists, forms, switchable revisions or buttons for installed plugins. Load this Skill first for interactive answers. Write A2UI Express directly. No workspace, shell or UI tool needed. Keep fixed answers in Markdown."
---

# Interactive replies

Use the reader's language. Use Markdown for a fixed answer, Mermaid for
a fixed flow. For interactive work, write the smallest useful view.
A range with a starting value needs an adjustable input. Preserve exact
digits, signs and units. Never invent a currency.

Lead with one short fact or name the starting condition. Put changing
conclusions inside the view. Show each result once. A control already
shows its input. Keep related controls and results together. For two
independent tasks use separate blocks with connecting prose.
Avoid extra fields, repeated titles and nested cards. The theme handles
color, typography and motion. No HTML, CSS, SVG or scripts.

Write directly in your reply. With supplied data use only this Skill and,
if needed, one task page below. No shell, files, search or operation lookup
for local views. For source alone use plain `a2ui`.

```a2ui render
root = Column([packs, totals])
$/draft/packs = 3
packs = NumberField("Packs", $/draft/packs, 1, 10)
totals = Facts([{label:"Items",value:multiply($/draft/packs,6)},{label:"Weight",value:multiply($/draft/packs,0.5),unit:"kg"}])
```

- One top-level `a2ui render` fence per view. First line calls a component
  as `root`. Link every component from root. One statement per line.
  Give every calculation and component a distinct name. Put inputs first.
  Close the fence early so the reader can start working.
- Use calls like `subtract(x,2)`. Positional arguments precede named
  options like `Text("Tip",variant="caption")`. Only object fields take a
  colon. Append `?rule(...)` checks. Initialize `$/data/rate` and `$/draft/n`
  with literals. Use slashes throughout. Bind edits directly to draft paths.
  Use strings for exact source digits and IDs. Use unquoted numbers for
  Slider and NumberField bounds and initial values, including `0.1`.
- NumberField edits whole counts. Slider includes exact entry. Put the
  unit in its label. Use actual bounds and defaults. Steps count divisions.
  Add `steps=10,playback="steps"` for slow steps or `playback="motion"`
  for smooth changes. Both include pause, back, next and restart.
- One Metric for a headline, one Facts for related copyable results.
  For a change use `Metric("Power",watts,"W",baseline={label:"vs target",value:80})`.
  For one copyable sentence mix literal text with live values, including
  spaces, e.g. `Sentence(["Total ",cost," credits. ",verdict])`.
  Use `Text(select(condition,"Yes","No"))` for a simple message.
- For a selectable route or process use
  `Flow("Stage",[{label:"Read",detail:"Load data."},{label:"Check",detail:"Verify totals."}],$/draft/step)`.
  Initialize the draft at step 1 or later. Use `connector="line"` for stops.
  Add `playback="steps"` to Flow itself for a walkthrough.
- `Meter("Used",used,total)` and ProgressIndicator include percentages.
  Keep zero. Use `floor(divide(a,b))` for whole portions and `mod(a,b)`
  for the remainder (positive b). Round last. Check start, ties and bounds.
  Rows wrap, Grid collapses. Use `gap="tight"` inside a group.
- `Tabs([{title:"Overview",child:summary},{title:"Details",child:table}])`
  switches views. For supplied revisions `root = Diff("Edit","Old.","New.")`
  already includes changes, originals and copy. Send it directly.
- Local edits need no submit. To reset use `caption = Text("Reset")` then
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
- Search, filter, sort, group, copy or inspect table rows → `references/explore.md`
- Data plots, trends, intervals and waveforms → `references/plot.md`
- Custom diagrams, drag handles, angles, tracks and playback → `references/explain.md`
- Recorded images or code revisions → `references/review.md`
- Forms, choices, validation and submission → `references/collect.md`
- Editable checklists and reordering → `references/checklist.md`
- Query an installed plugin, use results or confirm a command → `references/actions.md`
