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
