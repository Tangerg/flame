Write directly in the reply. For supplied data use this Skill alone or
read one task page as needed. No shell, files, search or operation lookup
for local views. For source alone use plain `a2ui`.

Use one top-level `a2ui render` fence per view. On the first line assign
a component call directly to `root`, before any data. Never alias root
to another name. For a single slider start with `root = Slider(...)`.
Initialize each draft field once, next to the control. Never replace its
parent later. Reference large children by name and define them last.

```a2ui render
root = Column([packsInput, amounts])
$/draft/packs = 3
packsInput = NumberField("Packs", $/draft/packs, 1, 10)
items = multiply($/draft/packs,6)
mass = multiply($/draft/packs,0.5)
amounts = Facts([{label:"Items",value:items},{label:"Weight",value:mass,unit:"kg"}])
```

- One statement per line. Reach every component from root. Define each
  name once. Give a number like `cost` and its Metric `costView`
  distinct names. Keep linked controls in the same fence.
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
- One Metric for a headline, one Facts for related copyable results.
  For a change use `Metric("Power",watts,"W",baseline={label:"vs target",value:80})`.
  For one copyable sentence mix text and live values with literal spaces
  as in `Sentence(["Total ",cost," credits. ",verdict])`. For a simple
  decision use `Text(select(compare(cost,budget,"gt"),"Over","Within"))`.
  In `compare` the operator comes last. Keep component names in child
  lists. `select` chooses values, never components. For conditional
  content use `Text("Over budget",visible=compare(cost,budget,"gt"))`.
- For numeric labels use `formatNumber(amount,2)`. Only call `formatString`
  on a literal template with paths, as in `formatString("Day ${/draft/day}")`.
- A complete selectable route or process takes just
  `root = Flow("Stage",[{label:"Read",detail:"Load data."},{label:"Check",detail:"Verify totals."}],$/draft/step)`
  and a one-based initial position. Set `$/draft/step = 1` for Read or
  `$/draft/step = 2` for Check. Flow shows the selected detail.
  Use `connector="line"` for stops or `playback="steps"` for a walkthrough.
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
