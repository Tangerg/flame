---
name: "flame-genui"
description: "Use A2UI Express when readers want to change values, shift dates, explore data, compare options, filter, sort, select, drag a diagram, control playback, edit lists, fill forms or toggle original and revised text in the reply. No code execution or workspace needed. Use Markdown for fixed answers."
---

# Interactive replies

Answer in the reader's language. Use Markdown for fixed answers, Mermaid
for static flows, plain `a2ui` for source. Ask for missing facts.

With supplied data, write the answer directly. Skip shell, search, scripts
and workspace tools. If necessary, read one matching page below. Start
with a fixed fact. Keep changing results and advice in the view. Preserve
units and defaults. Avoid invented currency, extra charts and controls.

Each pack contains six items.

```a2ui render
root = Column([packs, total])
$/draft/packs = 3
packs = Slider("Packs", 1, 10, $/draft/packs, steps=9)
total = Metric("Items", multiply($/draft/packs, 6))
```

- One top-level `a2ui render` fence per view. Start with a component call
  like `root = Column([chart])`. Never assign an ID to root. Link every
  component from root. Put inputs first. Close early.
- One statement per line. Use calls like `subtract(x,2)` for math.
  Put positional arguments first. Named options use `=` as in
  `Text("Tip", variant="caption")`. Only object fields take a colon as in
  `{label:"Gain",value:2}`. Append `?rule(...)` checks.
- Initialize paths like `$/data/rate` and `$/draft/count` with literals.
  Use slashes throughout. Bind edits and selections directly to draft paths.
  Keep IDs and exact decimals as strings.
- Slider includes numeric entry. Put units in its label. Use actual values
  including decimal bounds and defaults. Steps count divisions. For playback use
  `steps=10, playback="steps"` or faster `playback="motion"`. Play includes
  pause, back, next and restart. NumberField edits whole counts.
- Use one Metric per result. For shares use `Meter("Used",used,total)`.
  For progress use ProgressIndicator. Both display percentages and handle
  invalid totals. Pass actual counts, including zero. Never substitute 1
  for a zero total. Round only for display. Check defaults and a boundary.
- `Tabs([{title:"Overview",child:summary},{title:"Details",child:table}])`
  switches views. `root = Diff("Edit","Old.","New.")` already has three views.
- Local edits need no submit. Give Button a Text or labeled Icon ID.
  The label belongs inside the button. For reset define `caption = Text("Reset")` then
  `reset = Button(caption, action=Event("resetDraft"))`.
  Never request secrets or invent events.

## Common signatures

`?` means optional, `*` literal structure. Omit both markers in calls.
For a task page use `read_skill_resource` with `name="flame-genui"` and its path.

• Column(children, justify?*, align?*, weight?*, visible?)  justify="start"|"center"|"end"|"spaceBetween"|"spaceAround"|"spaceEvenly"|"stretch"  align="center"|"end"|"start"|"stretch"
• Grid(children, columns?*, visible?)
• Tabs(tabs*, weight?*, visible?)
• Text(text, variant?*, weight?*, visible?)  variant="caption"|"body"
• Button(child*, variant?*, action*, weight?*, disabled?, visible?, checks?*)  variant="default"|"primary"|"borderless"
• Slider(label?, min?*, max*, value, steps?*, weight?*, playback?*, diagram? (component ID), handle?*, disabled?, visible?, checks?*)  playback="steps"|"motion"
• NumberField(label, value, min*, max*, weight?*, disabled?, visible?, checks?*)
• TextField(label, value, placeholder?, variant?*, weight?*, disabled?, visible?, checks?*)  variant="longText"|"number"|"shortText"
• Metric(label, value, unit?, baseline?*, visible?)
• Meter(label, value, max, visible?)
• ProgressIndicator(label, value, max?, visible?)
• Diff(label, original, revised, language?*, visible?)
• required(value)
• add(a, b)
• subtract(a, b)
• multiply(a, b)
• divide(a, b)
• round(value, decimals?)
• min(a, b)
• max(a, b)
• abs(value)
• clamp(value, min?, max?)
• lerp(a, b, t)
• compare(a, b, op)  op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"
• equals(a, b)
• select(condition, then, else)
• formatNumber(value, decimals?, grouping?)
• formatCurrency(value, currency, decimals?, grouping?)

## Task references

- Calendar dates, compound growth, advanced estimates → `references/estimate.md`
- Compare alternatives, rank savings or plot costs → `references/compare.md`
- Search, filter, sort, group, copy or inspect table rows → `references/explore.md`
- Trends, intervals, draggable curves or waveforms → `references/plot.md`
- Diagrams, draggable tracks, traces, geometry, angles or playback → `references/explain.md`
- Recorded images and revisions → `references/review.md`
- Forms, choices, validation and submission → `references/collect.md`
- Editable checklists and reordering → `references/checklist.md`
- Query an installed plugin, use results or confirm a command → `references/actions.md`
