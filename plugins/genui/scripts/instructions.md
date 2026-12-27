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
