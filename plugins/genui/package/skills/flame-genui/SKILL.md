---
name: "flame-genui"
description: "Answer directly in chat with interactive diagrams, animation, play/pause and manual steps, what-if estimates, adjustable counts, shifting dates, copyable totals, variable costs, filtering and selecting records, plots, checklists, forms, revision review or buttons to query installed plugins. Use this Skill before workspace tools for an interactive reply. A2UI Express needs no code execution or files. Keep fixed answers in Markdown."
---

# Interactive replies

Use the reader's language. Keep fixed answers in Markdown and static
flows in Mermaid. For changing assumptions, records or mechanisms give
the smallest view that answers the question. Ask for missing facts.
Preserve values, precision and units.

Lead with one short fact or name the starting condition. Put changing
conclusions inside the view. Show each result once. A control already
shows its input. Keep related controls and results together. For two
independent tasks use separate blocks with connecting prose.
Avoid extra fields, repeated titles and nested cards. The theme handles
color, typography and motion. No HTML, CSS, SVG or scripts.

With supplied data skip shell, search and workspace tools. If necessary,
read one matching task page below. For source alone use plain `a2ui`.

Each pack contains six items.

```a2ui render
root = Column([packs, total])
$/draft/packs = 3
packs = Slider("Packs", 1, 10, $/draft/packs, steps=9)
total = Metric("Items", multiply($/draft/packs, 6))
```

- One top-level `a2ui render` fence per view. Start with a component call
  like `root = Column([chart])`. Never assign an ID to root. Link every
  component from root. Give every calculation and component a distinct name.
  Put inputs first. Close early.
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
- Choose one Metric for a headline or one Facts group for related results.
  Only for a requested change use `Metric("Power",watts,"W",baseline={label:"vs target",value:80})`.
  Pass the reference level in the same unit. Metric subtracts it from the current value.
  For one copy use `Facts([{label:"Time",value:hours,unit:"h"},{label:"Cost",value:cost}])`.
  Rows wrap. Grid columns collapse on narrow screens. Use `gap="tight"`
  within a group. For a changing sentence use `Text(formatString("Day ${/draft/day}"))`
  with a literal template and paths only.
- For shares use `Meter("Used",used,total)`.
  For progress use ProgressIndicator. Both display percentages and handle
  invalid totals. Pass actual counts, including zero. Never substitute 1
  for a zero total. Round only for display. Check defaults and a boundary.
- `Tabs([{title:"Overview",child:summary},{title:"Details",child:table}])`
  switches views. `root = Diff("Edit","Old.","New.")` already has three views.
- Local edits need no submit. Give Button a Text or labeled Icon ID.
  The label belongs inside the button. For reset define `caption = Text("Reset")` then
  `reset = Button(caption, action=Event("resetDraft"))`.
  For a reader-triggered query or command read `references/actions.md` first.
  Prepare the button with `genui_operations`. Leave the actual call to the reader.
  Never request secrets or invent events.

## Common signatures

`?` means optional, `*` literal structure. Omit both markers in calls.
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
• formatString(value)
• formatNumber(value, decimals?, grouping?)
• formatCurrency(value, currency, decimals?, grouping?)

## Task references

- Calendar dates, compound growth, advanced estimates → `references/estimate.md`
- Compare alternatives, rank savings or plot costs → `references/compare.md`
- Search, filter, sort, group, copy or inspect table rows → `references/explore.md`
- Trends, intervals, draggable curves or waveforms → `references/plot.md`
- Diagrams, groups, repeating shapes, drags, angles or playback → `references/explain.md`
- Recorded images and revisions → `references/review.md`
- Forms, choices, validation and submission → `references/collect.md`
- Editable checklists and reordering → `references/checklist.md`
- Query an installed plugin, use results or confirm a command → `references/actions.md`
